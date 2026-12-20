package e2e

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHealth(t *testing.T) {
	for _, path := range []string{"/healthz", "/readyz"} {
		if r := do(t, http.MethodGet, path, nil, reqOpts{}); r.status != http.StatusOK {
			t.Errorf("%s: %d %s", path, r.status, r.body)
		}
	}
}

func TestAuthConfigAdvertisesDevLogin(t *testing.T) {
	r := do(t, http.MethodGet, "/api/v1/auth/config", nil, reqOpts{})
	if r.status != http.StatusOK || !bytes.Contains(r.body, []byte(`"dev_login_enabled":true`)) {
		t.Fatalf("auth config: %d %s", r.status, r.body)
	}
}

// TestSessionLifecycle: authenticated routes need a valid bearer token; logout revokes it.
func TestSessionLifecycle(t *testing.T) {
	expectStatus(t, do(t, http.MethodGet, "/api/v1/me", nil, reqOpts{}), http.StatusUnauthorized, "unauthenticated")
	expectStatus(t, do(t, http.MethodGet, "/api/v1/me", nil, reqOpts{token: strings.Repeat("A", 43)}),
		http.StatusUnauthorized, "unauthenticated")
	c := login(t, "sess")
	if u := c.me(); u.ID != c.user.ID {
		t.Fatalf("me = %+v, logged in as %+v", u, c.user)
	}
	expectStatus(t, c.do(http.MethodPost, "/api/v1/auth/logout", nil), http.StatusNoContent, "")
	expectStatus(t, c.do(http.MethodGet, "/api/v1/me", nil), http.StatusUnauthorized, "unauthenticated")
}

// TestIslandIsTheContract checks the server serves contracts/island.json byte for byte.
func TestIslandIsTheContract(t *testing.T) {
	want, err := os.ReadFile("../contracts/island.json")
	if err != nil {
		t.Fatal(err)
	}
	r := do(t, http.MethodGet, "/api/v1/island", nil, reqOpts{})
	if r.status != http.StatusOK || !bytes.Equal(r.body, want) {
		t.Fatalf("island: %d, %d bytes (want %d)", r.status, len(r.body), len(want))
	}
}

// TestUnknownAPIPathIsJSON404: deny by default, never the landing page.
func TestUnknownAPIPathIsJSON404(t *testing.T) {
	r := do(t, http.MethodGet, "/api/v1/nope", nil, reqOpts{raw: true})
	if r.status != http.StatusNotFound || r.errCode() != "not_found" {
		t.Fatalf("unknown api path: %d %s", r.status, truncate(r.body))
	}
}

// TestLandingPageServed: the landing page comes from the same origin as the API, with the hardening headers, and
// the static file server lists no directories and serves no dot files.
func TestLandingPageServed(t *testing.T) {
	r := do(t, http.MethodGet, "/", nil, reqOpts{raw: true})
	if r.status != http.StatusOK || !strings.HasPrefix(r.header.Get("Content-Type"), "text/html") {
		t.Fatalf("GET /: %d %s", r.status, r.header.Get("Content-Type"))
	}
	if !bytes.Contains(r.body, []byte("CatIsland")) {
		t.Errorf("landing page does not name the product: %s", truncate(r.body))
	}
	for h, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := r.header.Get(h); got != want {
			t.Errorf("%s = %q, want %q", h, got, want)
		}
	}
	if csp := r.header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("CSP = %q", csp)
	}
	for _, path := range []string{"/.env", "/.git/config", "/assets/"} {
		if r := do(t, http.MethodGet, path, nil, reqOpts{raw: true}); r.status != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", path, r.status)
		}
	}
	if r := do(t, http.MethodPost, "/", "{}", reqOpts{raw: true}); r.status != http.StatusMethodNotAllowed {
		t.Errorf("POST /: %d, want 405", r.status)
	}
}

// TestAppLatestWithoutAPK: a server with no APK configured answers 404 not_found for the metadata and the file
// (ARCHITECTURE §10; the landing page degrades gracefully). A remote target may ship an APK: then both are 200.
func TestAppLatestWithoutAPK(t *testing.T) {
	meta := do(t, http.MethodGet, "/api/v1/app/latest", nil, reqOpts{})
	file := do(t, http.MethodGet, "/download/catan-island.apk", nil, reqOpts{raw: true})
	if tgt.proc == nil && meta.status == http.StatusOK {
		if file.status != http.StatusOK {
			t.Fatalf("metadata advertised but download is %d", file.status)
		}
		return
	}
	expectStatus(t, meta, http.StatusNotFound, "not_found")
	expectStatus(t, file, http.StatusNotFound, "not_found")
}

// TestAppLatestWithAPK starts a second server on a fixture APK and its `make apk` metadata file: the metadata is
// served as written plus the fixed download URL, and the download is the file itself.
func TestAppLatestWithAPK(t *testing.T) {
	p := needProc(t)
	dir := t.TempDir()
	apk := []byte("PK\x03\x04 catan-island e2e fixture, not a real APK")
	sum := sha256.Sum256(apk)
	apkPath := filepath.Join(dir, "catan-island.apk")
	meta := fmt.Sprintf(`{"version_name":"1.2.3","version_code":7,"sha256":"%s","size_bytes":%d}`,
		hex.EncodeToString(sum[:]), len(apk))
	if err := os.WriteFile(apkPath, apk, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(apkPath+".json", []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	port, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	second := &serverProc{dir: dir, bin: p.bin, logPath: filepath.Join(dir, "server.log")}
	env := append(append([]string{}, p.env...), "CATAN_HTTP_ADDR=127.0.0.1:"+port, "CATAN_APK_PATH="+apkPath,
		"CATAN_DB_DRIVER=sqlite", "CATAN_DB_DSN=", "CATAN_DB_PATH="+filepath.Join(dir, "apk.db"),
		// The main server already holds the admin port; this one runs with the admin off (last value wins).
		"CATAN_ADMIN_ADDR=", "CATAN_ADMIN_PASSWORD=")
	if err := second.startWith(env); err != nil {
		second.dumpLog(os.Stderr)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := second.stop(); err != nil {
			t.Errorf("stop second server: %v", err)
		}
	})
	base := "http://127.0.0.1:" + port

	res, err := httpClient.Get(base + "/api/v1/app/latest")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	vreq, _ := http.NewRequest(http.MethodGet, "http://e2e/api/v1/app/latest", nil)
	validateResponse(t, vreq, res.StatusCode, res.Header, body)
	var got struct {
		VersionName string `json:"version_name"`
		VersionCode int    `json:"version_code"`
		SHA256      string `json:"sha256"`
		SizeBytes   int    `json:"size_bytes"`
		URL         string `json:"url"`
	}
	if err := json.Unmarshal(body, &got); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("app/latest: %d %s", res.StatusCode, body)
	}
	if got.VersionName != "1.2.3" || got.VersionCode != 7 || got.SHA256 != hex.EncodeToString(sum[:]) ||
		got.SizeBytes != len(apk) || got.URL != "/download/catan-island.apk" {
		t.Fatalf("app/latest = %+v", got)
	}

	res, err = httpClient.Get(base + got.URL)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(file, apk) ||
		res.Header.Get("Content-Type") != "application/vnd.android.package-archive" {
		t.Fatalf("download: %d %q, %d bytes", res.StatusCode, res.Header.Get("Content-Type"), len(file))
	}
}
