package adminapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/store"
)

const v1 = "/api/admin/v1"

// adminRoutes are every route behind the admin session (A-50).
var adminRoutes = []struct{ method, path string }{
	{http.MethodGet, v1 + "/session"}, {http.MethodDelete, v1 + "/session"}, {http.MethodGet, v1 + "/overview"},
	{http.MethodGet, v1 + "/analytics/activity"}, {http.MethodGet, v1 + "/analytics/games"},
	{http.MethodGet, v1 + "/analytics/wins"}, {http.MethodGet, v1 + "/analytics/dice"},
	{http.MethodGet, v1 + "/analytics/economy"}, {http.MethodGet, v1 + "/analytics/actors"},
	{http.MethodGet, v1 + "/users"}, {http.MethodGet, v1 + "/users/1"},
	{http.MethodPost, v1 + "/users/1/ban"}, {http.MethodPost, v1 + "/users/1/unban"},
	{http.MethodPost, v1 + "/users/1/revoke-sessions"}, {http.MethodPost, v1 + "/users/1/remove-from-room"},
	{http.MethodPost, v1 + "/users/1/reset-nickname"}, {http.MethodGet, v1 + "/rooms/live"},
	{http.MethodPost, v1 + "/rooms/123456/quarantine"}, {http.MethodGet, v1 + "/games"},
	{http.MethodGet, v1 + "/games/1"}, {http.MethodGet, v1 + "/audit"}, {http.MethodGet, v1 + "/system"},
}

// TestUnauthenticated (A-50/A-54): no token, a player's token, a garbage token or ?token= are all 401.
func TestUnauthenticated(t *testing.T) {
	h := newHarness(t, nil)
	_, playerToken := h.player("ada")
	admin := h.login()
	for _, r := range adminRoutes {
		for name, tok := range map[string]string{"none": "", "player": playerToken, "garbage": "x"} {
			code, raw, _ := h.do(r.method, r.path, tok, "")
			if code != http.StatusUnauthorized || errorCode(t, raw) != "unauthenticated" {
				t.Errorf("%s %s with %s token: %d %s", r.method, r.path, name, code, raw)
			}
		}
	}
	h.expect(http.MethodGet, v1+"/overview?token="+admin, "", "", http.StatusUnauthorized, "unauthenticated")
	h.expect(http.MethodGet, v1+"/overview", admin, "", 0, "")
}

// TestLoginAndLogout: wrong password 401, bad body 400, session info has no token, logout ends the session.
func TestLoginAndLogout(t *testing.T) {
	h := newHarness(t, nil)
	h.expect(http.MethodPost, v1+"/session", "", `{"password":"nope"}`, http.StatusUnauthorized, "unauthenticated")
	h.expect(http.MethodPost, v1+"/session", "", `{"password":""}`, http.StatusBadRequest, "invalid_argument")
	h.expect(http.MethodPost, v1+"/session", "", `{"password":"`+strings.Repeat("a", 129)+`"}`,
		http.StatusBadRequest, "invalid_argument")
	h.expect(http.MethodPost, v1+"/session", "", `{"password":"x","user":"root"}`, http.StatusBadRequest,
		"invalid_argument")
	tok := h.login()
	var info struct {
		Token     *string `json:"token"`
		SessionID string  `json:"session_id8"`
	}
	mustJSON(t, h.expect(http.MethodGet, v1+"/session", tok, "", http.StatusOK, ""), &info)
	if info.Token != nil || len(info.SessionID) != 8 || strings.Contains(tok, info.SessionID) {
		t.Fatalf("session info %+v", info)
	}
	h.expect(http.MethodDelete, v1+"/session", tok, "", http.StatusNoContent, "")
	h.expect(http.MethodGet, v1+"/session", tok, "", http.StatusUnauthorized, "unauthenticated")
}

