package e2e

// Admin rooms & games: docs/ADMIN-DESIGN.md §12.5 cases E-16, E-17, E-20 (semantics of §7.2, §7.4).
// Test name ↔ matrix id:
//
//	TestAdminCaseE16LiveRoomsAndQuarantine     E-16
//	TestAdminCaseE17DiceFromARealGame          E-17 (+ exact cross-report aggregation of one known game, see notes)
//	TestAdminCaseE20AbandonedGameDetail        E-20

import (
	"bytes"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func adminLive(t *testing.T) adminLiveRooms {
	t.Helper()
	var l adminLiveRooms
	r := adminGet(t, "/rooms/live", &l)
	for _, key := range []string{`"resources"`, `"dev_cards"`, `"hand"`, `"dev_deck"`, `"password"`,
		`"password_hash"`, `"init_json"`, `"state_json"`} {
		if bytes.Contains(r.body, []byte(key)) {
			t.Fatalf("/rooms/live exposes %s", key)
		}
	}
	return l
}

func adminGame(t *testing.T, id int64) (adminGameDetail, resp) {
	t.Helper()
	var d adminGameDetail
	r := adminGet(t, "/games/"+itoa(id), &d)
	return d, r
}

// startSolo creates a room for one human with bots in every other seat and starts it.
func startSolo(t *testing.T, c *client, players int) room {
	t.Helper()
	rm := c.createRoom(map[string]any{"max_players": players, "max_rounds": 20})
	return c.start(rm.Number)
}

// TestAdminCaseE16LiveRoomsAndQuarantine — E-16: /rooms/live lists a passworded lobby with has_password true and
// never the password; quarantine closes it for its members (room.closed quarantined), it leaves /rooms/live, and
// a second quarantine is 404. Invalid reasons are 400 and leave the room alive.
func TestAdminCaseE16LiveRoomsAndQuarantine(t *testing.T) {
	adminToken(t)
	owner := loginClean(t, "admqown")
	guest := loginClean(t, "admqgst")
	const pw = "042137"
	rm := owner.createRoom(map[string]any{"password": pw, "max_players": 3})
	guest.mustJoin(rm.Number, pw)
	gw := guest.connectWS()
	gw.must(0, wsTimeout, "room.state", isType("room.state"))

	live := adminLive(t)
	raw := adminCall(t, http.MethodGet, "/rooms/live", nil, true)
	if bytes.Contains(raw.body, []byte(pw)) {
		t.Fatal("/rooms/live contains the room password")
	}
	lr := live.find(rm.Number)
	// Only occupied seats are listed (contract AdminLiveRoom.seats: kind human|bot), so two of the three.
	if lr == nil || !lr.HasPassword || lr.Status != "open" || lr.Game != nil || lr.MaxPlayers != 3 ||
		len(lr.Seats) != 2 {
		t.Fatalf("live room %s: %+v", rm.Number, lr)
	}
	if s := lr.Seats[0]; s.Kind != "human" || s.UserID == nil || *s.UserID != owner.user.ID {
		t.Fatalf("seat 0: %+v", s)
	}
	if s := lr.Seats[1]; s.UserID == nil || *s.UserID != guest.user.ID || s.Online == nil || !*s.Online {
		t.Fatalf("seat 1 (guest with an open socket): %+v", s)
	}

	for name, body := range map[string]any{"empty": map[string]string{"reason": ""}, "missing": `{}`,
		"201 runes": map[string]string{"reason": string(bytes.Repeat([]byte("r"), 201))}} {
		r := adminPost(t, "/rooms/"+rm.Number+"/quarantine", body)
		if r.status != http.StatusBadRequest {
			t.Errorf("quarantine with %s reason: %d %s", name, r.status, truncate(r.body))
		}
	}
	if adminLive(t).find(rm.Number) == nil {
		t.Fatal("a rejected quarantine closed the room")
	}

	res := quarantine(t, rm.Number, "e2e quarantine "+runID)
	if res.GameID != nil {
		t.Fatalf("quarantine of an open room reports game %d", *res.GameID)
	}
	_, m := gw.must(0, wsTimeout, "room.closed", isType("room.closed"))
	if c := closedOf(t, m); c.Number != rm.Number || c.Reason != "quarantined" || c.Result != nil {
		t.Fatalf("room.closed = %+v", c)
	}
	if adminLive(t).find(rm.Number) != nil {
		t.Fatal("quarantined room still live")
	}
	for _, c := range []*client{owner, guest} {
		expectStatus(t, c.do(http.MethodGet, "/api/v1/rooms/current", nil), http.StatusNotFound, "not_found")
	}
	r := adminPost(t, "/rooms/"+rm.Number+"/quarantine", map[string]string{"reason": "again"})
	expectStatus(t, r, http.StatusNotFound, "not_found")
	e := auditFor(t, "room", rm.Number, "quarantine_room")
	if len(e) != 1 || e[0].Outcome != "ok" {
		t.Fatalf("quarantine audit: %+v", e)
	}
}

// TestAdminCaseE17DiceFromARealGame — E-17: one human + 3 bots play until the human's socket has seen >= 3
// dice_rolled events, then the table is quarantined. The dice report's rolls grow by at least the observed rolls,
// sums and faces add up (11 sums, 6 faces, Σsums = rolls, Σfaces = 2 × rolls).
//
// Beyond the matrix (derived expectations, docs/ADMIN-NOTES-TRACK-C.md): once quarantined the game is frozen, so
// on the bootstrapped server every report's delta equals exactly what this one game did, as reported by
// /games/{id}: dice rolls, setup placements, builds, robber moves, actions per actor, seats and outcomes.
func TestAdminCaseE17DiceFromARealGame(t *testing.T) {
	adminToken(t)
	before := takeReports(t)
	c := loginClean(t, "admdice")
	ws := c.connectWS()
	ws.must(0, wsTimeout, "hello", isType("hello"))
	rm := startSolo(t, c, 4)
	rolled := func() int {
		n := 0
		for _, m := range ws.snapshot() {
			if m.Type == "game.state" {
				n += countEvents(stateOf(t, m), "dice_rolled")
			}
		}
		return n
	}
	driveUntil(t, rm.Number, []*client{c}, 30*time.Second, func([]gameState) bool { return rolled() >= 3 })
	observed := rolled()
	res := quarantine(t, rm.Number, "dice sample "+runID)
	if res.GameID == nil {
		t.Fatal("quarantine of a playing room reports no game id")
	}
	ws.must(0, wsTimeout, "room.closed quarantined", func(m wsMsg) bool {
		return m.Type == "room.closed" && closedOf(t, m).Reason == "quarantined"
	})
	after := takeReports(t)

	dice := after.dice
	if len(dice.Sums) != 11 || len(dice.Faces) != 6 {
		t.Fatalf("dice report: %d sums, %d faces", len(dice.Sums), len(dice.Faces))
	}
	sumObs, faceObs := 0, 0
	for i, s := range dice.Sums {
		if s.Sum != i+2 {
			t.Fatalf("sums[%d].sum = %d", i, s.Sum)
		}
		sumObs += s.Observed
	}
	for i, f := range dice.Faces {
		if f.Face != i+1 {
			t.Fatalf("faces[%d].face = %d", i, f.Face)
		}
		faceObs += f.Observed
	}
	if sumObs != dice.Rolls || faceObs != 2*dice.Rolls {
		t.Fatalf("dice: Σsums %d, Σfaces %d for %d rolls", sumObs, faceObs, dice.Rolls)
	}
	if got := dice.Rolls - before.dice.Rolls; got < observed {
		t.Fatalf("rolls delta %d < %d rolls seen on the socket", got, observed)
	}

	g, _ := adminGame(t, *res.GameID)
	if g.Status != "abandoned" || g.Players != 4 || g.Humans != 1 || g.Bots != 3 || len(g.Dice.Sums) != 11 {
		t.Fatalf("game detail: %+v", g.adminGameSummary)
	}
	gameSums := 0
	for _, n := range g.Dice.Sums {
		gameSums += n
	}
	if g.Dice.Rolls < observed || gameSums != g.Dice.Rolls || g.ActionTypes["roll"] != g.Dice.Rolls {
		t.Fatalf("game dice: rolls %d, Σsums %d, roll actions %d, observed %d", g.Dice.Rolls, gameSums,
			g.ActionTypes["roll"], observed)
	}
	seatActions := 0
	for _, s := range g.Seats {
		for _, n := range s.Actions {
			seatActions += n
		}
	}
	typed := 0
	for _, n := range g.ActionTypes {
		typed += n
	}
	if seatActions != typed {
		t.Fatalf("per-seat actions %d != Σaction_types %d", seatActions, typed)
	}

	// Exact cross-checks: everything the reports gained is this game.
	expectDelta(t, "dice rolls", dice.Rolls-before.dice.Rolls, g.Dice.Rolls)
	expectDelta(t, "economy setup settlements", after.economy.Setup.Settlements-before.economy.Setup.Settlements,
		g.ActionTypes["place_settlement"])
	expectDelta(t, "economy setup roads", after.economy.Setup.Roads-before.economy.Setup.Roads,
		g.ActionTypes["place_road"])
	expectDelta(t, "economy roads", after.economy.Builds.Roads-before.economy.Builds.Roads,
		g.ActionTypes["build_road"])
	expectDelta(t, "economy settlements", after.economy.Builds.Settlements-before.economy.Builds.Settlements,
		g.ActionTypes["build_settlement"])
	expectDelta(t, "economy cities", after.economy.Builds.Cities-before.economy.Builds.Cities,
		g.ActionTypes["build_city"])
	expectDelta(t, "economy dev cards", after.economy.Builds.DevCardsBought-before.economy.Builds.DevCardsBought,
		g.ActionTypes["buy_dev_card"])
	expectDelta(t, "economy robber moves", after.economy.RobberMoves-before.economy.RobberMoves,
		g.ActionTypes["move_robber"])
	expectDelta(t, "actors total", after.actors.total()-before.actors.total(), typed)
	expectDelta(t, "actors games", after.actors.Games-before.actors.Games, 1)
	expectDelta(t, "actors human seats", after.actors.Seats.Human-before.actors.Seats.Human, 1)
	expectDelta(t, "actors bot seats", after.actors.Seats.Bot-before.actors.Seats.Bot, 3)
	expectDelta(t, "games abandoned", after.games.Outcomes.Abandoned-before.games.Outcomes.Abandoned, 1)
	expectDelta(t, "games finished", after.games.Outcomes.Finished-before.games.Outcomes.Finished, 0)
	expectDelta(t, "games playing", after.games.Outcomes.Playing-before.games.Outcomes.Playing, 0)
	expectDelta(t, "games table size 4", after.games.tableSize(4)-before.games.tableSize(4), 1)
	expectDelta(t, "games with 1 human", after.games.humans(1)-before.games.humans(1), 1)
	activityOne := map[string]func(activityDay) int{
		"new users":       func(d activityDay) int { return d.NewUsers },
		"players seated":  func(d activityDay) int { return d.PlayersSeated },
		"rooms created":   func(d activityDay) int { return d.RoomsCreated },
		"games started":   func(d activityDay) int { return d.GamesStarted },
		"games abandoned": func(d activityDay) int { return d.GamesAbandoned },
	}
	for name, f := range activityOne {
		expectDelta(t, "activity "+name, after.activity.sum(f)-before.activity.sum(f), 1)
	}
	finished := func(d activityDay) int { return d.GamesFinished }
	expectDelta(t, "activity games finished", after.activity.sum(finished)-before.activity.sum(finished), 0)
	expectDelta(t, "activity total new users", after.activity.Totals.NewUsers-before.activity.Totals.NewUsers, 1)

	d := adminUser(t, c.user.ID)
	if len(d.RecentGames) != 1 || d.RecentGames[0].GameID != *res.GameID || d.RecentGames[0].Outcome != "abandoned" ||
		d.RecentGames[0].RoomNumber != rm.Number {
		t.Fatalf("user recent games: %+v", d.RecentGames)
	}
	if d.ActionMix["human"]+d.ActionMix["timeout"]+d.ActionMix["bot"]+d.ActionMix["fallback"] < 1 {
		t.Fatalf("user action mix: %v", d.ActionMix)
	}
}

// TestAdminCaseE20AbandonedGameDetail — E-20: a quarantined game is listed under status=abandoned; its detail
// has seat kinds, no VP (not finished), and the raw body carries no hidden or internal data.
func TestAdminCaseE20AbandonedGameDetail(t *testing.T) {
	adminToken(t)
	c := loginClean(t, "admgame")
	rm := startSolo(t, c, 3)
	res := quarantine(t, rm.Number, "history sample "+runID)
	if res.GameID == nil {
		t.Fatal("no game id")
	}
	v := url.Values{"status": {"abandoned"}, "sort": {"started_at"}, "order": {"desc"}, "limit": {"100"}}
	var l adminGameList
	adminGet(t, "/games?"+v.Encode(), &l)
	var found *adminGameSummary
	for i := range l.Games {
		if l.Games[i].Status != "abandoned" {
			t.Fatalf("status=abandoned lists a %s game", l.Games[i].Status)
		}
		if l.Games[i].ID == *res.GameID {
			found = &l.Games[i]
		}
	}
	if found == nil || found.RoomNumber != rm.Number || found.Players != 3 || found.Humans != 1 || found.Bots != 2 {
		t.Fatalf("game %d in the abandoned list: %+v (total %d)", *res.GameID, found, l.Total)
	}
	for _, sort := range []string{"started_at", "duration", "actions"} {
		for _, order := range []string{"asc", "desc"} {
			adminGet(t, "/games?status=all&sort="+sort+"&order="+order+"&limit=5", nil)
		}
	}

	g, r := adminGame(t, *res.GameID)
	for _, key := range []string{`"hand"`, `"dev_deck"`, `"resources"`, `"init_json"`, `"state_json"`,
		`"dev_cards"`, `"google_sub"`} {
		if bytes.Contains(r.body, []byte(key)) {
			t.Fatalf("game detail exposes %s", key)
		}
	}
	if g.ID != *res.GameID || g.Status != "abandoned" || len(g.Seats) != 3 {
		t.Fatalf("game detail: %+v", g.adminGameSummary)
	}
	humans := 0
	for i, s := range g.Seats {
		if s.Seat != i || (s.Kind != "human" && s.Kind != "bot") {
			t.Fatalf("seat %d: %+v", i, s)
		}
		if s.Kind == "human" {
			humans++
			if s.UserID == nil || *s.UserID != c.user.ID {
				t.Fatalf("human seat user: %+v", s)
			}
		}
		if s.VP != nil {
			t.Fatalf("seat %d of an unfinished game shows vp %d", i, *s.VP)
		}
		if s.Outcome != "abandoned" {
			t.Fatalf("seat %d outcome %q", i, s.Outcome)
		}
	}
	if humans != 1 {
		t.Fatalf("%d human seats", humans)
	}
	for _, p := range []string{"/games/999999999999999", "/games/0", "/games/abc"} {
		expectStatus(t, adminCall(t, http.MethodGet, p, nil, true), http.StatusNotFound, "not_found")
	}
}
