package e2e

// Admin access gating: docs/ADMIN-DESIGN.md §12.5 cases E-01, E-02(a), E-03, E-04, E-05, E-23, E-24, E-26, E-27,
// plus the black-box twins of A-50 (every route 401), A-54 (?token= ignored) and §4.3 (unknown routes, wrong
// methods). Test name ↔ matrix id:
//
//	TestAdminCaseE01SessionLifecycle          E-01
//	TestAdminCaseE02aWrongPassword            E-02(a)   (E-02(b) is admin_zz_lockout_test.go)
//	TestAdminCaseE03PublicListenerHasNoAdmin  E-03
//	TestAdminCaseE04PlayerTokenRejected       E-04 (+ A-50 black box: every route)
//	TestAdminCaseE05AdminTokenNotAPlayer      E-05
//	TestAdminCaseE23ProductionRefusesPlaintext E-23
//	TestAdminCaseE24AdminOffByDefault         E-24
//	TestAdminCaseE26CrossOriginWriteRefused   E-26 (+ A-60 same-origin / no Origin)
//	TestAdminCaseE27SecurityHeaders           E-27
//	TestAdminRoutesNeedAToken                 A-50 / A-54 black box
//	TestAdminUnknownRoutesAndMethods          §4.3 step 5 (deny by default)

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// adminRoutes are the 23 routes of §8.2 with concrete paths (ids need not exist: auth comes first).
var adminRoutes = []struct{ method, path string }{
	{http.MethodGet, "/session"},
	{http.MethodDelete, "/session"},
	{http.MethodGet, "/overview"},
	{http.MethodGet, "/analytics/activity"},
	{http.MethodGet, "/analytics/games"},
	{http.MethodGet, "/analytics/dice"},
	{http.MethodGet, "/analytics/wins"},
	{http.MethodGet, "/analytics/economy"},
	{http.MethodGet, "/analytics/actors"},
	{http.MethodGet, "/users"},
	{http.MethodGet, "/users/1"},
	{http.MethodPost, "/users/1/ban"},
	{http.MethodPost, "/users/1/unban"},
	{http.MethodPost, "/users/1/revoke-sessions"},
	{http.MethodPost, "/users/1/remove-from-room"},
	{http.MethodPost, "/users/1/reset-nickname"},
	{http.MethodGet, "/rooms/live"},
	{http.MethodPost, "/rooms/123456/quarantine"},
	{http.MethodGet, "/games"},
	{http.MethodGet, "/games/1"},
	{http.MethodGet, "/audit"},
	{http.MethodGet, "/system"},
}

// routeBody is a well-formed body for the POST routes, so only authentication can fail.
func routeBody(method string) any {
	if method != http.MethodPost {
		return nil
	}
	return map[string]string{"reason": "e2e auth gate"}
}

// TestAdminCaseE01SessionLifecycle — E-01: login → GET session → DELETE → GET: 200, 200 (token null), 204, 401.
func TestAdminCaseE01SessionLifecycle(t *testing.T) {
	needAdmin(t)
	token := adminLogin(t)
	r := adminDo(t, http.MethodGet, "/session", nil, adminOpts{token: token})
	expectStatus(t, r, http.StatusOK, "")
	var s adminSession
	r.decode(t, &s)
	if s.Token != nil {
		t.Fatalf("GET /session echoes the token")
	}
	if len(s.SessionID8) != 8 || s.IdleTimeoutSeconds <= 0 || s.IP == "" {
		t.Fatalf("session info: %+v", s)
	}
	if bytes.Contains(r.body, []byte(token)) {
		t.Fatal("GET /session body contains the token")
	}
	expectStatus(t, adminDo(t, http.MethodDelete, "/session", nil, adminOpts{token: token}), http.StatusNoContent, "")
	expectStatus(t, adminDo(t, http.MethodGet, "/session", nil, adminOpts{token: token}), http.StatusUnauthorized,
		"unauthenticated")
}