// TestPeerGate (A-52): a peer outside the CIDRs is refused before auth; X-Forwarded-For does not help.
func TestPeerGate(t *testing.T) {
	h := newHarness(t, nil)
	for _, path := range []string{v1 + "/session", v1 + "/overview", "/"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "10.1.2.3:5555"
		req.Header.Set("X-Forwarded-For", "127.0.0.1")
		req.Header.Set("X-Real-IP", "127.0.0.1")
		rec := httptest.NewRecorder()
		h.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"forbidden"`) {
			t.Errorf("%s from 10.1.2.3: %d %s", path, rec.Code, rec.Body)
		}
	}
}

// TestHeaders (A-53): exact CSP and the hardening headers on every admin response.
func TestHeaders(t *testing.T) {
	h := newHarness(t, nil)
	const csp = "default-src 'self'; img-src 'self' data:; font-src 'self'; style-src 'self'; script-src 'self'; " +
		"connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	_, _, hdr := h.do(http.MethodGet, v1+"/overview", "", "")
	want := map[string]string{
		"Content-Security-Policy": csp, "Cache-Control": "no-store", "X-Frame-Options": "DENY",
		"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
		"Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Resource-Policy": "same-origin",
		"X-Robots-Tag": "noindex, nofollow",
	}
	for k, v := range want {
		if got := hdr.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

// TestRangeValidation (A-55).
func TestRangeValidation(t *testing.T) {
	h := newHarness(t, nil)
	tok := h.login()
	today := time.Now().UTC().Format("2006-01-02")
	for _, q := range []string{"from=2026-02-01&to=2026-01-01", "from=2025-01-01&to=2026-01-03",
		"from=2026-13-01&to=2026-12-31", "from=2026-01-01", "tz_offset=900", "tz_offset=abc",
		"from=2019-12-31&to=2020-01-05", "from=2026-01-01&to=2099-01-01", "from=26-1-1&to=2026-01-02"} {
		h.expect(http.MethodGet, v1+"/analytics/activity?"+q, tok, "", http.StatusBadRequest, "invalid_argument")
	}
	var a struct {
		Range struct {
			From string `json:"from"`
			To   string `json:"to"`
			Days int    `json:"days"`
		} `json:"range"`
	}
	mustJSON(t, h.expect(http.MethodGet, v1+"/analytics/activity", tok, "", http.StatusOK, ""), &a)
	if a.Range.Days != 30 || a.Range.To != today {
		t.Fatalf("default range %+v (today %s)", a.Range, today)
	}
	h.expect(http.MethodGet, v1+"/analytics/nope", tok, "", http.StatusNotFound, "not_found")
}

// TestUserParams (A-56).
func TestUserParams(t *testing.T) {
	h := newHarness(t, nil)
	tok := h.login()
	for _, q := range []string{"limit=0", "limit=101", "offset=10001", "sort=nickname%3BDROP%20TABLE%20users",
		"order=sideways", "q=" + strings.Repeat("a", 41), "q=a%00b", "status=gone", "kind=root"} {
		h.expect(http.MethodGet, v1+"/users?"+q, tok, "", http.StatusBadRequest, "invalid_argument")
	}
	for _, q := range []string{"sort=zz", "status=x", "limit=-1", "offset=x"} {
		h.expect(http.MethodGet, v1+"/games?"+q, tok, "", http.StatusBadRequest, "invalid_argument")
	}
	for _, q := range []string{"action=drop", "target_type=x", "target_id=%27%20OR%201=1"} {
		h.expect(http.MethodGet, v1+"/audit?"+q, tok, "", http.StatusBadRequest, "invalid_argument")
	}
	// Unparseable query strings are refused whole: net/url would otherwise drop the pair and use the default.
	for _, q := range []string{"sort=id;DROP%20TABLE%20users", "status=banned;x", "q=%zz", "limit=1;offset=5"} {
		h.expect(http.MethodGet, v1+"/users?"+q, tok, "", http.StatusBadRequest, "invalid_argument")
	}
	h.expect(http.MethodGet, v1+"/overview?tz_offset=480;", tok, "", http.StatusBadRequest, "invalid_argument")
	h.expect(http.MethodGet, v1+"/users?q=%25&sort=win_rate&order=desc&limit=100", tok, "", http.StatusOK, "")
}

// TestBanBody (A-57).
func TestBanBody(t *testing.T) {
	h := newHarness(t, nil)
	tok := h.login()
	u, _ := h.player("ada")
	path := fmt.Sprintf("%s/users/%d/ban", v1, u.ID)
	for name, body := range map[string]string{
		"missing": `{}`, "empty": `{"reason":""}`, "long": `{"reason":"` + strings.Repeat("é", 201) + `"}`,
		"control": `{"reason":"a\u0007b"}`, "unknown": `{"reason":"x","ip":"1.2.3.4"}`,
		"two values": `{"reason":"x"}{"reason":"y"}`, "huge": `{"reason":"` + strings.Repeat("a", 17<<10) + `"}`,
		"not json": `reason=x`,
	} {
		if code, raw, _ := h.do(http.MethodPost, path, tok, body); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	tok = h.login() // the bad bodies above spent this session's write burst (writes are limited before validation)
	h.expect(http.MethodPost, v1+"/users/abc/ban", tok, `{"reason":"x"}`, http.StatusNotFound, "not_found")
	h.expect(http.MethodPost, v1+"/users/0/ban", tok, `{"reason":"x"}`, http.StatusNotFound, "not_found")
	h.expect(http.MethodPost, v1+"/users/424242/ban", tok, `{"reason":"x"}`, http.StatusNotFound, "not_found")
	h.expect(http.MethodGet, v1+"/users/424242", tok, "", http.StatusNotFound, "not_found")
	h.expect(http.MethodGet, v1+"/games/424242", tok, "", http.StatusNotFound, "not_found")
	h.expect(http.MethodPost, v1+"/rooms/abc/quarantine", tok, `{"reason":"x"}`, http.StatusNotFound, "not_found")
	h.expect(http.MethodPost, v1+"/rooms/999999/quarantine", tok, `{"reason":"x"}`, http.StatusNotFound,
		"not_found")
	h.expect(http.MethodGet, v1+"/nope", tok, "", http.StatusNotFound, "not_found")
}

// TestWriteLimiter (A-59): the 11th rapid write in one session is 429.
func TestWriteLimiter(t *testing.T) {
	h := newHarness(t, nil)
	tok := h.login()
	u, _ := h.player("ada")
	path := fmt.Sprintf("%s/users/%d/revoke-sessions", v1, u.ID)
	for i := range 10 {
		if code, raw, _ := h.do(http.MethodPost, path, tok, `{}`); code != http.StatusOK {
			t.Fatalf("write %d: %d %s", i+1, code, raw)
		}
	}
	h.expect(http.MethodPost, path, tok, `{}`, http.StatusTooManyRequests, "rate_limited")
	h.expect(http.MethodGet, v1+"/overview", tok, "", http.StatusOK, "") // reads have their own bucket
}

// TestOrigin (A-60).
func TestOrigin(t *testing.T) {
	h := newHarness(t, nil)
	tok := h.login()
	u, _ := h.player("ada")
	path := fmt.Sprintf("%s/users/%d/revoke-sessions", v1, u.ID)
	h.expect(http.MethodPost, path, tok, `{}`, http.StatusForbidden, "forbidden", header("Origin", "https://evil.example"))
	h.expect(http.MethodPost, v1+"/session", "", `{"password":"`+devPassword+`"}`, http.StatusForbidden, "forbidden",
		header("Origin", "null"))
	h.expect(http.MethodPost, path, tok, `{}`, http.StatusOK, "", header("Origin", h.srv.URL))
	h.expect(http.MethodPost, path, tok, `{}`, http.StatusOK, "")
}

// TestStaticSPA (A-61).
func TestStaticSPA(t *testing.T) {
	dir := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Harbourmaster</title>"), 0o600))
	must(os.MkdirAll(filepath.Join(dir, "assets"), 0o750))
	must(os.MkdirAll(filepath.Join(dir, "empty"), 0o750))
	must(os.WriteFile(filepath.Join(dir, "assets", "x.js"), []byte("1"), 0o600))
	must(os.WriteFile(filepath.Join(dir, ".env"), []byte("SECRET=1"), 0o600))
	h := newHarness(t, func(c *config.Config, _ *store.Analytics) { c.Admin.WebDir = dir })

	code, raw, hdr := h.do(http.MethodGet, "/", "", "")
	if code != http.StatusOK || !strings.Contains(string(raw), "Harbourmaster") || hdr.Get("Cache-Control") != "no-cache" {
		t.Fatalf("/: %d %q %q", code, raw, hdr.Get("Cache-Control"))
	}
	if code, _, hdr := h.do(http.MethodGet, "/assets/x.js", "", ""); code != http.StatusOK ||
		!strings.Contains(hdr.Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %q", code, hdr.Get("Cache-Control"))
	}
	for _, p := range []string{"/.env", "/empty/", "/assets/", "/missing.js"} {
		if code, raw, _ := h.do(http.MethodGet, p, "", ""); code != http.StatusNotFound || strings.Contains(string(raw),
			"SECRET") {
			t.Errorf("%s: %d %s", p, code, raw)
		}
	}
	bare := newHarness(t, nil)
	code, raw, _ = bare.do(http.MethodGet, "/", "", "")
	if code != http.StatusNotFound || errorCode(t, raw) != "not_found" {
		t.Fatalf("no web dir: %d %s", code, raw)
	}
}

// TestEmptyDatabase (A-39/A-63): every read answers 200 and schema-valid on an empty database.
func TestEmptyDatabase(t *testing.T) {
	h := newHarness(t, nil)
	tok := h.login()
	var o struct {
		Series      []struct{ NewUsers int } `json:"series_14d"`
		RecentGames []any                    `json:"recent_games"`
		RecentAudit []any                    `json:"recent_audit"`
	}
	mustJSON(t, h.expect(http.MethodGet, v1+"/overview?tz_offset=480", tok, "", http.StatusOK, ""), &o)
	if len(o.Series) != 14 || o.RecentGames == nil || len(o.RecentGames) != 0 || o.RecentAudit == nil {
		t.Fatalf("overview %+v", o)
	}
	for _, r := range adminRoutes {
		if r.method == http.MethodGet && !strings.Contains(r.path, "/1") {
			h.expect(r.method, r.path, tok, "", http.StatusOK, "")
		}
	}
}

// TestSlowReport (A-64): an analytics query past the timeout is 503 with the fixed message.
func TestSlowReport(t *testing.T) {
	h := newHarness(t, func(_ *config.Config, an *store.Analytics) { an.Timeout = time.Nanosecond })
	tok := h.login()
	raw := h.expect(http.MethodGet, v1+"/analytics/dice", tok, "", http.StatusServiceUnavailable, "unavailable")
	if !strings.Contains(string(raw), "report took too long; narrow the range") {
		t.Fatalf("message %s", raw)
	}
}

var tokenLike = regexp.MustCompile(`[A-Za-z0-9_-]{43}`)

// TestModeration (A-66/67/68 + ban semantics end to end): each action answers schema-valid, writes one audit row
// with documented keys and nothing token-like, and does what it says to the player.
func TestModeration(t *testing.T) {
	h := newHarness(t, nil)
	tok := h.login()
	ctx := context.Background()
	u, playerToken := h.player("ada")
	bob, _ := h.player("bob")
	number := h.finishedGame(bob) // bob's game runs while ada is moderated
	user := fmt.Sprintf("%s/users/%d", v1, u.ID)

	// A-67: not in a room.
	var res struct {
		Changed bool `json:"changed"`
		Effects struct {
			RoomEffect string `json:"room_effect"`
		} `json:"effects"`
	}
	mustJSON(t, h.expect(http.MethodPost, user+"/remove-from-room", tok, `{}`, http.StatusOK, ""), &res)
	if res.Changed || res.Effects.RoomEffect != "none" {
		t.Fatalf("remove from no room: %+v", res)
	}
	// A-68.
	h.expect(http.MethodPost, user+"/reset-nickname", tok, `{}`, http.StatusOK, "")
	if got, _ := h.st.GetUser(ctx, u.ID); got.Nickname != fmt.Sprintf("Player %d", u.ID) {
		t.Fatalf("nickname %q", got.Nickname)
	}
	// Ban: the player's token dies at once, login refused; unban restores login only.
	mustJSON(t, h.expect(http.MethodPost, user+"/ban", tok, `{"reason":"spam <b>"}`, http.StatusOK, ""), &res)
	if !res.Changed {
		t.Fatal("ban not changed")
	}
	if _, err := h.auth.Authenticate(ctx, playerToken); err == nil {
		t.Fatal("banned token still valid")
	}
	mustJSON(t, h.expect(http.MethodPost, user+"/ban", tok, `{"reason":"again"}`, http.StatusOK, ""), &res)
	if res.Changed {
		t.Fatal("second ban changed")
	}
	h.expect(http.MethodGet, user, tok, "", http.StatusOK, "")
	h.expect(http.MethodPost, user+"/unban", tok, `{}`, http.StatusOK, "")
	h.expect(http.MethodPost, user+"/unban", tok, `{"reason":"appeal"}`, http.StatusOK, "")
	h.expect(http.MethodPost, user+"/revoke-sessions", tok, `{}`, http.StatusOK, "")
	h.expect(http.MethodPost, v1+"/rooms/"+number+"/quarantine", tok, `{"reason":"stuck"}`, http.StatusOK, "")
	h.expect(http.MethodPost, v1+"/rooms/"+number+"/quarantine", tok, `{"reason":"stuck"}`, http.StatusNotFound,
		"not_found")

	entries, _, err := h.st.ListAudit(ctx, store.AuditFilter{}, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	allowed := map[string]bool{"reason": true, "old_nickname": true, "new_nickname": true, "room_number": true,
		"room_effect": true, "sessions_revoked": true, "changed": true, "game_id": true}
	for _, e := range entries {
		counts[e.Action]++
		if e.Outcome != store.OutcomeOK {
			t.Errorf("%s outcome %s", e.Action, e.Outcome)
		}
		for k, v := range e.Detail {
			if !allowed[k] {
				t.Errorf("%s detail key %q", e.Action, k)
			}
			if tokenLike.MatchString(fmt.Sprint(v)) {
				t.Errorf("%s detail %q looks like a token", e.Action, k)
			}
		}
	}
	want := map[string]int{"login_ok": 1, "remove_from_room": 1, "reset_nickname": 1, "ban": 2, "unban": 2,
		"revoke_sessions": 1, "quarantine_room": 1}
	for k, n := range want {
		if counts[k] != n {
			t.Errorf("audit %s: %d rows, want %d (all %v)", k, counts[k], n, counts)
		}
	}
	h.expect(http.MethodGet, v1+"/audit?action=ban&target_type=user&target_id="+fmt.Sprint(u.ID), tok, "", 0, "")
}

// TestReportsWithData: after a real game every report, list and detail answers schema-valid (A-58).
func TestReportsWithData(t *testing.T) {
	h := newHarness(t, nil)
	tok := h.login()
	owner, _ := h.player("ada")
	number := h.finishedGame(owner)
	deadline := time.Now().Add(60 * time.Second)
	for {
		if _, ok := h.m.UserRoomNumber(owner.ID); !ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("game in room %s did not finish", number)
		}
		h.expect(http.MethodGet, v1+"/rooms/live", tok, "", http.StatusOK, "")
		time.Sleep(100 * time.Millisecond)
	}
	if err := h.st.InsertOpsSample(context.Background(), time.Now().Truncate(time.Minute), 1, 0, 1); err != nil {
		t.Fatal(err)
	}
	for _, r := range adminRoutes {
		if r.method == http.MethodGet && !strings.Contains(r.path, "/1") {
			h.expect(r.method, r.path+"?tz_offset=-300", tok, "", http.StatusOK, "")
		}
	}
	var games struct {
		Games []struct {
			ID int64 `json:"id"`
		} `json:"games"`
	}
	mustJSON(t, h.expect(http.MethodGet, v1+"/games?status=finished&sort=duration", tok, "", http.StatusOK, ""),
		&games)
	if len(games.Games) != 1 {
		t.Fatalf("games %+v", games)
	}
	raw := h.expect(http.MethodGet, fmt.Sprintf("%s/games/%d", v1, games.Games[0].ID), tok, "", http.StatusOK, "")
	for _, secret := range []string{"init_json", "\"deck\"", "\"hand\"", "dev_cards"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("game detail leaks %s", secret)
		}
	}
	h.expect(http.MethodGet, fmt.Sprintf("%s/users/%d", v1, owner.ID), tok, "", http.StatusOK, "")
	h.expect(http.MethodGet, v1+"/users?q=ad&kind=dev&status=active&sort=games&order=desc", tok, "", http.StatusOK, "")
}
