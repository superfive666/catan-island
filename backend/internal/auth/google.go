package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// Identity is what the server keeps from a verified ID token: the subject and a display-name hint. No email.
type Identity struct {
	Subject string
	Name    string
}

// ID-token freshness bounds for the iat claim, which go-oidc does not check.
const (
	idTokenClockSkew = 5 * time.Minute
	idTokenMaxAge    = time.Hour + idTokenClockSkew
)

// GoogleVerifier verifies Google ID tokens against the issuer's JWKS (signature, iss, exp, iat, aud).
type GoogleVerifier struct {
	issuer    string
	audiences []string
	ctx       context.Context // carries the bounded HTTP client used for discovery and key fetches

	mu       sync.Mutex
	verifier *oidc.IDTokenVerifier
}

// NewGoogleVerifier returns a verifier accepting tokens whose aud is in audiences. Provider discovery happens on
// first use (and is retried after failures) so the server starts even when the issuer is unreachable.
func NewGoogleVerifier(ctx context.Context, issuer string, audiences []string) *GoogleVerifier {
	return &GoogleVerifier{issuer: issuer, audiences: slices.Clone(audiences), ctx: ctx}
}

func (g *GoogleVerifier) get() (*oidc.IDTokenVerifier, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.verifier != nil {
		return g.verifier, nil
	}
	p, err := oidc.NewProvider(g.ctx, g.issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery: %w", err)
	}
	// aud is checked against the whole allow-list in Verify. Only RS256 is accepted, so a token cannot choose a
	// weaker algorithm (no alg confusion, no "none").
	g.verifier = p.Verifier(&oidc.Config{SkipClientIDCheck: true, SupportedSigningAlgs: []string{oidc.RS256}})
	return g.verifier, nil
}

// Verify checks raw and returns the identity it asserts. An empty audience list rejects every token (fail-closed).
func (g *GoogleVerifier) Verify(ctx context.Context, raw string) (Identity, error) {
	if len(g.audiences) == 0 {
		return Identity{}, errors.New("google login not configured")
	}
	v, err := g.get()
	if err != nil {
		return Identity{}, err
	}
	tok, err := v.Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("verify id token: %w", err)
	}
	if !slices.ContainsFunc(tok.Audience, func(a string) bool { return slices.Contains(g.audiences, a) }) {
		return Identity{}, errors.New("id token audience not allowed")
	}
	if err := checkIssuedAt(tok.IssuedAt, time.Now()); err != nil {
		return Identity{}, err
	}
	if tok.Subject == "" {
		return Identity{}, errors.New("id token has no subject")
	}
	var claims struct {
		Name string `json:"name"`
	}
	if err := tok.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("id token claims: %w", err)
	}
	return Identity{Subject: tok.Subject, Name: claims.Name}, nil
}

// checkIssuedAt rejects tokens issued in the future (beyond clock skew) or too long ago.
func checkIssuedAt(iat, now time.Time) error {
	switch {
	case iat.IsZero():
		return errors.New("id token has no iat")
	case iat.After(now.Add(idTokenClockSkew)):
		return errors.New("id token issued in the future")
	case now.Sub(iat) > idTokenMaxAge:
		return errors.New("id token too old")
	}
	return nil
}