// TestAdminCaseE02aWrongPassword — E-02(a): one wrong password → 401 unauthenticated; out-of-bounds passwords
// (empty, 129 bytes) → 400 (§4.2), never a session.
func TestAdminCaseE02aWrongPassword(t *testing.T) {
	needAdmin(t)
	r := adminDo(t, http.MethodPost, "/session", map[string]string{"password": "not-the-" + runID}, adminOpts{})
	expectStatus(t, r, http.StatusUnauthorized, "unauthenticated")
	if bytes.Contains(r.body, []byte("token")) {
		t.Fatalf("failed login body mentions a token: %s", r.body)
	}
	for name, pw := range map[string]string{"empty": "", "129 bytes": strings.Repeat("x", 129)} {
		r := adminDo(t, http.MethodPost, "/session", map[string]string{"password": pw}, adminOpts{})
		if r.status != http.StatusBadRequest && r.status != http.StatusTooManyRequests {
			t.Errorf("%s password: %d %s, want 400", name, r.status, truncate(r.body))
		}
	}
}

// TestAdminCaseE03PublicListenerHasNoAdmin — E-03: the public listener answers JSON 404 for admin paths, with and
// without a valid admin token (S-01).
func TestAdminCaseE03PublicListenerHasNoAdmin(t *testing.T) {
	token := adminToken(t)
	for _, tok := range []string{"", token} {
		for _, rt := range []struct{ method, path string }{
			{http.MethodGet, adminPrefix + "/overview"},
			{http.MethodPost, adminPrefix + "/session"},
			{http.MethodGet, adminPrefix + "/session"},
		} {
			var body any
			if rt.method == http.MethodPost {
				body = map[string]string{"password": "not-sent-to-the-public-port"}
			}
			r := do(t, rt.method, rt.path, body, reqOpts{token: tok, raw: true})
			if r.status != http.StatusNotFound || r.errCode() != "not_found" ||
				!strings.HasPrefix(r.header.Get("Content-Type"), "application/json") {
				t.Errorf("public %s %s (token=%v): %d %s", rt.method, rt.path, tok != "", r.status, truncate(r.body))
			}
		}
	}
}

// TestAdminCaseE04PlayerTokenRejected — E-04: a dev player's session token is never an admin credential: 401 on
// every admin route (dev users are players, never admins, §4.5).
func TestAdminCaseE04PlayerTokenRejected(t *testing.T) {
	needAdmin(t)
	p := login(t, "admplayer")
	for _, rt := range adminRoutes {
		r := adminDo(t, rt.method, rt.path, routeBody(rt.method), adminOpts{token: p.token})
		if r.status != http.StatusUnauthorized || r.errCode() != "unauthenticated" {
			t.Errorf("player token on %s %s: %d %s", rt.method, rt.path, r.status, truncate(r.body))
		}
	}
	// The player's own session is untouched by the attempt.
	if u := p.me(); u.ID != p.user.ID {
		t.Fatalf("me after admin attempts: %+v", u)
	}
}

// TestAdminCaseE05AdminTokenNotAPlayer — E-05: an admin token on the public API is an unknown player token: 401.
func TestAdminCaseE05AdminTokenNotAPlayer(t *testing.T) {
	token := adminToken(t)
	expectStatus(t, do(t, http.MethodGet, "/api/v1/me", nil, reqOpts{token: token}), http.StatusUnauthorized,
		"unauthenticated")
	ws, res, err := dialWS(token)
	if err == nil {
		_ = ws.CloseNow()
		t.Fatal("admin token opened a player WebSocket")
	}
	if res == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("admin token on the WS upgrade: %v (response %v)", err, res)
	}
}

// TestAdminRoutesNeedAToken — A-50/A-54 black box: every route without a token, with an unknown token, and with a
// valid token passed only as ?token= answers 401 unauthenticated.
func TestAdminRoutesNeedAToken(t *testing.T) {
	token := adminToken(t)
	for _, rt := range adminRoutes {
		for name, o := range map[string]adminOpts{"no token": {}, "unknown token": {token: strings.Repeat("A", 43)}} {
			r := adminDo(t, rt.method, rt.path, routeBody(rt.method), o)
			if r.status != http.StatusUnauthorized || r.errCode() != "unauthenticated" {
				t.Errorf("%s %s (%s): %d %s", rt.method, rt.path, name, r.status, truncate(r.body))
			}
		}
	}
	for _, p := range []string{"/session?token=" + token, "/overview?token=" + token} {
		r := adminDo(t, http.MethodGet, p, nil, adminOpts{})
		if r.status != http.StatusUnauthorized {
			t.Errorf("GET %s without a header: %d, want 401", strings.Split(p, "?")[0], r.status)
		}
	}
}

