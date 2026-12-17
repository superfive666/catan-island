// Package auth verifies Google ID tokens, validates dev-login names and mints opaque session tokens
// (docs/ARCHITECTURE.md §4, docs/SECURITY.md §3). The session service that persists tokens through the store is
// built by wp/backend on top of these primitives.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
)

// tokenBytes is the entropy of a session token.
const tokenBytes = 32

var (
	devUsernameRE = regexp.MustCompile(`^[a-z0-9_]{3,20}$`)

	// ErrInvalidToken is returned for any malformed session token; callers answer 401 without detail.
	ErrInvalidToken = errors.New("invalid session token")
)

// NewToken returns a fresh session token for the client and the hash the server stores. The raw token is never
// persisted or logged.
func NewToken() (raw string, hash []byte, err error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("session token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256(b)
	return raw, h[:], nil
}

// HashToken maps a presented token to its stored hash. Lookups always go through the hash, so the raw token is
// never compared or stored.
func HashToken(raw string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(b) != tokenBytes {
		return nil, ErrInvalidToken
	}
	h := sha256.Sum256(b)
	return h[:], nil
}

// ValidDevUsername reports whether name is acceptable for dev login.
func ValidDevUsername(name string) bool {
	return devUsernameRE.MatchString(name)
}
