package admin

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/superfive666/catan-island/backend/internal/auth"
	"github.com/superfive666/catan-island/backend/internal/store"
)

// Errors the HTTP layer maps to contract codes.
var (
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrRateLimited     = errors.New("rate limited")
	ErrLocked          = errors.New("admin login locked")
	ErrInvalidArgument = errors.New("invalid argument")
	ErrNotFound        = errors.New("not found")
	ErrUnavailable     = errors.New("report took too long")
)

// Session limits (§4.2).
const (
	maxSessions      = 5
	maxPasswordBytes = 128
	maxTokenLen      = 64
	lockoutFailures  = 20
	lockoutWindow    = 15 * time.Minute
	loginIPRate      = 5.0 / 60 // 5 attempts per minute per IP
	loginIPBurst     = 5
)

// Audit actions (§7.5).
const (
	ActLoginOK         = "login_ok"
	ActLoginFailed     = "login_failed"
	ActLoginLocked     = "login_locked"
	ActLogout          = "logout"
	ActBan             = "ban"
	ActUnban           = "unban"
	ActRevokeSessions  = "revoke_sessions"
	ActRemoveFromRoom  = "remove_from_room"
	ActResetNickname   = "reset_nickname"
	ActQuarantineRoom  = "quarantine_room"
	sessionAuditTarget = store.AuditSession
)

// AuditSink records an audit row (the main store in production).
type AuditSink func(ctx context.Context, e store.AuditEntry) error

// Credential checks the operator password in constant time.
type Credential struct {
	hash []byte   // bcrypt hash, or
	dev  [32]byte // SHA-256 of the development plaintext
	set  bool
}

// NewCredential returns the bcrypt credential, or with an empty hash the development plaintext one (config allows
// that only in development).
func NewCredential(bcryptHash, devPassword string) Credential {
	if bcryptHash != "" {
		return Credential{hash: []byte(bcryptHash), set: true}
	}
	if devPassword != "" {
		return Credential{dev: sha256.Sum256([]byte(devPassword)), set: true}
	}
	return Credential{}
}

// Verify reports whether pw is the operator password. An unset credential matches nothing.
func (c Credential) Verify(pw string) bool {
	switch {
	case !c.set:
		return false
	case c.hash != nil:
		return bcrypt.CompareHashAndPassword(c.hash, []byte(pw)) == nil
	default:
		got := sha256.Sum256([]byte(pw))
		return subtle.ConstantTimeCompare(got[:], c.dev[:]) == 1
	}
}

// Session is a live admin session. Only the SHA-256 of its token is kept.
type Session struct {
	hash      [32]byte
	ID8       string
	CreatedAt time.Time
	LastSeen  time.Time
	ExpiresAt time.Time
	IP        string
}

// Sessions is the in-memory admin session store with login lockout (§4.2). One process, one replica: a restart
// logs the operator out.
type Sessions struct {
	cred  Credential
	ttl   time.Duration
	idle  time.Duration
	now   func() time.Time
	audit AuditSink
	ipLim *Limiter

	mu          sync.Mutex
	sessions    map[[32]byte]*Session
	failures    []time.Time
	lockedUntil time.Time
}

// NewSessions returns an empty session store; now nil means the wall clock.
func NewSessions(cred Credential, ttl, idle time.Duration, audit AuditSink, now func() time.Time) *Sessions {
	if now == nil {
		now = time.Now
	}
	return &Sessions{cred: cred, ttl: ttl, idle: idle, now: now, audit: audit,
		ipLim: NewLimiter(loginIPRate, loginIPBurst, now), sessions: map[[32]byte]*Session{}}
}

// IdleTimeout is the sessions' idle timeout.
func (s *Sessions) IdleTimeout() time.Duration { return s.idle }

// Login checks, in order: global lockout (ErrLocked), the per-IP limiter (ErrRateLimited), then the password in
// constant time (ErrUnauthenticated). It returns the raw token once.
func (s *Sessions) Login(ctx context.Context, ip, password string) (string, Session, error) {
	if len(password) == 0 || len(password) > maxPasswordBytes {
		return "", Session{}, ErrInvalidArgument
	}
	if s.locked() {
		return "", Session{}, ErrLocked
	}
	if !s.ipLim.Allow(ip) {
		return "", Session{}, ErrRateLimited
	}
	if !s.cred.Verify(password) { // slow (bcrypt): never under the lock
		s.recordFailure(ctx, ip)
		return "", Session{}, ErrUnauthenticated
	}
	raw, hash, err := auth.NewToken()
	if err != nil {
		return "", Session{}, err
	}
	sess := s.add(hash, ip)
	s.write(ctx, store.AuditEntry{At: sess.CreatedAt, Action: ActLoginOK, TargetType: sessionAuditTarget,
		TargetID: sess.ID8, Outcome: store.OutcomeOK, IP: ip, SessionID8: sess.ID8})
	return raw, sess, nil
}

