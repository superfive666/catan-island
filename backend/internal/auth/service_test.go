package auth_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/superfive666/catan-island/backend/internal/auth"
	"github.com/superfive666/catan-island/backend/internal/store/storetest"
)

var ctx = context.Background()

// issuer is a local OIDC provider: discovery and JWKS over TLS, tokens signed with its RSA key.
type issuer struct {
	srv *httptest.Server
	key *rsa.PrivateKey
}

func newIssuer(t *testing.T) *issuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	is := &issuer{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": is.srv.URL, "jwks_uri": is.srv.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	is.srv = httptest.NewTLSServer(mux)
	t.Cleanup(is.srv.Close)
	return is
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// token signs claims with the issuer key; alg overrides the header (for alg-confusion tests).
func (is *issuer) token(t *testing.T, alg string, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(map[string]string{"alg": alg, "kid": "k1", "typ": "JWT"})
	p, _ := json.Marshal(claims)
	input := b64(h) + "." + b64(p)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, is.key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + b64(sig)
}

func (is *issuer) claims(aud string, iat, exp time.Time) map[string]any {
	return map[string]any{"iss": is.srv.URL, "sub": "google-sub-1", "aud": aud, "iat": iat.Unix(),
		"exp": exp.Unix(), "name": "Ada <script>", "email": "ada@example.com"}
}

func TestGoogleLogin(t *testing.T) {
	is := newIssuer(t)
	vctx := oidc.ClientContext(ctx, is.srv.Client())
	v := auth.NewGoogleVerifier(vctx, is.srv.URL, []string{"web-client", "other"})
	st := storetest.Open(t)
	svc := auth.NewService(st, v, time.Hour, false)
	now := time.Now()

	good := is.token(t, "RS256", is.claims("web-client", now, now.Add(time.Hour)))
	sess, err := svc.LoginGoogle(ctx, good)
	if err != nil {
		t.Fatal(err)
	}
	if sess.User.Nickname != "Ada script" || len(sess.Token) != 43 {
		t.Fatalf("session %+v", sess)
	}
	again, err := svc.LoginGoogle(ctx, good)
	if err != nil || again.User.ID != sess.User.ID || again.Token == sess.Token {
		t.Fatalf("second login: %+v %v", again, err)
	}

	tampered := good[:len(good)-4] + "AAAA"
	forged := is.claims("web-client", now, now.Add(time.Hour))
	forged["iss"] = "https://accounts.example.org"
	for name, tok := range map[string]string{
		"wrong audience": is.token(t, "RS256", is.claims("someone-else", now, now.Add(time.Hour))),
		"expired":        is.token(t, "RS256", is.claims("web-client", now.Add(-3*time.Hour), now.Add(-2*time.Hour))),
		"stale iat":      is.token(t, "RS256", is.claims("web-client", now.Add(-3*time.Hour), now.Add(time.Hour))),
		"wrong issuer":   is.token(t, "RS256", forged),
		"bad signature":  tampered,
		"alg none":       strings.Join(strings.Split(is.token(t, "none", forged), ".")[:2], ".") + ".",
		"alg HS256":      is.token(t, "HS256", is.claims("web-client", now, now.Add(time.Hour))),
		"garbage":        "x.y.z",
	} {
		if _, err := svc.LoginGoogle(ctx, tok); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%s: got %v, want unauthenticated", name, err)
		}
	}
}

func TestSessionsAndDevLogin(t *testing.T) {
	st := storetest.Open(t)
	off := auth.NewService(st, auth.NewGoogleVerifier(ctx, "https://accounts.google.com", nil), time.Hour, false)
	if _, err := off.LoginDev(ctx, "ada"); !errors.Is(err, auth.ErrDevLoginDisabled) {
		t.Fatalf("dev login while disabled: %v", err)
	}
	svc := auth.NewService(st, auth.NewGoogleVerifier(ctx, "https://accounts.google.com", nil), time.Hour, true)
	if _, err := svc.LoginGoogle(ctx, "x.y.z"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("google login without audiences: %v", err)
	}
	if _, err := svc.LoginDev(ctx, "Ada!"); !errors.Is(err, auth.ErrInvalidArgument) {
		t.Fatalf("bad username: %v", err)
	}
	sess, err := svc.LoginDev(ctx, "ada")
	if err != nil {
		t.Fatal(err)
	}
	if u, err := svc.Authenticate(ctx, sess.Token); err != nil || u.ID != sess.User.ID {
		t.Fatalf("authenticate: %v", err)
	}
	flipped := "A" + sess.Token[1:]
	if sess.Token[0] == 'A' {
		flipped = "B" + sess.Token[1:]
	}
	for _, bad := range []string{"", "short", strings.Repeat("a", 300), flipped} {
		if _, err := svc.Authenticate(ctx, bad); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("token %q: %v", bad, err)
		}
	}
	if err := svc.Logout(ctx, sess.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, sess.Token); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("token survives logout: %v", err)
	}
}

func TestSessionExpiry(t *testing.T) {
	st := storetest.Open(t)
	svc := auth.NewService(st, auth.NewGoogleVerifier(ctx, "https://accounts.google.com", nil), time.Second, true)
	sess, err := svc.LoginDev(ctx, "ada")
	if err != nil {
		t.Fatal(err)
	}
	if !sess.ExpiresAt.After(time.Now()) || sess.ExpiresAt.After(time.Now().Add(2*time.Second)) {
		t.Fatalf("expires_at %v", sess.ExpiresAt)
	}
	time.Sleep(2100 * time.Millisecond) // unix-second granularity
	if _, err := svc.Authenticate(ctx, sess.Token); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expired token accepted: %v", err)
	}
	if err := svc.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestProfile(t *testing.T) {
	st := storetest.Open(t)
	svc := auth.NewService(st, auth.NewGoogleVerifier(ctx, "https://accounts.google.com", nil), time.Hour, true)
	sess, _ := svc.LoginDev(ctx, "ada")
	nick, gender := "  Ada_L-1 ", "other"
	u, err := svc.UpdateProfile(ctx, sess.User.ID, &nick, &gender)
	if err != nil || u.Nickname != "Ada_L-1" || u.Gender != "other" {
		t.Fatalf("update: %+v %v", u, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("é", 21), "a\x00b", "<b>", "a\u202eb"} {
		if _, err := svc.UpdateProfile(ctx, sess.User.ID, &bad, nil); !errors.Is(err, auth.ErrInvalidArgument) {
			t.Errorf("nickname %q accepted", bad)
		}
	}
	badGender := "robot"
	if _, err := svc.UpdateProfile(ctx, sess.User.ID, nil, &badGender); !errors.Is(err, auth.ErrInvalidArgument) {
		t.Error("gender accepted")
	}
	if _, err := svc.UpdateProfile(ctx, sess.User.ID, nil, nil); !errors.Is(err, auth.ErrInvalidArgument) {
		t.Error("empty update accepted")
	}
	if got := auth.SanitizeNickname("\x01\x02"); got != "Player" {
		t.Errorf("sanitize fallback %q", got)
	}
}
