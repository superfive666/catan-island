package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/game"
)

func TestProbesAndHeaders(t *testing.T) {
	a := newAPI(t, nil)
	for _, p := range []string{"/healthz", "/readyz"} {
		a.expect(http.MethodGet, p, "", "", http.StatusOK, "")
	}
	_, _, h := a.do(http.MethodGet, "/healthz", "", "")
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
		"X-Frame-Options": "DENY"} {
		if h.Get(k) != v {
			t.Errorf("%s = %q", k, h.Get(k))
		}
	}
	if !strings.HasPrefix(h.Get("Content-Security-Policy"), "default-src 'self'") || h.Get("X-Request-ID") == "" {
		t.Error("CSP or request id missing")
	}
	_ = a.st.Close() // readiness follows the database
	a.expect(http.MethodGet, "/readyz", "", "", http.StatusServiceUnavailable, "unavailable")
}

func TestStaticRoutes(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "index.html"), "<!doctype html><title>CatIsland</title>")
	writeFile(t, filepath.Join(dir, "assets", "app.js"), "console.log(1)")
	writeFile(t, filepath.Join(dir, ".env"), "SECRET=1")
	apk := filepath.Join(t.TempDir(), "catan-island.apk")
	writeFile(t, apk, "PK-fake-apk")
	writeFile(t, apk+".json", `{"version_name":"0.1.0","version_code":1,"sha256":"`+strings.Repeat("a", 64)+
		`","size_bytes":11}`)
	a := newAPI(t, func(c *config.Config) { c.WebDir, c.APKPath = dir, apk })

	if _, body, _ := a.do(http.MethodGet, "/api/v1/island", "", ""); !bytes.Equal(body, game.IslandJSON()) {
		t.Fatal("island is not contracts/island.json")
	}
	body := a.expect(http.MethodGet, "/api/v1/app/latest", "", "", http.StatusOK, "")
	if !strings.Contains(string(body), `"url":"/download/catan-island.apk"`) {
		t.Fatalf("latest %s", body)
	}
	code, body, h := a.do(http.MethodGet, APKRoute, "", "")
	if code != http.StatusOK || string(body) != "PK-fake-apk" ||
		h.Get("Content-Type") != "application/vnd.android.package-archive" {
		t.Fatalf("download %d %q", code, body)
	}
	if code, body, _ := a.do(http.MethodGet, "/", "", ""); code != http.StatusOK || !strings.Contains(string(body),
		"CatIsland") {
		t.Fatalf("landing %d", code)
	}
	for _, p := range []string{"/assets/", "/.env", "/nope"} {
		if code, _, _ := a.do(http.MethodGet, p, "", ""); code != http.StatusNotFound {
			t.Errorf("%s served: %d", p, code)
		}
	}
	a.expect(http.MethodPost, "/", "", "", http.StatusMethodNotAllowed, "invalid_argument")
	a.expect(http.MethodGet, "/api/v1/unknown", "", "", http.StatusNotFound, "not_found")

	bare := newAPI(t, nil)
	bare.expect(http.MethodGet, "/api/v1/app/latest", "", "", http.StatusNotFound, "not_found")
	bare.expect(http.MethodGet, APKRoute, "", "", http.StatusNotFound, "not_found")
	if code, _, _ := bare.do(http.MethodGet, "/", "", ""); code != http.StatusNotFound {
		t.Fatalf("landing without a web dir: %d", code)
	}
}