// TestAdminUnknownRoutesAndMethods — §4.3: anything under /api/ that is not an admin route is a JSON 404; a wrong
// method on a real route is a JSON error (404 or 405, never 2xx); the session route needs its exact method.
func TestAdminUnknownRoutesAndMethods(t *testing.T) {
	token := adminToken(t)
	for _, p := range []string{
		"/api/admin/v1/nope", "/api/admin/v2/overview", "/api/v1/me", "/api/admin/v1/users/1/delete",
		"/api/admin/v1/analytics/nope", "/api/admin/v1/users/abc", "/api/admin/v1/games/0",
		"/api/admin/v1/users/12345678901234567890", "/api/admin/v1/rooms/12345/quarantine",
		"/api/admin/v1/rooms/0123456/quarantine",
	} {
		method := http.MethodGet
		if strings.HasSuffix(p, "/quarantine") || strings.HasSuffix(p, "/delete") {
			method = http.MethodPost
		}
		r := adminDo(t, method, p, routeBody(method), adminOpts{token: token, raw: true})
		if r.status != http.StatusNotFound || r.errCode() != "not_found" {
			t.Errorf("%s %s: %d %s, want JSON 404", method, p, r.status, truncate(r.body))
		}
	}
	for _, rt := range []struct{ method, path string }{
		{http.MethodPut, "/session"},
		{http.MethodPatch, "/users/1"},
		{http.MethodDelete, "/users/1"},
		{http.MethodGet, "/users/1/ban"},
		{http.MethodPost, "/overview"},
		{http.MethodDelete, "/audit"},
		{http.MethodPut, "/rooms/123456/quarantine"},
	} {
		r := adminDo(t, rt.method, rt.path, nil, adminOpts{token: token, raw: true})
		if (r.status != http.StatusNotFound && r.status != http.StatusMethodNotAllowed) || r.errCode() == "" {
			t.Errorf("%s %s: %d %s, want a JSON 404/405", rt.method, rt.path, r.status, truncate(r.body))
		}
	}
}

