package e2e

import (
	"fmt"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

const fullGameTimeout = 4 * time.Minute

// tradePlan is what the responding human answers to the proposer's offers, in order: one reject, one counter that
// the proposer then confirms, one accept that the proposer confirms.
var tradePlan = []string{"reject", "counter", "accept"}

// fullGameGoals must all be reached by the humans' own actions for the game to count as exercised.
var fullGameGoals = []string{
	"setup", "roll", "end_turn", "build", "propose", "reject", "counter", "confirm_counter", "confirm_accept",
	"discard", "robber", "steal", "dev_buy", "dev_play", "dev_limit",
}

// fullGame drives two human seats over REST from one goroutine (so their trade protocol can be scripted) while
// the server plays two bots and runs every clock.
type fullGame struct {
	t      *testing.T
	number string
	humans []*client
	seats  []int

	covered   map[string]int
	stage     int            // index into tradePlan of the step being played
	answered  bool           // the responder answered the open offer
	offers    map[string]int // offers per turn, kept under the 5-per-turn limit
	devTurn   []string       // per human: the turn ("round/seat") in which it played a development card
	vertexHex [][]int        // island.json: the hexes around each vertex
	probed    bool
	moveCount int
}

// TestFullGameHumansAndBots plays two dev-login humans and two bots from room creation to game_over with
// max_rounds 20, scripting the humans through setup, rolling, building, development cards (including the one
// play per turn limit), sevens (discard, robber, steal) and the whole player-trade protocol between the two
// humans: offer, reject, counter + confirm, accept + confirm. It then checks the ending: the final game.state
// reveals every hand, room.closed{finished} carries the result, and the records of both humans.
func TestFullGameHumansAndBots(t *testing.T) {
	if os.Getenv("CATAN_E2E_FULL") != "1" {
		t.Skip("full game runs with CATAN_E2E_FULL=1 (make -C e2e run-full)")
	}
	began := time.Now()
	a := loginClean(t, "fulla")
	b := loginClean(t, "fullb")
	before := []stats{a.me().Stats, b.me().Stats}
	rm := a.createRoom(map[string]any{"max_players": 4, "max_rounds": 20})
	b.mustJoin(rm.Number, "")
	a.addBot(rm.Number)
	rm = a.addBot(rm.Number)
	wa, wb := a.connectWS(), b.connectWS()
	rm = a.start(rm.Number)

	g := &fullGame{t: t, number: rm.Number, humans: []*client{a, b},
		seats: []int{rm.seatOf(a.user.ID), rm.seatOf(b.user.ID)}, covered: map[string]int{}, offers: map[string]int{},
		devTurn: []string{"", ""}, vertexHex: vertexHexes(t)}
	g.play(time.Now().Add(fullGameTimeout))

	var final gameView
	for _, w := range []*wsConn{wa, wb} {
		_, m := w.must(0, wsTimeout, "game_over state", func(m wsMsg) bool {
			return m.Type == "game.state" && stateOf(t, m).View.Phase == "game_over"
		})
		final = stateOf(t, m).View
		_, m = w.must(0, wsTimeout, "room.closed", isType("room.closed"))
		closed := closedOf(t, m)
		if closed.Reason != "finished" || closed.Result == nil || final.WinnerSeat == nil ||
			closed.Result.WinnerSeat != *final.WinnerSeat {
			t.Fatalf("room.closed = %+v, final winner %v", closed, final.WinnerSeat)
		}
		if closed.Result.Reason != "victory" && closed.Result.Reason != "round_limit" {
			t.Fatalf("result reason %q", closed.Result.Reason)
		}
	}
	for _, p := range final.Players { // the final view reveals everything (GAME-RULES §11)
		if p.Resources == nil || p.VP == nil || *p.VP < p.PublicVP {
			t.Errorf("game_over view does not reveal seat %d: %+v", p.Seat, p)
		}
	}
	if final.Round > final.MaxRounds {
		t.Errorf("round %d beyond max_rounds %d", final.Round, final.MaxRounds)
	}
	for i, c := range g.humans {
		expectStatus(t, c.do(http.MethodGet, "/api/v1/rooms/current", nil), http.StatusNotFound, "not_found")
		won := *final.WinnerSeat == g.seats[i]
		want := stats{GamesPlayed: before[i].GamesPlayed + 1, Wins: before[i].Wins, Losses: before[i].Losses + 1}
		if won {
			want.Wins, want.Losses = before[i].Wins+1, before[i].Losses
		}
		if got := c.me().Stats; got != want {
			t.Errorf("%s (seat %d, won=%v): stats %+v, want %+v", c.name, g.seats[i], won, got, want)
		}
	}
	t.Logf("game %s: v%d, round %d, winner seat %d; humans at seats %v made %d moves in %s; coverage %v",
		rm.Number, final.Version, final.Round, *final.WinnerSeat, g.seats, g.moveCount,
		time.Since(began).Round(time.Millisecond), g.coverage())
	var missing []string
	for _, goal := range fullGameGoals {
		if g.covered[goal] == 0 {
			missing = append(missing, goal)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("the humans never exercised %v", missing)
	}
	// Both humans are free again.
	a.createRoom(nil)
}

func (g *fullGame) coverage() string {
	keys := make([]string, 0, len(g.covered))
	for k := range g.covered {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%d", k, g.covered[k])
	}
	return strings.Join(parts, " ")
}

// play loops until the room is gone for both humans (game over, room finished) or the deadline passes.
func (g *fullGame) play(deadline time.Time) {
	t := g.t
	for time.Now().Before(deadline) {
		states, alive := g.fetch()
		if !alive {
			return
		}
		acted := false
		for i := range g.humans {
			if states[i] == nil || states[i].View.Phase == "game_over" {
				continue
			}
			move := g.decide(i, states)
			if move == nil {
				continue
			}
			if g.submit(i, *states[i], move) {
				acted = true
				break // every view is stale now
			}
		}
		if !acted {
			time.Sleep(15 * time.Millisecond)
		}
	}
	t.Fatalf("game %s did not finish within %s (coverage %s)", g.number, fullGameTimeout, g.coverage())
}

// fetch returns each human's view; nil once the room is gone for that human. alive is false when it is gone for
// both.
func (g *fullGame) fetch() ([]*gameState, bool) {
	states := make([]*gameState, len(g.humans))
	alive := false
	for i, c := range g.humans {
		r := c.do(http.MethodGet, "/api/v1/rooms/"+g.number+"/game", nil)
		if r.status == http.StatusNotFound {
			continue
		}
		expectStatus(g.t, r, http.StatusOK, "")
		var gs gameState
		r.decode(g.t, &gs)
		c.checkView(gs)
		states[i], alive = &gs, true
	}
	return states, alive
}

// submit sends one move and books its effects; false when it lost a race with the server (stale view).
func (g *fullGame) submit(i int, gs gameState, move map[string]any) bool {
	t, c := g.t, g.humans[i]
	typ := move["type"].(string)
	probe := typ == "play_knight" && g.devTurn[i] == turnKey(gs.View) // the second play of this turn
	r := c.act(g.number, gs.Version, move)
	switch {
	case probe:
		expectStatus(t, r, http.StatusUnprocessableEntity, "dev_limit")
		g.probed = true
		g.covered["dev_limit"]++
		return false
	case r.status == http.StatusConflict || r.status == http.StatusForbidden:
		return false
	case r.status != http.StatusOK:
		t.Fatalf("%s: %v at v%d: %d %s", c.name, move, gs.Version, r.status, truncate(r.body))
	}
	var next gameState
	r.decode(t, &next)
	if next.Version != gs.Version+1 {
		t.Fatalf("%s: %s at v%d returned v%d", c.name, typ, gs.Version, next.Version)
	}
	c.checkView(next)
	g.moveCount++
	g.book(i, gs.View, move, next)
	return true
}

// book records which goals an applied move reached.
func (g *fullGame) book(i int, v gameView, move map[string]any, next gameState) {
	typ := move["type"].(string)
	switch typ {
	case "place_settlement", "place_road":
		g.covered["setup"]++
	case "build_road", "build_settlement", "build_city":
		g.covered["build"]++
	case "buy_dev_card":
		g.covered["dev_buy"]++
	case "play_knight", "play_monopoly", "play_road_building", "play_invention":
		g.covered["dev_play"]++
		g.devTurn[i] = turnKey(v)
	case "move_robber":
		g.covered["robber"]++
		if next.hasEvent("stolen") {
			g.covered["steal"]++
		}
	case "propose_trade":
		g.covered["propose"]++
		g.offers[turnKey(v)]++
		g.answered = false
	case "respond_trade":
		g.covered[move["response"].(string)]++
		g.answered = true
		if move["response"] == "reject" && tradePlan[g.stage] == "reject" {
			g.stage++
		}
	case "confirm_trade":
		if n := countEvents(next, "trade_confirmed"); n != 2 {
			g.t.Fatalf("confirm_trade emitted %d trade_confirmed events, want 2", n)
		}
		g.covered["confirm_"+tradePlan[g.stage]]++
		g.stage++
	default:
		g.covered[typ]++
	}
}

func countEvents(gs gameState, typ string) int {
	n := 0
	for _, e := range gs.Events {
		if e.typ() == typ {
			n++
		}
	}
	return n
}

func turnKey(v gameView) string { return fmt.Sprintf("%d/%d", v.Round, v.CurrentSeat) }

// decide is human i's next move, or nil to wait.
func (g *fullGame) decide(i int, states []*gameState) map[string]any {
	v := states[i].View
	other := states[1-i]
	switch {
	case v.legal("discard") != nil:
		return map[string]any{"type": "discard", "cards": discardCards(v.me().Resources, v.legal("discard").DiscardCount)}
	case v.legal("respond_trade") != nil:
		return g.respond(v)
	case v.legal("cancel_trade") != nil:
		return g.closeOffer(v)
	case v.legal("move_robber") != nil:
		return robberMove(v, true)
	case v.legal("place_settlement") != nil:
		return map[string]any{"type": "place_settlement", "vertex": g.bestVertex(v)}
	case v.legal("place_road") != nil, v.Phase == "road_building" && v.legal("build_road") != nil:
		return basicMove(v)
	case v.CurrentSeat != v.You || len(v.LegalActions) == 0:
		return nil
	}
	if g.devTurn[i] == turnKey(v) && !g.probed {
		return map[string]any{"type": "play_knight"} // expect 422 dev_limit
	}
	if g.devTurn[i] != turnKey(v) {
		if m := playDev(v); m != nil {
			return m
		}
	}
	if v.Phase == "pre_roll" {
		return map[string]any{"type": "roll"}
	}
	if other != nil && g.stage < len(tradePlan) && g.offers[turnKey(v)] < 4 {
		if m := g.offer(v, other.View); m != nil {
			return m
		}
	}
	if m := g.buildOrBuy(v); m != nil {
		return m
	}
	return map[string]any{"type": "end_turn"}
}

// respond answers the other human's open offer per tradePlan, once per offer.
func (g *fullGame) respond(v gameView) map[string]any {
	if g.answered || g.stage >= len(tradePlan) || v.PendingTrade.responseOf(v.You) != "pending" {
		return nil
	}
	switch plan := tradePlan[g.stage]; plan {
	case "counter":
		pt := v.PendingTrade
		for _, r := range resourceOrder {
			if v.me().Resources[r] > 0 && pt.Give[r] == 0 {
				return map[string]any{"type": "respond_trade", "response": "counter", "give": pt.Give,
					"get": resources{r: 1}}
			}
		}
		return map[string]any{"type": "respond_trade", "response": "reject"}
	default:
		return map[string]any{"type": "respond_trade", "response": plan}
	}
}

// closeOffer confirms the other human's accept or counter once nobody is pending, and cancels otherwise.
func (g *fullGame) closeOffer(v gameView) map[string]any {
	pt := v.PendingTrade
	for _, r := range pt.Responses {
		if r.Response == "pending" {
			return nil // answers (bots after the bot delay, the human from this loop) are on their way
		}
	}
	for _, r := range pt.Responses {
		human := slices.Contains(g.seats, r.Seat)
		confirm := v.legal("confirm_trade")
		if human && g.stage < len(tradePlan) && r.Response == tradePlan[g.stage] && confirm != nil &&
			slices.Contains(confirm.Seats, r.Seat) {
			return map[string]any{"type": "confirm_trade", "seat": r.Seat}
		}
	}
	return map[string]any{"type": "cancel_trade"}
}

// offer proposes one card the proposer holds for one card the other human holds (the test sees both hands).
func (g *fullGame) offer(v, other gameView) map[string]any {
	mine, theirs := v.me().Resources, other.me().Resources
	for _, give := range resourceOrder {
		for _, get := range resourceOrder {
			if give != get && mine[give] > 0 && theirs[get] > 0 {
				return map[string]any{"type": "propose_trade", "give": resources{give: 1}, "get": resources{get: 1}}
			}
		}
	}
	return nil
}

// playDev plays a held development card that may be played now.
func playDev(v gameView) map[string]any {
	switch {
	case v.legal("play_knight") != nil:
		return map[string]any{"type": "play_knight"}
	case v.legal("play_road_building") != nil:
		return map[string]any{"type": "play_road_building"}
	case v.legal("play_monopoly") != nil:
		return map[string]any{"type": "play_monopoly", "resource": "ore"}
	case v.legal("play_invention") != nil:
		return map[string]any{"type": "play_invention", "a": "ore", "b": "grain"}
	}
	return nil
}

// buildOrBuy spends in main, in phases so every goal gets its chance before a bot ends the game: first a
// development card is bought (bank-trading toward its cost) until one has been played; then the humans hoard
// until a seven makes one of them discard (a road is fine while 8+ cards remain); then they build, bank-trading
// toward a road when nothing is affordable.
func (g *fullGame) buildOrBuy(v gameView) map[string]any {
	switch {
	case g.covered["dev_play"] == 0 || !g.probed:
		if v.legal("buy_dev_card") != nil && len(v.me().DevCards) < 2 {
			return map[string]any{"type": "buy_dev_card"}
		}
		return bankToward(v, "ore", "wool", "grain")
	case g.covered["discard"] == 0:
		if l := v.legal("build_road"); l != nil && v.me().ResourceCount >= 10 {
			return map[string]any{"type": "build_road", "edge": l.Edges[0]}
		}
		return nil
	}
	for _, typ := range []string{"build_city", "build_settlement"} {
		if l := v.legal(typ); l != nil {
			return map[string]any{"type": typ, "vertex": l.Vertices[0]}
		}
	}
	if l := v.legal("build_road"); l != nil {
		return map[string]any{"type": "build_road", "edge": l.Edges[0]}
	}
	return bankToward(v, "brick", "lumber")
}

// bestVertex is the legal setup vertex with the most production: the summed dice ways of its hexes' tokens.
func (g *fullGame) bestVertex(v gameView) int {
	best, bestScore := -1, -1
	for _, vx := range v.legal("place_settlement").Vertices {
		score := 0
		for _, h := range g.vertexHex[vx] {
			if tok := v.Board.Tokens[h]; tok > 0 {
				score += 6 - abs(7-tok)
			}
		}
		if score > bestScore {
			best, bestScore = vx, score
		}
	}
	return best
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// vertexHexes reads the static island (GET /api/v1/island) as a client does.
func vertexHexes(t *testing.T) [][]int {
	t.Helper()
	r := do(t, http.MethodGet, "/api/v1/island", nil, reqOpts{})
	expectStatus(t, r, http.StatusOK, "")
	var island struct {
		Vertices []struct {
			Hexes []int `json:"hexes"`
		} `json:"vertices"`
	}
	r.decode(t, &island)
	out := make([][]int, len(island.Vertices))
	for i, vx := range island.Vertices {
		out[i] = vx.Hexes
	}
	return out
}

// bankToward trades a surplus resource for a missing piece of a cost (one card of each listed resource), never
// giving what the cost itself needs.
func bankToward(v gameView, need ...string) map[string]any {
	bank := v.legal("bank_trade")
	if bank == nil {
		return nil
	}
	hand := v.me().Resources
	cost := map[string]bool{}
	for _, r := range need {
		cost[r] = true
	}
	for _, want := range need {
		if hand[want] > 0 {
			continue
		}
		for _, give := range resourceOrder {
			spare := hand[give]
			if cost[give] {
				spare--
			}
			if give != want && spare >= bank.TradeRates[give] {
				return map[string]any{"type": "bank_trade", "give": give, "get": want}
			}
		}
	}
	return nil
}