func TestAuthRoutes(t *testing.T) {
	a := newAPI(t, func(c *config.Config) { c.OIDCClientIDs = []string{"web-id", "other"} })
	var cfg struct {
		GoogleClientID  string `json:"google_client_id"`
		DevLoginEnabled bool   `json:"dev_login_enabled"`
	}
	mustJSON(t, a.expect(http.MethodGet, "/api/v1/auth/config", "", "", http.StatusOK, ""), &cfg)
	if cfg.GoogleClientID != "web-id" || !cfg.DevLoginEnabled {
		t.Fatalf("auth config %+v", cfg)
	}
	a.expect(http.MethodPost, "/api/v1/auth/google", "", `{"id_token":"x.y.z"}`, http.StatusUnauthorized,
		"unauthenticated")
	a.expect(http.MethodPost, "/api/v1/auth/google", "", `{"id_token":""}`, http.StatusBadRequest, "invalid_argument")
	a.expect(http.MethodPost, "/api/v1/auth/dev", "", `{"username":"Ada!"}`, http.StatusBadRequest,
		"invalid_argument")
	a.expect(http.MethodPost, "/api/v1/auth/dev", "", `{"username":"ada","seat":1}`, http.StatusBadRequest,
		"invalid_argument")
	a.expect(http.MethodPost, "/api/v1/auth/dev", "", `{"username":"ada"}{}`, http.StatusBadRequest,
		"invalid_argument")
	a.expect(http.MethodPost, "/api/v1/auth/dev", "", `{"username":"`+strings.Repeat("a", 20<<10)+`"}`,
		http.StatusBadRequest, "invalid_argument")

	token := a.login("ada")
	a.expect(http.MethodGet, "/api/v1/me", "", "", http.StatusUnauthorized, "unauthenticated")
	a.expect(http.MethodGet, "/api/v1/me?access_token="+token, "", "", http.StatusUnauthorized, "unauthenticated")
	var me struct {
		Nickname string
		Gender   string
	}
	mustJSON(t, a.expect(http.MethodPatch, "/api/v1/me", token, `{"nickname":" Ada L ","gender":"female"}`,
		http.StatusOK, ""), &me)
	if me.Nickname != "Ada L" || me.Gender != "female" {
		t.Fatalf("me %+v", me)
	}
	a.expect(http.MethodPatch, "/api/v1/me", token, `{"nickname":"<script>"}`, http.StatusBadRequest,
		"invalid_argument")
	a.expect(http.MethodPatch, "/api/v1/me", token, `{}`, http.StatusBadRequest, "invalid_argument")
	a.expect(http.MethodPost, "/api/v1/auth/logout", token, "", http.StatusNoContent, "")
	a.expect(http.MethodGet, "/api/v1/me", token, "", http.StatusUnauthorized, "unauthenticated")

	prod := newAPI(t, func(c *config.Config) { c.Env, c.DevLogin = config.EnvProduction, false })
	prod.expect(http.MethodPost, "/api/v1/auth/dev", "", `{"username":"ada"}`, http.StatusNotFound, "not_found")
}

func TestRateLimits(t *testing.T) {
	a := newAPI(t, nil)
	token := a.login("ada")
	limited := false
	for range writeBurst + 1 {
		if code, _, _ := a.do(http.MethodPatch, "/api/v1/me", token, `{"gender":"other"}`); code ==
			http.StatusTooManyRequests {
			limited = true
		}
	}
	if !limited {
		t.Fatal("profile writes are not rate limited")
	}
	limited = false
	for i := range authBurst + 1 {
		code, _, _ := a.do(http.MethodPost, "/api/v1/auth/dev", "", fmt.Sprintf(`{"username":"u%03d"}`, i))
		limited = limited || code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("logins are not rate limited per IP")
	}
}

func TestClientIP(t *testing.T) {
	s := &server{cfg: config.Config{Env: config.EnvDevelopment, TrustedProxies: mustPrefixes(t, "10.0.0.0/8")}}
	req := func(peer, xff string) *http.Request {
		r := &http.Request{RemoteAddr: peer + ":1234", Header: http.Header{}}
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		return r
	}
	for _, c := range []struct{ peer, xff, want string }{
		{"203.0.113.9", "1.2.3.4", "203.0.113.9"},             // untrusted peer: header ignored
		{"10.0.0.2", "1.2.3.4, 198.51.100.7", "198.51.100.7"}, // right-most untrusted hop
		{"10.0.0.2", "1.2.3.4, 10.0.0.9", "1.2.3.4"},
		{"10.0.0.2", "garbage", "10.0.0.2"},
	} {
		if got := s.clientIP(req(c.peer, c.xff)); got != c.want {
			t.Errorf("%s via %q: %s, want %s", c.peer, c.xff, got, c.want)
		}
	}
}

func mustPrefixes(t *testing.T, cidr string) []netip.Prefix {
	t.Helper()
	c, err := config.Load(func(k string) (string, bool) {
		if k == "CATAN_TRUSTED_PROXIES" {
			return cidr, true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	return c.TrustedProxies
}

func writeFile(t *testing.T, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestUnauthenticatedWebSocket: no session, no upgrade.
func TestUnauthenticatedWebSocket(t *testing.T) {
	a := newAPI(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(a.srv.URL, "http")+"/api/v1/ws", nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("upgrade without a session: %v", err)
	}
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
}