// TestAdminCaseE26CrossOriginWriteRefused — E-26 (+ A-60 black box): a write with a foreign Origin is 403 and
// changes nothing; the same write with the listener's own Origin, or with no Origin, succeeds.
func TestAdminCaseE26CrossOriginWriteRefused(t *testing.T) {
	token := adminToken(t)
	victim := login(t, "admorigin")
	path := "/users/" + itoa(victim.user.ID)
	var r resp
	for attempt := 0; attempt < 60; attempt++ {
		r = adminDo(t, http.MethodPost, path+"/ban", map[string]string{"reason": "csrf probe"},
			adminOpts{token: token, origin: "https://evil.example"})
		if r.status != http.StatusTooManyRequests {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	expectStatus(t, r, http.StatusForbidden, "forbidden")
	if d := adminUser(t, victim.user.ID); d.Status != "active" {
		t.Fatalf("cross-origin ban took effect: %s", d.Status)
	}
	victim.me() // the player session survived
	for _, origin := range []string{tgt.adminURL, ""} {
		for attempt := 0; attempt < 60; attempt++ {
			r = adminDo(t, http.MethodPost, path+"/unban", nil, adminOpts{token: token, origin: origin})
			if r.status != http.StatusTooManyRequests {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
		expectStatus(t, r, http.StatusOK, "")
	}
}

// TestAdminCaseE27SecurityHeaders — E-27 (+ A-53 black box): hardening headers on success and error responses.
func TestAdminCaseE27SecurityHeaders(t *testing.T) {
	token := adminToken(t)
	for name, r := range map[string]resp{
		"200": adminDo(t, http.MethodGet, "/session", nil, adminOpts{token: token}),
		"401": adminDo(t, http.MethodGet, "/overview", nil, adminOpts{}),
		"404": adminDo(t, http.MethodGet, "/api/admin/v1/nope", nil, adminOpts{token: token, raw: true}),
	} {
		csp := r.header.Get("Content-Security-Policy")
		for _, d := range []string{"frame-ancestors 'none'", "default-src 'self'", "object-src 'none'",
			"base-uri 'none'"} {
			if !strings.Contains(csp, d) {
				t.Errorf("%s: CSP %q lacks %q", name, csp, d)
			}
		}
		for h, want := range map[string]string{
			"Cache-Control":                "no-store",
			"X-Content-Type-Options":       "nosniff",
			"X-Frame-Options":              "DENY",
			"Referrer-Policy":              "no-referrer",
			"Cross-Origin-Opener-Policy":   "same-origin",
			"Cross-Origin-Resource-Policy": "same-origin",
		} {
			if got := r.header.Get(h); got != want {
				t.Errorf("%s: %s = %q, want %q", name, h, got, want)
			}
		}
		if got := r.header.Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
			t.Errorf("%s: X-Robots-Tag = %q", name, got)
		}
		if r.header.Get("Set-Cookie") != "" {
			t.Errorf("%s: the admin sets a cookie", name)
		}
	}
}

// TestAdminCaseE23ProductionRefusesPlaintext — E-23 (S-02): the binary with CATAN_ENV=production and a plaintext
// admin password exits non-zero within 10 s, names CATAN_ADMIN_PASSWORD and never prints the password.
func TestAdminCaseE23ProductionRefusesPlaintext(t *testing.T) {
	p := needProc(t)
	httpPort, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	adminPort, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	pw, err := randomPassword(24)
	if err != nil {
		t.Fatal(err)
	}
	env := append(envWithoutCatan(), "CATAN_ENV=production",
		"CATAN_HTTP_ADDR=127.0.0.1:"+httpPort,
		"CATAN_ADMIN_ADDR=127.0.0.1:"+adminPort,
		"CATAN_ADMIN_PASSWORD="+pw,
		"CATAN_DB_DRIVER=sqlite",
		"CATAN_DB_PATH="+filepath.Join(t.TempDir(), "prod.db"),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.bin)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("server still running after 10 s (it must refuse to start); output:\n%s", truncate(out))
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() == 0 {
		t.Fatalf("exit: %v; output:\n%s", err, truncate(out))
	}
	if !bytes.Contains(out, []byte("CATAN_ADMIN_PASSWORD")) {
		t.Errorf("the startup error does not name CATAN_ADMIN_PASSWORD:\n%s", truncate(out))
	}
	if bytes.Contains(out, []byte(pw)) {
		t.Error("the startup output echoes the admin password")
	}
}

// TestAdminCaseE24AdminOffByDefault — E-24 (S-01): a second server without any admin variable (fresh temp DB,
// free ports) is healthy, nothing listens on the would-be admin port and the public listener 404s the admin API.
func TestAdminCaseE24AdminOffByDefault(t *testing.T) {
	p := needProc(t)
	dir := t.TempDir()
	httpPort, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	adminPort, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	env := []string{}
	for _, e := range p.env {
		k, _, _ := strings.Cut(e, "=")
		if strings.HasPrefix(k, "CATAN_ADMIN_") || strings.HasPrefix(k, "CATAN_DB_") || k == "CATAN_HTTP_ADDR" {
			continue
		}
		env = append(env, e)
	}
	env = append(env, "CATAN_HTTP_ADDR=127.0.0.1:"+httpPort, "CATAN_DB_DRIVER=sqlite",
		"CATAN_DB_PATH="+filepath.Join(dir, "off.db"))
	off := &serverProc{dir: dir, bin: p.bin, logPath: filepath.Join(dir, "server.log")}
	if err := off.startWith(env); err != nil {
		off.dumpLog(os.Stderr)
		t.Fatalf("start a server without admin vars: %v", err)
	}
	t.Cleanup(func() {
		if err := off.stop(); err != nil {
			t.Errorf("stop: %v", err)
		}
	})
	base := "http://127.0.0.1:" + httpPort
	if r := do(t, http.MethodGet, "/healthz", nil, reqOpts{base: base}); r.status != http.StatusOK {
		t.Fatalf("healthz: %d", r.status)
	}
	if c, err := net.DialTimeout("tcp", "127.0.0.1:"+adminPort, 2*time.Second); err == nil {
		_ = c.Close()
		t.Fatalf("something listens on the would-be admin port %s", adminPort)
	}
	for _, method := range []string{http.MethodPost, http.MethodGet} {
		var body any
		if method == http.MethodPost {
			body = map[string]string{"password": "harbourmaster-dev"}
		}
		r := do(t, method, adminPrefix+"/session", body, reqOpts{base: base, raw: true})
		if r.status != http.StatusNotFound || r.errCode() != "not_found" {
			t.Errorf("%s %s/session with the admin off: %d %s", method, adminPrefix, r.status, truncate(r.body))
		}
	}
}

// envWithoutCatan is the process environment minus every CATAN_* variable (a developer shell must not leak
// settings into a child server).
func envWithoutCatan() []string {
	var out []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "CATAN_") {
			out = append(out, e)
		}
	}
	return out
}
