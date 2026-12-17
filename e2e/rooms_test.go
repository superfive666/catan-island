package e2e

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"
)

// TestCreateRoomBounds: defaults, both ends of max_players 3–4 and max_rounds 20–100, and every invalid body is a
// 400 that creates nothing.
func TestCreateRoomBounds(t *testing.T) {
	for _, tc := range []struct {
		name               string
		body               map[string]any
		players, maxRounds int
	}{
		{"defaults", map[string]any{}, 4, 60},
		{"lower bounds", map[string]any{"max_players": 3, "max_rounds": 20}, 3, 20},
		{"upper bounds", map[string]any{"max_players": 4, "max_rounds": 100}, 4, 100},
	} {
		c := loginClean(t, "cb"+tc.name[:2])
		rm := c.createRoom(tc.body)
		if rm.MaxPlayers != tc.players || rm.MaxRounds != tc.maxRounds || rm.Status != "open" || rm.HasPassword ||
			rm.OwnerID != c.user.ID || len(rm.Seats) != tc.players || rm.seatOf(c.user.ID) != 0 {
			t.Errorf("%s: room %+v", tc.name, rm)
		}
		c.leave(rm.Number)
	}

	bad := loginClean(t, "cbbad")
	bodies := map[string]string{
		"two players":       `{"max_players":2}`,
		"five players":      `{"max_players":5}`,
		"19 rounds":         `{"max_rounds":19}`,
		"101 rounds":        `{"max_rounds":101}`,
		"short password":    `{"password":"12345"}`,
		"letters password":  `{"password":"abcdef"}`,
		"unknown field":     `{"mode":"ranked"}`,
		"players as string": `{"max_players":"4"}`,
	}
	for name, body := range invalidExamples(t, "CreateRoomRequest") {
		bodies[name] = body
	}
	for name, body := range bodies {
		if r := bad.do(http.MethodPost, "/api/v1/rooms", body); r.status != http.StatusBadRequest ||
			r.errCode() != "invalid_argument" {
			t.Errorf("%s: %d %s", name, r.status, truncate(r.body))
		}
	}
	expectStatus(t, bad.do(http.MethodGet, "/api/v1/rooms/current", nil), http.StatusNotFound, "not_found")
}

// TestRoomPassword: the 6-digit password gates joining (missing and wrong are 403 wrong_password), a member's
// re-join is idempotent, and the room never echoes the password.
func TestRoomPassword(t *testing.T) {
	owner := loginClean(t, "pwown")
	guest := loginClean(t, "pwgst")
	rm := owner.createRoom(map[string]any{"password": "042137", "max_players": 3})
	if !rm.HasPassword {
		t.Fatalf("has_password false: %+v", rm)
	}
	expectStatus(t, guest.join(rm.Number, ""), http.StatusForbidden, "wrong_password")
	expectStatus(t, guest.join(rm.Number, "042138"), http.StatusForbidden, "wrong_password")
	expectStatus(t, guest.do(http.MethodPost, "/api/v1/rooms/"+rm.Number+"/join", `{"password":"42137"}`),
		http.StatusBadRequest, "invalid_argument")
	expectStatus(t, guest.do(http.MethodGet, "/api/v1/rooms/"+rm.Number, nil), http.StatusNotFound, "not_found")
	joined := guest.mustJoin(rm.Number, "042137")
	if joined.seatOf(guest.user.ID) != 1 {
		t.Fatalf("guest seat: %+v", joined.Seats)
	}
	again := guest.mustJoin(rm.Number, "") // members re-join without the password, nothing changes
	if again.seatOf(guest.user.ID) != 1 || len(again.Seats) != 3 {
		t.Fatalf("idempotent join changed the room: %+v", again.Seats)
	}
	if r := guest.do(http.MethodGet, "/api/v1/rooms/"+rm.Number, nil); bytes.Contains(r.body, []byte("042137")) {
		t.Fatal("room view leaks the password")
	}
}

