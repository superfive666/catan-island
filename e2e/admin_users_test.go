package e2e

// Admin user management: docs/ADMIN-DESIGN.md §12.5 cases E-07..E-15, E-19, E-25 (semantics of §7.3).
// Test name ↔ matrix id:
//
//	TestAdminCaseE07UserSearch                 E-07
//	TestAdminCaseE08UserDetail                 E-08
//	TestAdminCaseE09BanLobbyGuest              E-09
//	TestAdminCaseE10BanLobbyOwner              E-10
//	TestAdminCaseE11BanMidGame                 E-11
//	TestAdminCaseE12Unban                      E-12
//	TestAdminCaseE13RevokeSessions             E-13
//	TestAdminCaseE14RemoveFromRoom             E-14
//	TestAdminCaseE15ResetNickname              E-15
//	TestAdminCaseE19ValidationAndInjection     E-19 (+ A-55/A-56 black box)
//	TestAdminCaseE25BodyLimits                 E-25 (+ A-57 black box)
//	TestAdminUserListExactCounts               §7.3 list semantics with a known seed (derived, see notes)

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func usersQuery(kv ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return "/users?" + v.Encode()
}

func listUsers(t *testing.T, kv ...string) adminUserList {
	t.Helper()
	var l adminUserList
	adminGet(t, usersQuery(kv...), &l)
	if l.Users == nil {
		t.Fatalf("users list: null array")
	}
	return l
}

// expectBanned checks the user-facing effects of a ban: 401 on the old token, dev login refused with 403
// forbidden "account suspended" (§7.3 step 5).
func expectBanned(t *testing.T, c *client) {
	t.Helper()
	expectStatus(t, do(t, http.MethodGet, "/api/v1/me", nil, reqOpts{token: c.token}), http.StatusUnauthorized,
		"unauthenticated")
	r := devLoginStatus(t, c.name)
	expectStatus(t, r, http.StatusForbidden, "forbidden")
	if msg := r.errMessage(); msg != "account suspended" {
		t.Errorf("banned dev login message %q", msg)
	}
	if strings.Contains(string(r.body), `"token"`) {
		t.Fatalf("banned dev login issued a session: %s", r.body)
	}
}

// auditFor returns the user's audit entries with action (newest first).
func auditFor(t *testing.T, targetType, targetID, action string) []adminAuditEntry {
	t.Helper()
	v := url.Values{"target_type": {targetType}, "target_id": {targetID}, "action": {action}, "limit": {"100"}}
	var l adminAuditList
	adminGet(t, "/audit?"+v.Encode(), &l)
	return l.Entries
}

