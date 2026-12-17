package e2e

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestActionErrorSemantics walks the action route's error table on a live game with two humans and two bots
// (contract submitAction, ARCHITECTURE §5): 404 for non-members, 400 invalid_argument for any body outside the
// closed ActionRequest (seat, dice, steal index, unknown type, extra fields), 409 version_conflict for a stale
// expected_version, 403 not_your_turn for the wrong seat, and a sample of the GAME-RULES §14 codes as 422. The
// checks also pin the order (404 before 400 before 409 before 403), and no rejection changes the game.
func TestActionErrorSemantics(t *testing.T) {
	a := loginClean(t, "acta")
	b := loginClean(t, "actb")
	stranger := loginClean(t, "actx")
	rm := a.createRoom(map[string]any{"max_players": 4, "max_rounds": 20})
	b.mustJoin(rm.Number, "")
	a.start(rm.Number)
	n := rm.Number
	path := "/api/v1/rooms/" + n + "/game/actions"

	// 404 before 400: a stranger learns nothing, whatever the body.
	expectStatus(t, stranger.do(http.MethodPost, path, `{"expected_version":0,"action":{"type":"roll"}}`),
		http.StatusNotFound, "not_found")
	expectStatus(t, stranger.do(http.MethodPost, path, `not json`), http.StatusNotFound, "not_found")

	// 400 before 409: bodies outside the closed ActionRequest, each with a stale version too. They do not depend
	// on the game's state, so they run first, split over both members to stay inside the per-user budget.
	bodies := invalidExamples(t, "ActionRequest")
	for name, body := range map[string]string{
		"seat field":          `{"expected_version":0,"action":{"type":"end_turn","seat":0}}`,
		"dice on roll":        `{"expected_version":0,"action":{"type":"roll","dice":[6,6]}}`,
		"d1 d2 on roll":       `{"expected_version":0,"action":{"type":"roll","d1":3,"d2":4}}`,
		"steal_index":         `{"expected_version":0,"action":{"type":"move_robber","hex":3,"victim":-1,"steal_index":0}}`,
		"unknown action type": `{"expected_version":0,"action":{"type":"teleport"}}`,
		"extra top-level":     `{"expected_version":0,"action":{"type":"roll"},"seat":1}`,
		"negative version":    `{"expected_version":-1,"action":{"type":"roll"}}`,
		"version as string":   `{"expected_version":"0","action":{"type":"roll"}}`,
		"action not object":   `{"expected_version":0,"action":"roll"}`,
		"empty body":          ``,
		"two values":          `{"expected_version":0,"action":{"type":"roll"}}{}`,
		"oversized":           `{"expected_version":0,"action":{"type":"roll"},"pad":"` + strings.Repeat("x", 1<<20) + `"}`,
	} {
		bodies[name] = body
	}
	i := 0
	for name, body := range bodies {
		c := []*client{a, b}[i%2]
		i++
		if r := c.do(http.MethodPost, path, body); r.status != http.StatusBadRequest || r.errCode() != "invalid_argument" {
			t.Errorf("%s: %d %s", name, r.status, truncate(r.body))
		}
	}

	// Wait for a human's setup settlement; that human is cur, the other must wait.
	var cur, other *client
	deadline := time.Now().Add(30 * time.Second)
	for cur == nil {
		for _, c := range []*client{a, b} {
			if gs := c.game(n); gs.View.legal("place_settlement") != nil {
				cur, other = c, map[*client]*client{a: b, b: a}[c]
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("no human setup placement within 30s")
		}
		time.Sleep(10 * time.Millisecond)
	}
	gs := cur.game(n)
	v := gs.Version
	settle := map[string]any{"type": "place_settlement", "vertex": gs.View.legal("place_settlement").Vertices[0]}
	expectStatus(t, other.act(n, v+7, settle), http.StatusConflict, "version_conflict") // 409 before 403
	expectStatus(t, other.act(n, v, settle), http.StatusForbidden, "not_your_turn")
	expectStatus(t, cur.act(n, v+1, settle), http.StatusConflict, "version_conflict")
	if v > 0 {
		expectStatus(t, cur.act(n, v-1, settle), http.StatusConflict, "version_conflict")
	}
	expectStatus(t, cur.act(n, v, map[string]any{"type": "roll"}), http.StatusUnprocessableEntity, "illegal_action")
	expectStatus(t, cur.act(n, v, map[string]any{"type": "place_road", "edge": 0}), http.StatusUnprocessableEntity,
		"illegal_action")
	if got := cur.game(n).Version; got != v {
		t.Fatalf("rejected actions changed the game: v%d -> v%d", v, got)
	}

	placed := cur.mustAct(n, v, settle)
	if !placed.hasEvent("settlement_placed") || placed.View.Phase != "setup_road" {
		t.Fatalf("place_settlement: phase %s events %v", placed.View.Phase, placed.Events)
	}
	expectStatus(t, cur.act(n, v, settle), http.StatusConflict, "version_conflict") // a replay is not re-applied
	roads := placed.View.legal("place_road").Edges
	bad := 0
	for slices.Contains(roads, bad) {
		bad++
	}
	expectStatus(t, cur.act(n, placed.Version, map[string]any{"type": "place_road", "edge": bad}),
		http.StatusUnprocessableEntity, "invalid_placement")
	cur.mustAct(n, placed.Version, map[string]any{"type": "place_road", "edge": roads[0]})

	// Play on to cur's own main phase, then sample the rule codes of building and trading.
	pair := []*client{cur, other}
	states := driveUntil(t, n, pair, 90*time.Second, func(s []gameState) bool {
		v := s[0].View
		return v.Phase == "main" && v.CurrentSeat == v.You && v.PendingTrade == nil
	})
	main := states[0]
	v = main.Version
	hand := main.View.me().Resources
	for _, tc := range []struct {
		name   string
		action map[string]any
		status int
		code   string
	}{
		{"offer more than held", map[string]any{"type": "propose_trade", "give": resources{"brick": 19},
			"get": resources{"ore": 1}}, 422, "insufficient_resources"},
		{"like-for-like offer", map[string]any{"type": "propose_trade", "give": resources{"wool": 1},
			"get": resources{"wool": 1}}, 422, "invalid_trade"},
		{"bank trade give = get", map[string]any{"type": "bank_trade", "give": "grain", "get": "grain"}, 422,
			"illegal_action"},
		{"knight not held", map[string]any{"type": "play_knight"}, 422, "illegal_action"},
		{"city on an empty vertex", map[string]any{"type": "build_city", "vertex": emptyVertex(main.View)}, 422,
			"invalid_placement"},
		{"setup action in main", map[string]any{"type": "place_settlement", "vertex": 0}, 422, "illegal_action"},
		{"other seat in main", map[string]any{"type": "end_turn"}, 403, "not_your_turn"},
	} {
		c := cur
		if tc.status == http.StatusForbidden {
			c = other
		}
		if r := c.act(n, v, tc.action); r.status != tc.status || r.errCode() != tc.code {
			t.Errorf("%s: %d %q, want %d %q", tc.name, r.status, r.errCode(), tc.status, tc.code)
		}
	}
	// A city costs 3 ore + 2 grain; right after setup no hand holds that, so the cost check fails after the
	// placement check passes on cur's own settlement.
	if hand["ore"] < 3 || hand["grain"] < 2 {
		expectStatus(t, cur.act(n, v, map[string]any{"type": "build_city", "vertex": main.View.ownBuilding("settlement")}),
			http.StatusUnprocessableEntity, "insufficient_resources")
	}
	if got := cur.game(n).Version; got != v {
		t.Fatalf("rejected actions changed the game: v%d -> v%d", v, got)
	}
	cur.mustAct(n, v, map[string]any{"type": "end_turn"})
}

// emptyVertex returns a vertex without any building.
func emptyVertex(v gameView) int {
	taken := map[int]bool{}
	for _, b := range v.Board.Buildings {
		taken[b.Vertex] = true
	}
	for i := range 54 {
		if !taken[i] {
			return i
		}
	}
	return 0
}