// TestNonMemberSeesNothing: every room-scoped route answers a non-member exactly as a missing room (404, same
// body), and malformed room numbers are 404 too: a room number is never an existence oracle.
func TestNonMemberSeesNothing(t *testing.T) {
	owner := loginClean(t, "nmown")
	stranger := loginClean(t, "nmstr")
	rm := owner.createRoom(map[string]any{"max_players": 3})
	owner.addBot(rm.Number)

	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/rooms/%s", ""},
		{http.MethodPost, "/api/v1/rooms/%s/leave", ""},
		{http.MethodPost, "/api/v1/rooms/%s/bots", ""},
		{http.MethodDelete, "/api/v1/rooms/%s/seats/1", ""},
		{http.MethodPost, "/api/v1/rooms/%s/start", ""},
		{http.MethodGet, "/api/v1/rooms/%s/game", ""},
		{http.MethodPost, "/api/v1/rooms/%s/game/actions", `{"expected_version":0,"action":{"type":"roll"}}`},
		{http.MethodPost, "/api/v1/rooms/%s/game/actions", `{"seat":1,"junk":true}`}, // 404 before 400
	}
	for _, rt := range routes {
		var body any
		if rt.body != "" {
			body = rt.body
		}
		member := stranger.do(rt.method, fmt.Sprintf(rt.path, rm.Number), body)
		absent := stranger.do(rt.method, fmt.Sprintf(rt.path, missingRoom), body)
		expectStatus(t, member, http.StatusNotFound, "not_found")
		expectStatus(t, absent, http.StatusNotFound, "not_found")
		if !bytes.Equal(member.body, absent.body) {
			t.Errorf("%s %s: existing room answers %s, missing room %s", rt.method, rt.path, member.body, absent.body)
		}
	}
	for _, number := range []string{"abc", "012345", "12345", "1234567", "12345a", "%31%32%33%34%35%36x"} {
		for _, path := range []string{"/api/v1/rooms/" + number, "/api/v1/rooms/" + number + "/join"} {
			method := http.MethodGet
			if path != "/api/v1/rooms/"+number {
				method = http.MethodPost
			}
			if r := stranger.doRaw(method, path, `{}`); r.status != http.StatusNotFound || r.errCode() != "not_found" {
				t.Errorf("%s %s: %d %s", method, path, r.status, truncate(r.body))
			}
		}
	}
	if r := owner.room(rm.Number); len(r.Seats) != 3 || r.Seats[1].Kind != "bot" || r.Status != "open" {
		t.Fatalf("stranger requests changed the room: %+v", r)
	}
}

// missingRoom is a valid room number that is almost surely not active. Even if it were, the stranger is not a
// member of it, so the comparison below stays sound.
const missingRoom = "999999"