func (s *Sessions) locked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now().Before(s.lockedUntil)
}

// recordFailure audits a failed login and starts the lockout at the 20th failure within 15 minutes. Failures during
// a lockout never get here (Login refuses first), which bounds audit writes.
func (s *Sessions) recordFailure(ctx context.Context, ip string) {
	s.mu.Lock()
	now := s.now()
	cutoff := now.Add(-lockoutWindow)
	s.failures = slices.DeleteFunc(s.failures, func(t time.Time) bool { return !t.After(cutoff) })
	s.failures = append(s.failures, now)
	lockNow := len(s.failures) >= lockoutFailures && !now.Before(s.lockedUntil)
	if lockNow {
		s.lockedUntil = now.Add(lockoutWindow)
		s.failures = nil
	}
	s.mu.Unlock()
	s.write(ctx, store.AuditEntry{At: now, Action: ActLoginFailed, TargetType: store.AuditSystem,
		Outcome: store.OutcomeDenied, IP: ip})
	if lockNow {
		s.write(ctx, store.AuditEntry{At: now, Action: ActLoginLocked, TargetType: store.AuditSystem,
			Outcome: store.OutcomeDenied, IP: ip})
	}
}

func (s *Sessions) add(hash []byte, ip string) Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.sweepLocked(now)
	for len(s.sessions) >= maxSessions {
		s.evictOldestLocked()
	}
	sess := &Session{ID8: hex.EncodeToString(hash)[:8], CreatedAt: now, LastSeen: now, ExpiresAt: now.Add(s.ttl),
		IP: ip}
	copy(sess.hash[:], hash)
	s.sessions[sess.hash] = sess
	return *sess
}

func (s *Sessions) evictOldestLocked() {
	var oldest *Session
	for _, v := range s.sessions {
		if oldest == nil || v.CreatedAt.Before(oldest.CreatedAt) {
			oldest = v
		}
	}
	if oldest != nil {
		delete(s.sessions, oldest.hash)
	}
}

func (s *Sessions) expired(v *Session, now time.Time) bool {
	return !now.Before(v.ExpiresAt) || now.Sub(v.LastSeen) >= s.idle
}

func (s *Sessions) sweepLocked(now time.Time) {
	for k, v := range s.sessions {
		if s.expired(v, now) {
			delete(s.sessions, k)
		}
	}
}

// Authenticate resolves a bearer token to its session and slides its idle timer. Malformed, unknown, expired and
// idle tokens are ErrUnauthenticated. Player tokens live in another store and never match here.
func (s *Sessions) Authenticate(token string) (Session, error) {
	key, ok := tokenKey(token)
	if !ok {
		return Session{}, ErrUnauthenticated
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.sweepLocked(now)
	v, ok := s.sessions[key]
	if !ok {
		return Session{}, ErrUnauthenticated
	}
	v.LastSeen = now
	return *v, nil
}

// Logout revokes the session behind token and audits it.
func (s *Sessions) Logout(ctx context.Context, token, ip string) error {
	key, ok := tokenKey(token)
	if !ok {
		return ErrUnauthenticated
	}
	s.mu.Lock()
	v, ok := s.sessions[key]
	if ok {
		delete(s.sessions, key)
	}
	now := s.now()
	s.mu.Unlock()
	if !ok {
		return ErrUnauthenticated
	}
	s.write(ctx, store.AuditEntry{At: now, Action: ActLogout, TargetType: sessionAuditTarget, TargetID: v.ID8,
		Outcome: store.OutcomeOK, IP: ip, SessionID8: v.ID8})
	return nil
}

// Sweep drops expired sessions (also done lazily on every login and lookup).
func (s *Sessions) Sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(s.now())
}

// Count reports the live sessions.
func (s *Sessions) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions)
}

func tokenKey(token string) ([32]byte, bool) {
	var key [32]byte
	if token == "" || len(token) > maxTokenLen {
		return key, false
	}
	h, err := auth.HashToken(token)
	if err != nil {
		return key, false
	}
	copy(key[:], h)
	return key, true
}

// write records an audit row; a failure is not the caller's problem (logins must not fail because of it) but is
// reported through the sink's own logging.
func (s *Sessions) write(ctx context.Context, e store.AuditEntry) {
	if s.audit != nil {
		_ = s.audit(ctx, e)
	}
}