// TestAdminCaseE07UserSearch — E-07: q by nickname finds a fresh dev user (kind dev); q=#id and q=id find it by
// id; a literal % is a valid (escaped) search.
func TestAdminCaseE07UserSearch(t *testing.T) {
	adminToken(t)
	c := login(t, "admfind")
	for _, q := range []string{c.user.Nickname, strings.ToUpper(c.user.Nickname), "#" + itoa(c.user.ID),
		itoa(c.user.ID)} {
		l := listUsers(t, "q", q, "limit", "100")
		u := l.find(c.user.ID)
		if u == nil {
			t.Fatalf("q=%q: user %d not listed (total %d)", q, c.user.ID, l.Total)
		}
		if u.Kind != "dev" || u.Status != "active" || u.Nickname != c.user.Nickname {
			t.Errorf("q=%q: %+v", q, *u)
		}
	}
	listUsers(t, "q", "%")
	listUsers(t, "q", "_")
	listUsers(t, "q", `\`)
	if l := listUsers(t, "q", c.user.Nickname, "kind", "google"); l.find(c.user.ID) != nil {
		t.Error("kind=google lists a dev user")
	}
	if l := listUsers(t, "q", c.user.Nickname, "status", "banned"); l.find(c.user.ID) != nil {
		t.Error("status=banned lists an active user")
	}
}

// TestAdminUserListExactCounts — §7.3 with a known seed: three users whose nicknames share a stem unique to this
// run ("lx<runID>a|b|c") are found exactly (total 3) on any database, page 2+1, sort by id and nickname in both
// directions, and an offset past the end is an empty page that still reports total 3.
func TestAdminUserListExactCounts(t *testing.T) {
	adminToken(t)
	stem := "lx" + runID
	var ids []int64
	for _, suffix := range []string{"a", "b", "c"} {
		ids = append(ids, loginName(t, stem+suffix).user.ID)
	}
	idsOf := func(l adminUserList) []int64 {
		out := []int64{}
		for _, u := range l.Users {
			out = append(out, u.ID)
		}
		return out
	}
	asc := listUsers(t, "q", stem, "sort", "id", "order", "asc")
	if asc.Total != 3 || fmt.Sprint(idsOf(asc)) != fmt.Sprint(ids) || asc.Limit != 25 || asc.Offset != 0 {
		t.Fatalf("q=%s sort id asc: total %d ids %v (want 3 %v), limit %d", stem, asc.Total, idsOf(asc), ids,
			asc.Limit)
	}
	desc := listUsers(t, "q", stem, "sort", "id", "order", "desc")
	if fmt.Sprint(idsOf(desc)) != fmt.Sprint([]int64{ids[2], ids[1], ids[0]}) {
		t.Fatalf("sort id desc: %v", idsOf(desc))
	}
	byNick := listUsers(t, "q", strings.ToUpper(stem), "sort", "nickname", "order", "desc")
	if fmt.Sprint(idsOf(byNick)) != fmt.Sprint([]int64{ids[2], ids[1], ids[0]}) {
		t.Fatalf("sort nickname desc (upper-case q): %v", idsOf(byNick))
	}
	p1 := listUsers(t, "q", stem, "sort", "id", "order", "asc", "limit", "2")
	p2 := listUsers(t, "q", stem, "sort", "id", "order", "asc", "limit", "2", "offset", "2")
	if p1.Total != 3 || p2.Total != 3 || fmt.Sprint(append(idsOf(p1), idsOf(p2)...)) != fmt.Sprint(ids) {
		t.Fatalf("pages: %v (total %d) + %v (total %d)", idsOf(p1), p1.Total, idsOf(p2), p2.Total)
	}
	past := listUsers(t, "q", stem, "offset", "3")
	if len(past.Users) != 0 || past.Total != 3 {
		t.Fatalf("offset past the end: %d users, total %d", len(past.Users), past.Total)
	}
	for _, u := range asc.Users {
		if u.Kind != "dev" || u.Status != "active" || u.Stats != (adminStats{}) || u.InRoom != nil {
			t.Errorf("seeded user row: %+v", u)
		}
	}
	if l := listUsers(t, "q", stem, "kind", "dev", "status", "active"); l.Total != 3 {
		t.Fatalf("kind=dev status=active total %d", l.Total)
	}
	for _, f := range [][]string{{"kind", "google"}, {"status", "banned"}} {
		if l := listUsers(t, "q", stem, f[0], f[1]); l.Total != 0 || len(l.Users) != 0 {
			t.Fatalf("%s=%s total %d", f[0], f[1], l.Total)
		}
	}
	for _, key := range []string{"id", "created_at", "last_login_at", "nickname", "games", "wins", "win_rate"} {
		for _, order := range []string{"asc", "desc"} {
			if l := listUsers(t, "q", stem, "sort", key, "order", order); l.Total != 3 {
				t.Fatalf("sort=%s order=%s: total %d", key, order, l.Total)
			}
		}
	}
}

// TestAdminCaseE08UserDetail — E-08: a new user has zero stats, is active and in no room; once it creates a room,
// in_room is that number (detail and list), and it shows as online while its socket is open.
func TestAdminCaseE08UserDetail(t *testing.T) {
	adminToken(t)
	c := loginClean(t, "admdet")
	d := adminUser(t, c.user.ID)
	if d.ID != c.user.ID || d.Status != "active" || d.InRoom != nil || d.Ban != nil || d.Kind != "dev" {
		t.Fatalf("fresh detail: %+v", d)
	}
	if d.Stats != (adminStats{}) || len(d.RecentGames) != 0 || d.SessionsActive < 1 {
		t.Fatalf("fresh detail: stats %+v, recent %d, sessions %d", d.Stats, len(d.RecentGames), d.SessionsActive)
	}
	if d.RecentGames == nil || d.Audit == nil {
		t.Fatal("fresh detail: null arrays")
	}
	rm := c.createRoom(map[string]any{"max_players": 3})
	ws := c.connectWS()
	ws.must(0, wsTimeout, "room.state", isType("room.state"))
	d = adminUser(t, c.user.ID)
	if d.InRoom == nil || *d.InRoom != rm.Number || !d.Online {
		t.Fatalf("after creating %s: in_room %v online %v", rm.Number, d.InRoom, d.Online)
	}
	if u := listUsers(t, "q", "#"+itoa(c.user.ID)).find(c.user.ID); u == nil || u.InRoom == nil ||
		*u.InRoom != rm.Number {
		t.Fatalf("list row in_room: %+v", u)
	}
	for _, p := range []string{"/users/999999999999999", "/users/0", "/users/abc", "/users/-1", "/users/01"} {
		r := adminCall(t, http.MethodGet, p, nil, true)
		expectStatus(t, r, http.StatusNotFound, "not_found")
	}
}

// TestAdminCaseE09BanLobbyGuest — E-09: banning a lobby guest revokes its session (401), closes its socket,
// removes its seat (the owner gets room.state without it), refuses its dev login (403), and is audited with the
// reason; room_effect = seat_removed.
func TestAdminCaseE09BanLobbyGuest(t *testing.T) {
	adminToken(t)
	a := loginClean(t, "admbana")
	b := loginClean(t, "admbanb")
	rm := a.createRoom(map[string]any{"max_players": 3})
	b.mustJoin(rm.Number, "")
	aw, bw := a.connectWS(), b.connectWS()
	aw.must(0, wsTimeout, "room.state with b", func(m wsMsg) bool {
		return m.Type == "room.state" && roomOf(t, m).seatOf(b.user.ID) >= 0
	})
	bw.must(0, wsTimeout, "hello", isType("hello"))
	from := len(aw.snapshot())

	reason := "e2e ban " + runID
	m := moderate(t, b.user.ID, "ban", map[string]string{"reason": reason})
	if !m.Changed || m.User.Status != "banned" || m.Effects.RoomEffect != "seat_removed" ||
		m.Effects.SessionsRevoked < 1 || m.Effects.RoomNumber == nil || *m.Effects.RoomNumber != rm.Number {
		t.Fatalf("ban result: %+v", m)
	}
	if _, err := bw.waitClosed(wsTimeout); err != nil {
		t.Fatalf("banned user's socket: %v", err)
	}
	aw.must(from, wsTimeout, "room.state without b", func(m wsMsg) bool {
		return m.Type == "room.state" && roomOf(t, m).seatOf(b.user.ID) < 0
	})
	expectBanned(t, b)
	if ws, res, err := dialWS(b.token); err == nil {
		_ = ws.CloseNow()
		t.Fatal("banned token reopened a socket")
	} else if res == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("banned token WS upgrade: %v", err)
	}

	d := adminUser(t, b.user.ID)
	if d.Status != "banned" || d.Ban == nil || d.Ban.Reason != reason || d.InRoom != nil || d.SessionsActive != 0 {
		t.Fatalf("banned detail: %+v", d)
	}
	entries := auditFor(t, "user", itoa(b.user.ID), "ban")
	if len(entries) != 1 || entries[0].Outcome != "ok" || entries[0].Detail["reason"] != reason {
		t.Fatalf("ban audit: %+v", entries)
	}
	if l := listUsers(t, "q", "#"+itoa(b.user.ID), "status", "banned"); l.find(b.user.ID) == nil {
		t.Fatal("status=banned does not list the banned user")
	}

	// A second ban keeps the original ban and reason (changed=false) and is audited again.
	again := moderate(t, b.user.ID, "ban", map[string]string{"reason": "second reason"})
	if again.Changed || again.Effects.RoomEffect != "none" {
		t.Fatalf("second ban: %+v", again)
	}
	if d := adminUser(t, b.user.ID); d.Ban == nil || d.Ban.Reason != reason {
		t.Fatalf("second ban replaced the reason: %+v", d.Ban)
	}
	if n := len(auditFor(t, "user", itoa(b.user.ID), "ban")); n != 2 {
		t.Fatalf("ban audit rows after the repeat: %d, want 2", n)
	}
}

// TestAdminCaseE10BanLobbyOwner — E-10: banning the lobby owner closes the room for everyone (owner_left);
// room_effect = room_closed.
func TestAdminCaseE10BanLobbyOwner(t *testing.T) {
	adminToken(t)
	a := loginClean(t, "admowna")
	b := loginClean(t, "admownb")
	rm := a.createRoom(map[string]any{"max_players": 3})
	b.mustJoin(rm.Number, "")
	bw := b.connectWS()
	bw.must(0, wsTimeout, "room.state", isType("room.state"))
	m := moderate(t, a.user.ID, "ban", map[string]string{"reason": "owner ban"})
	if m.Effects.RoomEffect != "room_closed" {
		t.Fatalf("ban owner: %+v", m)
	}
	_, msg := bw.must(0, wsTimeout, "room.closed", isType("room.closed"))
	if c := closedOf(t, msg); c.Number != rm.Number || c.Reason != "owner_left" {
		t.Fatalf("room.closed = %+v", c)
	}
	expectStatus(t, b.do(http.MethodGet, "/api/v1/rooms/current", nil), http.StatusNotFound, "not_found")
	if l := adminLive(t); l.find(rm.Number) != nil {
		t.Fatalf("closed room %s still live", rm.Number)
	}
	expectBanned(t, a)
}

// TestAdminCaseE11BanMidGame — E-11: banning one of two humans mid-game turns its seat into a bot for good
// (seat_to_bot); the other human keeps receiving game.state and the room stays playing with left_game true.
func TestAdminCaseE11BanMidGame(t *testing.T) {
	adminToken(t)
	a := loginClean(t, "admgama")
	b := loginClean(t, "admgamb")
	rm := a.createRoom(map[string]any{"max_players": 4, "max_rounds": 20})
	b.mustJoin(rm.Number, "")
	rm = a.start(rm.Number)
	bSeat := rm.seatOf(b.user.ID)
	aw := a.connectWS()
	_, first := aw.must(0, wsTimeout, "game.state", isType("game.state"))

	m := moderate(t, b.user.ID, "ban", map[string]string{"reason": "mid-game ban"})
	if m.Effects.RoomEffect != "seat_to_bot" || m.Effects.RoomNumber == nil || *m.Effects.RoomNumber != rm.Number {
		t.Fatalf("ban mid-game: %+v", m)
	}
	ver := stateOf(t, first).Version
	from := len(aw.snapshot())
	aw.must(from, 30*time.Second, "game.state after the ban", func(m wsMsg) bool {
		return m.Type == "game.state" && stateOf(t, m).Version > ver
	})
	live := adminLive(t).find(rm.Number)
	if live == nil || live.Status != "playing" || live.Game == nil {
		t.Fatalf("room %s after the ban: %+v", rm.Number, live)
	}
	if bSeat < 0 || bSeat >= len(live.Seats) || !live.Seats[bSeat].LeftGame {
		t.Fatalf("banned seat %d not left_game: %+v", bSeat, live.Seats)
	}
	if len(live.Game.PublicVP) != len(live.Seats) {
		t.Fatalf("public_vp %v for %d seats", live.Game.PublicVP, len(live.Seats))
	}
	expectBanned(t, b)
	if d := adminUser(t, b.user.ID); d.InRoom != nil {
		t.Fatalf("banned user still in room %v", *d.InRoom)
	}
}

// TestAdminCaseE12Unban — E-12: unban restores sign-in (no session is restored), status active, audited; a
// second unban is changed=false.
func TestAdminCaseE12Unban(t *testing.T) {
	adminToken(t)
	b := login(t, "admunban")
	moderate(t, b.user.ID, "ban", map[string]string{"reason": "to be lifted"})
	expectBanned(t, b)
	m := moderate(t, b.user.ID, "unban", map[string]string{"reason": "appeal accepted"})
	if !m.Changed || m.User.Status != "active" {
		t.Fatalf("unban: %+v", m)
	}
	expectStatus(t, do(t, http.MethodGet, "/api/v1/me", nil, reqOpts{token: b.token}), http.StatusUnauthorized,
		"unauthenticated") // the old session stays revoked
	again := login(t, "admunban")
	if again.user.ID != b.user.ID {
		t.Fatalf("re-login as another user: %d vs %d", again.user.ID, b.user.ID)
	}
	if d := adminUser(t, b.user.ID); d.Status != "active" || d.Ban != nil {
		t.Fatalf("after unban: %+v", d)
	}
	if e := auditFor(t, "user", itoa(b.user.ID), "unban"); len(e) != 1 || e[0].Outcome != "ok" {
		t.Fatalf("unban audit: %+v", e)
	}
	if m := moderate(t, b.user.ID, "unban", nil); m.Changed {
		t.Fatalf("unban of an active user: %+v", m)
	}
}

// TestAdminCaseE13RevokeSessions — E-13: revoking sessions logs the user out everywhere but keeps its seat: after
// a fresh login rooms/current still returns the room.
func TestAdminCaseE13RevokeSessions(t *testing.T) {
	adminToken(t)
	a := loginClean(t, "admrevoke")
	rm := a.createRoom(map[string]any{"max_players": 3})
	aw := a.connectWS()
	aw.must(0, wsTimeout, "room.state", isType("room.state"))
	m := moderate(t, a.user.ID, "revoke-sessions", nil)
	if m.Effects.SessionsRevoked < 1 || m.User.Status != "active" {
		t.Fatalf("revoke: %+v", m)
	}
	expectStatus(t, do(t, http.MethodGet, "/api/v1/me", nil, reqOpts{token: a.token}), http.StatusUnauthorized,
		"unauthenticated")
	if _, err := aw.waitClosed(wsTimeout); err != nil {
		t.Fatalf("socket after revoke: %v", err)
	}
	again := loginClean(t, "admrevoke")
	r := again.do(http.MethodGet, "/api/v1/rooms/current", nil)
	expectStatus(t, r, http.StatusOK, "")
	var cur room
	r.decode(t, &cur)
	if cur.Number != rm.Number {
		t.Fatalf("rooms/current after revoke: %s, want %s", cur.Number, rm.Number)
	}
	if e := auditFor(t, "user", itoa(a.user.ID), "revoke_sessions"); len(e) != 1 {
		t.Fatalf("revoke audit: %+v", e)
	}
}

// TestAdminCaseE14RemoveFromRoom — E-14: remove-from-room takes the user out with player semantics (a lone lobby
// owner closes the room), does not ban; repeating is 200 changed=false room_effect none.
func TestAdminCaseE14RemoveFromRoom(t *testing.T) {
	adminToken(t)
	a := loginClean(t, "admremove")
	rm := a.createRoom(map[string]any{"max_players": 3})
	m := moderate(t, a.user.ID, "remove-from-room", nil)
	if !m.Changed || m.Effects.RoomEffect != "room_closed" || m.Effects.RoomNumber == nil ||
		*m.Effects.RoomNumber != rm.Number || m.User.Status != "active" {
		t.Fatalf("remove: %+v", m)
	}
	expectStatus(t, a.do(http.MethodGet, "/api/v1/rooms/current", nil), http.StatusNotFound, "not_found")
	a.me() // not banned, session intact
	again := moderate(t, a.user.ID, "remove-from-room", nil)
	if again.Changed || again.Effects.RoomEffect != "none" || again.Effects.RoomNumber != nil {
		t.Fatalf("second remove: %+v", again)
	}
	if e := auditFor(t, "user", itoa(a.user.ID), "remove_from_room"); len(e) != 2 {
		t.Fatalf("remove audit rows: %d, want 2", len(e))
	}
}

// TestAdminCaseE15ResetNickname — E-15: reset-nickname sets "Player <id>", /me shows it, a roommate receives a
// room.state with it, and the audit keeps old and new.
func TestAdminCaseE15ResetNickname(t *testing.T) {
	adminToken(t)
	a := loginClean(t, "admnick")
	b := loginClean(t, "admnickb")
	rm := a.createRoom(map[string]any{"max_players": 3})
	b.mustJoin(rm.Number, "")
	bw := b.connectWS()
	bw.must(0, wsTimeout, "room.state", isType("room.state"))
	want := fmt.Sprintf("Player %d", a.user.ID)
	m := moderate(t, a.user.ID, "reset-nickname", nil)
	if m.User.Nickname != want {
		t.Fatalf("reset: nickname %q, want %q", m.User.Nickname, want)
	}
	if u := a.me(); u.Nickname != want {
		t.Fatalf("/me nickname %q", u.Nickname)
	}
	bw.must(0, wsTimeout, "room.state with the reset nickname", func(m wsMsg) bool {
		if m.Type != "room.state" {
			return false
		}
		for _, s := range roomOf(t, m).Seats {
			if s.UserID == a.user.ID && s.Nickname == want {
				return true
			}
		}
		return false
	})
	e := auditFor(t, "user", itoa(a.user.ID), "reset_nickname")
	if len(e) != 1 || e[0].Detail["old_nickname"] != a.user.Nickname || e[0].Detail["new_nickname"] != want {
		t.Fatalf("reset audit: %+v", e)
	}
}

// TestAdminCaseE19ValidationAndInjection — E-19 (+ A-55/A-56 black box): out-of-bounds range, pagination and
// sort parameters are 400; an injection attempt in q is an ordinary (empty) search, and the table is intact.
func TestAdminCaseE19ValidationAndInjection(t *testing.T) {
	adminToken(t)
	before := listUsers(t).Total
	today := time.Now().UTC()
	day := func(d int) string { return today.AddDate(0, 0, d).Format(time.DateOnly) }
	bad := []string{
		"/analytics/activity?from=" + day(0) + "&to=" + day(-5),
		"/analytics/activity?from=" + day(-400) + "&to=" + day(0),
		"/analytics/dice?from=2026-13-01&to=2026-13-02",
		"/analytics/games?from=" + day(-3),
		"/analytics/wins?to=" + day(0),
		"/analytics/economy?tz_offset=900",
		"/analytics/actors?tz_offset=abc",
		"/analytics/activity?from=2019-12-30&to=2020-01-02",
		"/analytics/activity?from=" + day(0) + "&to=" + day(3),
		"/overview?tz_offset=-721",
		usersQuery("sort", "id;DROP TABLE users"),
		usersQuery("sort", "nickname;DROP TABLE users"),
		usersQuery("order", "sideways"),
		usersQuery("limit", "0"),
		usersQuery("limit", "101"),
		usersQuery("offset", "10001"),
		usersQuery("offset", "-1"),
		usersQuery("status", "deleted"),
		usersQuery("kind", "admin"),
		usersQuery("q", strings.Repeat("a", 41)),
		usersQuery("q", "a\x00b"),
		"/games?status=lost",
		"/games?sort=winner",
		"/games?limit=101",
		"/audit?limit=101",
		"/audit?target_id=DROP%20TABLE",
		"/audit?target_id=" + strings.Repeat("a", 33),
	}
	for _, p := range bad {
		r := adminCall(t, http.MethodGet, p, nil, false)
		if r.status != http.StatusBadRequest || r.errCode() != "invalid_argument" {
			t.Errorf("GET %s: %d %s, want 400 invalid_argument", p, r.status, truncate(r.body))
		}
		if strings.Contains(strings.ToLower(string(r.body)), "sql") {
			t.Errorf("GET %s: error mentions SQL: %s", p, truncate(r.body))
		}
	}
	inj := listUsers(t, "q", "%' OR 1=1 --")
	if exactCounts() && inj.Total != 0 {
		t.Errorf("injection search matched %d users", inj.Total)
	}
	listUsers(t, "q", `'; DROP TABLE users; --`)
	if after := listUsers(t).Total; after != before {
		t.Fatalf("users total %d -> %d around the injection attempts", before, after)
	}
	for _, p := range []string{"/analytics/activity?from=" + day(-365) + "&to=" + day(0),
		"/analytics/activity?from=" + day(0) + "&to=" + day(1), "/overview?tz_offset=840",
		"/overview?tz_offset=-720", usersQuery("limit", "100", "offset", "10000")} {
		adminGet(t, p, nil)
	}
}

// TestAdminCaseE25BodyLimits — E-25 (+ A-57 black box): oversize, unknown-field, multi-value, empty and
// out-of-bounds ban bodies are 400 and ban nobody; a malformed or unknown id is 404.
func TestAdminCaseE25BodyLimits(t *testing.T) {
	adminToken(t)
	c := login(t, "admbody")
	path := "/users/" + itoa(c.user.ID) + "/ban"
	for name, body := range map[string]any{
		"17 KiB":        `{"reason":"` + strings.Repeat("x", 17<<10) + `"}`,
		"unknown field": map[string]string{"reason": "ok", "until": "never"},
		"two values":    `{"reason":"a"}{"reason":"b"}`,
		"not json":      `reason=a`,
		"missing":       `{}`,
		"empty reason":  map[string]string{"reason": "   "},
		"201 runes":     map[string]string{"reason": strings.Repeat("é", 201)},
		"control char":  map[string]string{"reason": "bad\u0007reason"},
	} {
		r := adminPost(t, path, body)
		if r.status != http.StatusBadRequest || r.errCode() != "invalid_argument" {
			t.Errorf("%s: %d %s, want 400", name, r.status, truncate(r.body))
		}
	}
	if d := adminUser(t, c.user.ID); d.Status != "active" {
		t.Fatalf("a rejected body banned the user: %+v", d)
	}
	c.me()
	ok := map[string]string{"reason": "fine"}
	for _, p := range []string{"/users/abc/ban", "/users/0/ban", "/users/999999999999999/ban"} {
		r := adminCall(t, http.MethodPost, p, ok, true)
		expectStatus(t, r, http.StatusNotFound, "not_found")
	}
	for _, action := range []string{"unban", "revoke-sessions", "remove-from-room", "reset-nickname"} {
		r := adminCall(t, http.MethodPost, "/users/999999999999999/"+action, nil, false)
		expectStatus(t, r, http.StatusNotFound, "not_found")
	}
}
