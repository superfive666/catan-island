package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/game"
)

func newHandler(t *testing.T, cfg config.Config, ready error) http.Handler {
	t.Helper()
	return NewHandler(Deps{Config: cfg, Ready: func(context.Context) error { return ready },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct{ Code string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body %q: %v", rec.Body.String(), err)
	}
	return body.Error.Code
}

func TestProbes(t *testing.T) {
	h := newHandler(t, config.Config{}, nil)
	if rec := get(h, "/healthz"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("healthz: %d %s", rec.Code, rec.Body)
	}
	if rec := get(h, "/readyz"); rec.Code != http.StatusOK {
		t.Fatalf("readyz: %d", rec.Code)
	}
	down := newHandler(t, config.Config{}, errors.New("db down"))
	if rec := get(down, "/readyz"); rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "unavailable" {
		t.Fatalf("readyz while down: %d", rec.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := get(newHandler(t, config.Config{}, nil), "/healthz")
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
		"X-Frame-Options": "DENY"} {
		if rec.Header().Get(k) != v {
			t.Errorf("%s = %q", k, rec.Header().Get(k))
		}
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Error("CSP missing")
	}
}

func TestAuthConfig(t *testing.T) {
	h := newHandler(t, config.Config{OIDCClientIDs: []string{"web-id", "other"}, DevLogin: true}, nil)
	var got struct {
		GoogleClientID  string `json:"google_client_id"`
		DevLoginEnabled bool   `json:"dev_login_enabled"`
	}
	if err := json.Unmarshal(get(h, "/api/v1/auth/config").Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.GoogleClientID != "web-id" || !got.DevLoginEnabled {
		t.Fatalf("auth config %+v", got)
	}
}

func TestIsland(t *testing.T) {
	rec := get(newHandler(t, config.Config{}, nil), "/api/v1/island")
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), game.IslandJSON()) {
		t.Fatalf("island: %d", rec.Code)
	}
}

func TestUnknownAPIRouteIs404(t *testing.T) {
	rec := get(newHandler(t, config.Config{}, nil), "/api/v1/rooms/123456")
	if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestAPK(t *testing.T) {
	h := newHandler(t, config.Config{}, nil)
	if rec := get(h, "/api/v1/app/latest"); rec.Code != http.StatusNotFound {
		t.Fatalf("latest without apk: %d", rec.Code)
	}
	dir := t.TempDir()
	apk := filepath.Join(dir, "catan-island.apk")
	writeFile(t, apk, "PK-fake-apk")
	writeFile(t, apk+".json", `{"version_name":"0.1.0","version_code":1,"sha256":"`+strings.Repeat("a", 64)+
		`","size_bytes":11}`)
	h = newHandler(t, config.Config{APKPath: apk}, nil)
	rec := get(h, "/api/v1/app/latest")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"url":"/download/catan-island.apk"`) {
		t.Fatalf("latest: %d %s", rec.Code, rec.Body)
	}
	rec = get(h, APKRoute)
	if rec.Code != http.StatusOK || rec.Body.String() != "PK-fake-apk" ||
		rec.Header().Get("Content-Type") != "application/vnd.android.package-archive" {
		t.Fatalf("download: %d %q", rec.Code, rec.Body)
	}
}

func TestLanding(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "index.html"), "<!doctype html><title>CatIsland</title>")
	writeFile(t, filepath.Join(dir, "assets", "app.js"), "console.log(1)")
	h := newHandler(t, config.Config{WebDir: dir}, nil)
	if rec := get(h, "/"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "CatIsland") {
		t.Fatalf("index: %d", rec.Code)
	}
	if rec := get(h, "/assets/"); rec.Code != http.StatusNotFound {
		t.Fatalf("directory listing served: %d %s", rec.Code, rec.Body)
	}
	if rec := get(newHandler(t, config.Config{}, nil), "/"); rec.Code != http.StatusNotFound {
		t.Fatalf("no web dir: %d", rec.Code)
	}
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