// TestLobbySeatsAndBots: owner-only bot management, lowest-empty-seat filling, full rooms, the one-active-room
// invariant, and room.state pushes for every change.
func TestLobbySeatsAndBots(t *testing.T) {
	owner := loginClean(t, "lbown")
	guest := loginClean(t, "lbgst")
	late := loginClean(t, "lblate")
	rm := owner.createRoom(map[string]any{"max_players": 3})
	path := "/api/v1/rooms/" + rm.Number
	owner.addBot(rm.Number)
	full := owner.addBot(rm.Number)
	if full.Seats[1].Kind != "bot" || full.Seats[2].Kind != "bot" {
		t.Fatalf("bots not in seats 1-2: %+v", full.Seats)
	}
	expectStatus(t, owner.do(http.MethodPost, path+"/bots", nil), http.StatusConflict, "room_full")
	expectStatus(t, guest.join(rm.Number, ""), http.StatusConflict, "room_full")

	freed := owner.do(http.MethodDelete, path+"/seats/1", nil)
	expectStatus(t, freed, http.StatusOK, "")
	var afterRemove room
	freed.decode(t, &afterRemove)
	if afterRemove.Seats[1].Kind != "empty" {
		t.Fatalf("seat 1 after removing its bot: %+v", afterRemove.Seats)
	}
	ow := owner.connectWS()
	ow.must(0, wsTimeout, "room.state on connect", isType("room.state"))
	if got := guest.mustJoin(rm.Number, ""); got.seatOf(guest.user.ID) != 1 {
		t.Fatalf("guest not in the lowest empty seat: %+v", got.Seats)
	}
	ow.must(0, wsTimeout, "room.state with the guest", func(m wsMsg) bool {
		return m.Type == "room.state" && roomOf(t, m).seatOf(guest.user.ID) == 1
	})

	// Owner-only routes: a member who is not the owner gets 403, not 404.
	expectStatus(t, guest.do(http.MethodPost, path+"/bots", nil), http.StatusForbidden, "forbidden")
	expectStatus(t, guest.do(http.MethodDelete, path+"/seats/2", nil), http.StatusForbidden, "forbidden")
	expectStatus(t, guest.do(http.MethodPost, path+"/start", nil), http.StatusForbidden, "forbidden")
	// Only bot seats can be removed: a human seat or an empty seat is not found.
	expectStatus(t, owner.do(http.MethodDelete, path+"/seats/1", nil), http.StatusNotFound, "not_found")
	expectStatus(t, owner.do(http.MethodDelete, path+"/seats/3", nil), http.StatusNotFound, "not_found")

	// One active room per user.
	expectStatus(t, guest.do(http.MethodPost, "/api/v1/rooms", map[string]any{}), http.StatusConflict,
		"already_in_room")
	other := late.createRoom(map[string]any{"max_players": 3})
	expectStatus(t, guest.join(other.Number, ""), http.StatusConflict, "already_in_room")
	if cur := guest.do(http.MethodGet, "/api/v1/rooms/current", nil); cur.status != http.StatusOK {
		t.Fatalf("guest current: %d", cur.status)
	}

	// A guest leaving an open room frees the seat and the guest.
	guest.leave(rm.Number)
	expectStatus(t, guest.do(http.MethodGet, "/api/v1/rooms/current", nil), http.StatusNotFound, "not_found")
	expectStatus(t, guest.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
	ow.must(0, wsTimeout, "room.state without the guest", func(m wsMsg) bool {
		return m.Type == "room.state" && roomOf(t, m).Seats[1].Kind == "empty"
	})

	// The owner leaving an open room closes it for every member.
	gw := guest.mustJoin(rm.Number, "")
	if gw.seatOf(guest.user.ID) != 1 {
		t.Fatalf("rejoin: %+v", gw.Seats)
	}
	gws := guest.connectWS()
	gws.must(0, wsTimeout, "room.state", isType("room.state"))
	owner.leave(rm.Number)
	_, m := gws.must(0, wsTimeout, "room.closed", isType("room.closed"))
	if c := closedOf(t, m); c.Number != rm.Number || c.Reason != "owner_left" || c.Result != nil {
		t.Fatalf("room.closed = %+v", c)
	}
	for _, c := range []*client{owner, guest} {
		expectStatus(t, c.do(http.MethodGet, "/api/v1/rooms/current", nil), http.StatusNotFound, "not_found")
	}
	expectStatus(t, late.join(rm.Number, ""), http.StatusNotFound, "not_found")
}

// TestStartSemantics: start is owner-only (403 for members, 404 for strangers), fills every empty seat with a bot
// (so one human can start a practice game: there is no "not enough players" error), and a started room is no
// longer open for joins, bots or a second start (409 room_not_open).
func TestStartSemantics(t *testing.T) {
	owner := loginClean(t, "stown")
	guest := loginClean(t, "stgst")
	late := loginClean(t, "stlate")
	rm := owner.createRoom(map[string]any{"max_players": 4, "max_rounds": 20})
	path := "/api/v1/rooms/" + rm.Number
	guest.mustJoin(rm.Number, "")
	expectStatus(t, late.do(http.MethodPost, path+"/start", nil), http.StatusNotFound, "not_found")
	expectStatus(t, guest.do(http.MethodPost, path+"/start", nil), http.StatusForbidden, "forbidden")
	expectStatus(t, owner.do(http.MethodGet, path+"/game", nil), http.StatusNotFound, "not_found")

	started := owner.start(rm.Number)
	bots := 0
	for _, s := range started.Seats {
		if s.Kind == "bot" {
			bots++
		}
	}
	if started.Status != "playing" || len(started.Seats) != 4 || bots != 2 {
		t.Fatalf("started room: %+v", started)
	}
	expectStatus(t, owner.do(http.MethodPost, path+"/start", nil), http.StatusConflict, "room_not_open")
	expectStatus(t, owner.do(http.MethodPost, path+"/bots", nil), http.StatusConflict, "room_not_open")
	expectStatus(t, owner.do(http.MethodDelete, path+"/seats/2", nil), http.StatusConflict, "room_not_open")
	expectStatus(t, late.join(rm.Number, ""), http.StatusConflict, "room_not_open")
	gs := guest.game(rm.Number)
	if len(gs.View.Players) != 4 || gs.View.Round != 0 || gs.View.MaxRounds != 20 ||
		(gs.View.Phase != "setup_settlement" && gs.View.Phase != "setup_road") {
		t.Fatalf("fresh game: phase %s round %d players %d", gs.View.Phase, gs.View.Round, len(gs.View.Players))
	}

	// One human alone: start fills both empty seats with bots.
	solo := late.createRoom(map[string]any{"max_players": 3})
	if s := late.start(solo.Number); s.Status != "playing" || s.Seats[1].Kind != "bot" || s.Seats[2].Kind != "bot" {
		t.Fatalf("solo start: %+v", s)
	}
}

// TestLeaveRunningGame covers contract 1.0.1: a leaver's seat becomes a bot for good, the leaver is free at once
// (regression: they can create a room immediately), the owner role passes to the remaining human seated earliest
// (pushed as room.state), the new owner answers lobby routes with 409 room_not_open, and when the last human
// leaves the game is abandoned without records.
func TestLeaveRunningGame(t *testing.T) {
	owner := loginClean(t, "lvown")
	second := loginClean(t, "lvsec")
	third := loginClean(t, "lvthd")
	rm := owner.createRoom(map[string]any{"max_players": 4, "max_rounds": 100})
	second.mustJoin(rm.Number, "")
	third.mustJoin(rm.Number, "")
	rm = owner.start(rm.Number)
	before := map[string]stats{}
	for _, c := range []*client{owner, second, third} {
		before[c.name] = c.me().Stats
	}
	sw := second.connectWS()
	sw.must(0, wsTimeout, "game.state", isType("game.state"))
	ownerSeat := rm.seatOf(owner.user.ID)

	owner.leave(rm.Number)
	_, m := sw.must(0, wsTimeout, "room.state with the new owner", func(m wsMsg) bool {
		return m.Type == "room.state" && roomOf(t, m).OwnerID != owner.user.ID
	})
	if got := roomOf(t, m); got.OwnerID != second.user.ID || got.Status != "playing" {
		t.Fatalf("after the owner left: owner %d (second is %d), status %s", got.OwnerID, second.user.ID, got.Status)
	}
	sw.must(0, wsTimeout, "the leaver's seat played by a bot", func(m wsMsg) bool {
		return m.Type == "game.state" && stateOf(t, m).View.Players[ownerSeat].Kind == "bot"
	})
	path := "/api/v1/rooms/" + rm.Number
	for _, p := range []string{"/api/v1/rooms/current", path, path + "/game"} {
		expectStatus(t, owner.do(http.MethodGet, p, nil), http.StatusNotFound, "not_found")
	}
	fresh := owner.createRoom(map[string]any{"max_players": 3}) // regression: no 409 already_in_room
	owner.leave(fresh.Number)
	expectStatus(t, owner.join(rm.Number, ""), http.StatusConflict, "room_not_open") // the seat stays a bot

	// The new owner holds the role but lobby routes are closed while playing; others still get 403.
	expectStatus(t, second.do(http.MethodPost, path+"/bots", nil), http.StatusConflict, "room_not_open")
	expectStatus(t, third.do(http.MethodPost, path+"/bots", nil), http.StatusForbidden, "forbidden")

	second.leave(rm.Number)
	if got := third.room(rm.Number); got.OwnerID != third.user.ID {
		t.Fatalf("owner after second left: %d, want %d", got.OwnerID, third.user.ID)
	}
	tw := third.connectWS()
	tw.must(0, wsTimeout, "game.state", isType("game.state"))
	third.leave(rm.Number)
	expectStatus(t, third.do(http.MethodGet, "/api/v1/rooms/current", nil), http.StatusNotFound, "not_found")
	for _, c := range []*client{owner, second, third} {
		if got := c.me().Stats; got != before[c.name] {
			t.Errorf("%s: abandoned game wrote records: %+v -> %+v", c.name, before[c.name], got)
		}
	}
}
