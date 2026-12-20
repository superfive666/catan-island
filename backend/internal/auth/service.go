package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/superfive666/catan-island/backend/internal/store"
)

// Errors the HTTP layer maps to contract codes.
var (
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrInvalidArgument = errors.New("invalid argument")
	// ErrDevLoginDisabled is returned by LoginDev when dev login is off; the route is not even registered then.
	ErrDevLoginDisabled = errors.New("dev login disabled")
	// ErrBanned is returned by a login for a user an operator banned; no session is created (HTTP 403).
	ErrBanned = errors.New("account suspended")
)

// Profile constraints (SECURITY.md §3 input validation).
const (
	maxNicknameRunes = 20
	defaultNickname  = "Player"
	// maxTokenLen bounds a presented bearer token before any work is done on it.
	maxTokenLen = 256
)

var genders = []string{"unspecified", "male", "female", "other"}

// Verifier verifies an external ID token (*GoogleVerifier in production).
type Verifier interface {
	Verify(ctx context.Context, raw string) (Identity, error)
}

// Store is the persistence auth needs; *store.Store implements it on both dialects.
type Store interface {
	UpsertGoogleUser(ctx context.Context, sub, nickname string) (store.User, error)
	UpsertDevUser(ctx context.Context, username string) (store.User, error)
	GetUser(ctx context.Context, id int64) (store.User, error)
	UpdateProfile(ctx context.Context, id int64, nickname, gender *string) (store.User, error)
	CreateSession(ctx context.Context, tokenHash []byte, userID int64, now, expires time.Time) error
	SessionUser(ctx context.Context, tokenHash []byte, now time.Time) (store.User, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
	TouchLogin(ctx context.Context, userID int64, now time.Time) error
}

// Session is a newly issued session. Token is shown to the client once; only its SHA-256 is stored.
type Session struct {
	Token     string
	ExpiresAt time.Time
	User      store.User
}

// Service issues and checks sessions and owns the profile (ARCHITECTURE §4).
type Service struct {
	store    Store
	google   Verifier
	ttl      time.Duration
	devLogin bool
	now      func() time.Time
}

// NewService returns an auth service. google must not be nil (it rejects everything when no audience is
// configured); devLogin enables LoginDev and must only be true in development (config enforces that).
func NewService(st Store, google Verifier, ttl time.Duration, devLogin bool) *Service {
	return &Service{store: st, google: google, ttl: ttl, devLogin: devLogin, now: time.Now}
}

// LoginGoogle exchanges a Google ID token for a session. Users are keyed by the token subject only; the profile
// name is used just once, as the default nickname.
func (s *Service) LoginGoogle(ctx context.Context, idToken string) (Session, error) {
	id, err := s.google.Verify(ctx, idToken)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %w", ErrUnauthenticated, err)
	}
	u, err := s.store.UpsertGoogleUser(ctx, id.Subject, SanitizeNickname(id.Name))
	if err != nil {
		return Session{}, err
	}
	return s.newSession(ctx, u)
}

// LoginDev issues a session for a dev user (development only).
func (s *Service) LoginDev(ctx context.Context, username string) (Session, error) {
	if !s.devLogin {
		return Session{}, ErrDevLoginDisabled
	}
	if !ValidDevUsername(username) {
		return Session{}, fmt.Errorf("%w: username must match ^[a-z0-9_]{3,20}$", ErrInvalidArgument)
	}
	u, err := s.store.UpsertDevUser(ctx, username)
	if err != nil {
		return Session{}, err
	}
	return s.newSession(ctx, u)
}

// newSession issues a session for u, refusing a banned user before anything is written, and records the sign-in.
func (s *Service) newSession(ctx context.Context, u store.User) (Session, error) {
	if u.BannedAt != nil {
		return Session{}, ErrBanned
	}
	raw, hash, err := NewToken()
	if err != nil {
		return Session{}, err
	}
	now := s.now()
	exp := now.Add(s.ttl)
	if err := s.store.CreateSession(ctx, hash, u.ID, now, exp); err != nil {
		return Session{}, err
	}
	if err := s.store.TouchLogin(ctx, u.ID, now); err != nil {
		return Session{}, err
	}
	return Session{Token: raw, ExpiresAt: time.Unix(exp.Unix(), 0).UTC(), User: u}, nil
}

// Authenticate resolves a bearer token to its user. Malformed, unknown and expired tokens are ErrUnauthenticated.
func (s *Service) Authenticate(ctx context.Context, token string) (store.User, error) {
	if len(token) > maxTokenLen {
		return store.User{}, ErrUnauthenticated
	}
	hash, err := HashToken(token)
	if err != nil {
		return store.User{}, ErrUnauthenticated
	}
	u, err := s.store.SessionUser(ctx, hash, s.now())
	if errors.Is(err, store.ErrNotFound) {
		return store.User{}, ErrUnauthenticated
	}
	return u, err
}

// Logout revokes the session behind token.
func (s *Service) Logout(ctx context.Context, token string) error {
	hash, err := HashToken(token)
	if err != nil {
		return ErrUnauthenticated
	}
	return s.store.DeleteSession(ctx, hash)
}

// PurgeExpired deletes expired sessions; the server calls it periodically.
func (s *Service) PurgeExpired(ctx context.Context) error {
	return s.store.DeleteExpiredSessions(ctx, s.now())
}

// Me returns the caller's profile and record.
func (s *Service) Me(ctx context.Context, userID int64) (store.User, error) {
	return s.store.GetUser(ctx, userID)
}

// UpdateProfile validates and applies a profile change; nil fields stay unchanged.
func (s *Service) UpdateProfile(ctx context.Context, userID int64, nickname, gender *string) (store.User, error) {
	if nickname == nil && gender == nil {
		return store.User{}, fmt.Errorf("%w: nothing to update", ErrInvalidArgument)
	}
	if nickname != nil {
		n, err := ValidateNickname(*nickname)
		if err != nil {
			return store.User{}, err
		}
		nickname = &n
	}
	if gender != nil && !slices.Contains(genders, *gender) {
		return store.User{}, fmt.Errorf("%w: gender must be one of %v", ErrInvalidArgument, genders)
	}
	return s.store.UpdateProfile(ctx, userID, nickname, gender)
}

// ValidateNickname trims n and checks it is 1-20 runes of letters, digits, space, '_' or '-' (no control
// characters).
func ValidateNickname(n string) (string, error) {
	n = strings.TrimSpace(n)
	if c := utf8.RuneCountInString(n); !utf8.ValidString(n) || c < 1 || c > maxNicknameRunes {
		return "", fmt.Errorf("%w: nickname must be 1-%d characters", ErrInvalidArgument, maxNicknameRunes)
	}
	for _, r := range n {
		if !nicknameRune(r) {
			return "", fmt.Errorf("%w: nickname may contain letters, digits, space, _ and -", ErrInvalidArgument)
		}
	}
	return n, nil
}

func nicknameRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '_' || r == '-'
}

// SanitizeNickname derives a valid default nickname from an untrusted display name.
func SanitizeNickname(name string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(name) {
		if n == maxNicknameRunes {
			break
		}
		if nicknameRune(r) {
			b.WriteRune(r)
			n++
		}
	}
	if out, err := ValidateNickname(b.String()); err == nil {
		return out
	}
	return defaultNickname
}
