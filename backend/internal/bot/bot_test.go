package bot

import (
	"reflect"
	"slices"
	"testing"

	"github.com/superfive666/catan-island/backend/internal/game"
)

// me is the seat every hand-made view is seen from.
const me = 0

// blankView is a 4-seat view from seat me in phase: an all-desert island (no production anywhere), no ports, the
// robber on hex 18, full pieces, a full supply and deck, turn order 0..3. Tests add only what a rule looks at.
func blankView(phase game.Phase) game.View {
	v := game.View{You: me, Phase: phase, CurrentSeat: me, TurnOrder: []int{0, 1, 2, 3}, DevDeckSize: 25,
		Supply: game.Hand{19, 19, 19, 19, 19}}
	for h := range game.NumHexes {
		v.Board.Terrain[h] = game.Desert
	}
	v.Board.RobberHex = 18
	for s := range 4 {
		v.Players = append(v.Players, game.PlayerView{Seat: s,
			PiecesLeft: game.PiecesLeft{Roads: 15, Settlements: 5, Cities: 4}})
	}
	v.Players[me].Resources = &game.Hand{}
	return v
}

func setHex(v *game.View, hex int, tr game.Terrain, token int) {
	v.Board.Terrain[hex], v.Board.Tokens[hex] = tr, token
}

func setHand(v *game.View, seat int, h game.Hand) {
	v.Players[seat].ResourceCount = h.Total()
	if seat == me {
		v.Players[me].Resources = &h
	}
}

func build(v *game.View, seat, vertex int, kind game.BuildingKind) {
	v.Board.Buildings = append(v.Board.Buildings, game.PlacedBuilding{Vertex: vertex, Seat: seat, Kind: kind})
}

func road(v *game.View, seat int, edges ...int) {
	for _, e := range edges {
		v.Board.Roads = append(v.Board.Roads, game.PlacedRoad{Edge: e, Seat: seat})
	}
}

func legal(v *game.View, las ...game.LegalAction) {
	v.LegalActions = las
}

// soloVertex is a corner of hex that touches no other land hex, so its production is that hex's alone.
func soloVertex(t *testing.T, hex int) int {
	t.Helper()
	for _, v := range isle.Hexes[hex].Vertices {
		if len(isle.Vertices[v].Hexes) == 1 {
			return v
		}
	}
	t.Fatalf("hex %d has no single-hex corner", hex)
	return -1
}

// inlandVertex is a vertex touching three land hexes.
func inlandVertex(t *testing.T) int {
	t.Helper()
	for v := range game.NumVertices {
		if len(isle.Vertices[v].Hexes) == 3 {
			return v
		}
	}
	t.Fatal("no inland vertex")
	return -1
}

func assertAction(t *testing.T, got, want game.Action) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// TestSetupSettlement: the bot takes the best production, and its second settlement prefers resources it does not
// produce yet over the same production of one it has. GAME-RULES §1; ARCHITECTURE §9 (setup).
func TestSetupSettlement(t *testing.T) {
	rich := inlandVertex(t)
	poor := soloVertex(t, 0)
	grainSpot, brickSpot, owned := soloVertex(t, 2), soloVertex(t, 16), soloVertex(t, 11)
	cases := []struct {
		name  string
		setup func(v *game.View)
		cands []int
		want  int
	}{
		{"higher production wins", func(v *game.View) {
			for i, h := range isle.Vertices[rich].Hexes {
				setHex(v, h, game.Fields, []int{5, 6, 9}[i])
			}
			setHex(v, 0, game.Mountains, 2)
		}, []int{poor, rich}, rich},
		{"a new resource beats more of an owned one", func(v *game.View) {
			setHex(v, 11, game.Fields, 6) // the first settlement already earns grain
			build(v, me, owned, game.Settlement)
			setHex(v, 2, game.Fields, 8)
			setHex(v, 16, game.Hills, 8)
		}, []int{grainSpot, brickSpot}, brickSpot},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := blankView(game.PhaseSetupSettlement)
			c.setup(&v)
			legal(&v, game.LegalAction{Type: game.ActPlaceSettlement, Vertices: c.cands})
			assertAction(t, Decide(v, me), game.Action{Type: game.ActPlaceSettlement, Seat: me, Vertex: c.want})
		})
	}
}

// TestSetupRoad: the setup road points towards the best settlement site it opens. GAME-RULES §1; ARCHITECTURE §9.
func TestSetupRoad(t *testing.T) {
	for _, target := range []int{0, 9, 17} {
		v := blankView(game.PhaseSetupRoad)
		s, want := roadFixture(t, target)
		build(&v, me, s, game.Settlement)
		setHex(&v, target, game.Forest, 6)
		legal(&v, game.LegalAction{Type: game.ActPlaceRoad, Edges: isle.Vertices[s].Edges})
		assertAction(t, Decide(v, me), game.Action{Type: game.ActPlaceRoad, Seat: me, Edge: want})
	}
}

// roadFixture finds a settlement vertex s away from hex, exactly one of whose edges leads to a vertex next to a
// corner of hex; that edge is the one to build.
func roadFixture(t *testing.T, hex int) (int, int) {
	t.Helper()
	corner := func(v int) bool { return slices.Contains(isle.Vertices[v].Hexes, hex) }
	near := func(v int) bool { return corner(v) || slices.ContainsFunc(isle.Vertices[v].Vertices, corner) }
	for s := range game.NumVertices {
		if near(s) {
			continue
		}
		var leads []int
		for _, e := range isle.Vertices[s].Edges {
			w := isle.Edges[e].Vertices[0]
			if w == s {
				w = isle.Edges[e].Vertices[1]
			}
			if near(w) {
				leads = append(leads, e)
			}
		}
		if len(leads) == 1 {
			return s, leads[0]
		}
	}
	t.Fatalf("no fixture for hex %d", hex)
	return -1, -1
}

// TestDiscard: the bot discards exactly the required count, keeps the costliest build its hand covers that still
// fits, and otherwise drops its most plentiful resource first. GAME-RULES §5; ARCHITECTURE §9 (discard).
func TestDiscard(t *testing.T) {
	cases := []struct {
		name string
		hand game.Hand
		n    int
		want game.Counts
	}{
		{"keeps a city", game.Hand{1, 1, 1, 3, 4}, 5,
			game.Counts{game.Brick: 1, game.Lumber: 1, game.Wool: 1, game.Grain: 1, game.Ore: 1}},
		{"keeps a settlement", game.Hand{2, 2, 2, 2, 0}, 4,
			game.Counts{game.Brick: 1, game.Lumber: 1, game.Wool: 1, game.Grain: 1}},
		{"keeps a road, drops evenly", game.Hand{4, 4, 0, 0, 0}, 4, game.Counts{game.Brick: 2, game.Lumber: 2}},
		{"nothing to keep: most plentiful first", game.Hand{0, 1, 6, 0, 2}, 4, game.Counts{game.Wool: 4}},
		{"a city exactly fills what is left", game.Hand{0, 0, 1, 4, 5}, 5,
			game.Counts{game.Wool: 1, game.Grain: 2, game.Ore: 2}},
		{"a city does not fit in what is left", game.Hand{0, 0, 0, 3, 5}, 4,
			game.Counts{game.Grain: 1, game.Ore: 3}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := blankView(game.PhaseDiscard)
			setHand(&v, me, c.hand)
			legal(&v, game.LegalAction{Type: game.ActDiscard, Discard: c.n})
			assertAction(t, Decide(v, me), game.Action{Type: game.ActDiscard, Seat: me, Cards: c.want})
		})
	}
}

// TestMoveRobber: the robber goes on the leader's (highest public VP, earliest in turn order on ties) best hex that
// the bot earns nothing from, and the bot steals from the leader; with no victim it names -1. Only listed targets
// are used. GAME-RULES §5; ARCHITECTURE §9 (robber).
func TestMoveRobber(t *testing.T) {
	a, b, c, mine := soloVertex(t, 0), soloVertex(t, 2), soloVertex(t, 16), soloVertex(t, 11)
	base := func() game.View {
		v := blankView(game.PhaseMoveRobber)
		setHex(&v, 0, game.Fields, 8)
		setHex(&v, 2, game.Hills, 6)
		setHex(&v, 16, game.Forest, 3)
		setHex(&v, 11, game.Pasture, 5)
		v.Players[1].PublicVP, v.Players[2].PublicVP, v.Players[3].PublicVP = 3, 5, 5
		build(&v, 2, a, game.City)       // leader (seat 2, ties with 3 but earlier) earns 10 here
		build(&v, 3, b, game.Settlement) // seat 3 earns 5 here
		build(&v, 2, c, game.Settlement) // leader earns 2 here
		return v
	}
	cases := []struct {
		name    string
		setup   func(v *game.View)
		targets []game.RobberTarget
		hex     int
		victim  int
	}{
		{"leader's best hex", func(*game.View) {},
			[]game.RobberTarget{{Hex: 2, Victims: []int{3}}, {Hex: 16, Victims: []int{2}}, {Hex: 0, Victims: []int{2}}},
			0, 2},
		{"skip a hex the bot earns from", func(v *game.View) { build(v, me, mine, game.Settlement) },
			[]game.RobberTarget{{Hex: 11, Victims: []int{2}}, {Hex: 16, Victims: []int{2}}}, 16, 2},
		{"leader out of reach: hit the biggest earner", func(*game.View) {},
			[]game.RobberTarget{{Hex: 5, Victims: []int{}}, {Hex: 2, Victims: []int{3}}}, 2, 3},
		{"no victim names -1", func(*game.View) {},
			[]game.RobberTarget{{Hex: 5, Victims: []int{}}, {Hex: 7, Victims: []int{}}}, 5, -1},
		{"victim: the leader among several", func(v *game.View) { build(v, 1, isle.Hexes[0].Vertices[3], game.City) },
			[]game.RobberTarget{{Hex: 0, Victims: []int{1, 2}}}, 0, 2},
		{"victim: the most cards when the leader is absent", func(v *game.View) {
			setHand(v, 1, game.Hand{1, 0, 0, 0, 0})
			setHand(v, 3, game.Hand{2, 2, 0, 0, 0})
		}, []game.RobberTarget{{Hex: 2, Victims: []int{1, 3}}}, 2, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := base()
			tc.setup(&v)
			legal(&v, game.LegalAction{Type: game.ActMoveRobber, RobberTargets: tc.targets})
			assertAction(t, Decide(v, me),
				game.Action{Type: game.ActMoveRobber, Seat: me, Hex: tc.hex, Victim: tc.victim})
		})
	}
}

// TestPreRoll: a knight is played before rolling when the robber blocks one of the bot's producing hexes or when it
// takes largest army; otherwise the bot rolls, leaving the dice to the server. GAME-RULES §3, §8, §9.
func TestPreRoll(t *testing.T) {
	v0 := soloVertex(t, 18)
	cases := []struct {
		name   string
		setup  func(v *game.View)
		knight bool
		want   game.ActionType
	}{
		{"robber on own hex", func(v *game.View) { build(v, me, v0, game.Settlement) }, true, game.ActPlayKnight},
		{"robber elsewhere", func(*game.View) {}, true, game.ActRoll},
		{"robber on own desert corner", func(v *game.View) {
			setHex(v, 18, game.Desert, 0)
			build(v, me, v0, game.Settlement)
		}, true, game.ActRoll},
		{"third knight takes the army", func(v *game.View) { v.Players[me].KnightsPlayed = 2 }, true,
			game.ActPlayKnight},
		{"third knight only ties the holder", func(v *game.View) {
			v.Players[me].KnightsPlayed, v.Players[1].KnightsPlayed = 2, 3
			holder := 1
			v.LargestArmySeat = &holder
		}, true, game.ActRoll},
		{"no playable knight", func(v *game.View) { build(v, me, v0, game.Settlement) }, false, game.ActRoll},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := blankView(game.PhasePreRoll)
			setHex(&v, 18, game.Mountains, 9)
			c.setup(&v)
			las := []game.LegalAction{{Type: game.ActRoll}}
			if c.knight {
				las = append(las, game.LegalAction{Type: game.ActPlayKnight})
			}
			legal(&v, las...)
			assertAction(t, Decide(v, me), game.Action{Type: c.want, Seat: me})
		})
	}
}

// mainView is a main-phase view where the bot owns a settlement on an inland vertex with a road out of it, and
// the board produces everything, so goals exist.
func mainView(t *testing.T) (game.View, int) {
	t.Helper()
	v := blankView(game.PhaseMain)
	for h := range 18 {
		setHex(&v, h, []game.Terrain{game.Hills, game.Forest, game.Pasture, game.Fields, game.Mountains}[h%5],
			[]int{5, 6, 8, 9, 10, 4}[h%6])
	}
	home := inlandVertex(t)
	build(&v, me, home, game.Settlement)
	v.Players[me].PiecesLeft.Settlements = 4
	return v, home
}

// TestMainBuildPriority: in main the bot builds settlement > city > road > development card when each is listed,
// a road only to reach a new site, a card only if it does not set back the settlement or city, and otherwise ends
// the turn. Bots never propose. GAME-RULES §7, §8; ARCHITECTURE §9.
func TestMainBuildPriority(t *testing.T) {
	end := game.LegalAction{Type: game.ActEndTurn}
	propose := game.LegalAction{Type: game.ActProposeTrade}
	cases := []struct {
		name  string
		hand  game.Hand
		spot  bool // the bot has a road to a free settlement site
		legal func(home int) []game.LegalAction
		want  func(home int) game.Action
	}{
		{"settlement before city", game.Hand{1, 1, 1, 3, 3}, true, func(home int) []game.LegalAction {
			return []game.LegalAction{{Type: game.ActBuildCity, Vertices: []int{home}},
				{Type: game.ActBuildSettlement, Vertices: []int{spotOf(home)}}, propose, end}
		}, func(home int) game.Action {
			return game.Action{Type: game.ActBuildSettlement, Seat: me, Vertex: spotOf(home)}
		}},
		{"city when no settlement is listed", game.Hand{0, 0, 0, 2, 3}, true, func(home int) []game.LegalAction {
			return []game.LegalAction{{Type: game.ActBuildCity, Vertices: []int{home}}, propose, end}
		}, func(home int) game.Action { return game.Action{Type: game.ActBuildCity, Seat: me, Vertex: home} }},
		{"no road while a site is reachable", game.Hand{1, 1, 0, 0, 0}, true, func(home int) []game.LegalAction {
			return []game.LegalAction{{Type: game.ActBuildRoad, Edges: isle.Vertices[home].Edges}, propose, end}
		}, func(int) game.Action { return game.Action{Type: game.ActEndTurn, Seat: me} }},
		{"development card while the city is far", game.Hand{0, 0, 1, 1, 1}, false, func(int) []game.LegalAction {
			return []game.LegalAction{{Type: game.ActBuyDevCard}, propose, end}
		}, func(int) game.Action { return game.Action{Type: game.ActBuyDevCard, Seat: me} }},
		{"no card that sets back a close settlement", game.Hand{1, 1, 1, 1, 1}, true, func(int) []game.LegalAction {
			return []game.LegalAction{{Type: game.ActBuyDevCard}, propose, end}
		}, func(int) game.Action { return game.Action{Type: game.ActEndTurn, Seat: me} }},
		{"nothing to do: end the turn, never propose", game.Hand{1, 0, 0, 0, 0}, true,
			func(int) []game.LegalAction { return []game.LegalAction{propose, end} },
			func(int) game.Action { return game.Action{Type: game.ActEndTurn, Seat: me} }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, home := mainView(t)
			if c.spot {
				road(&v, me, edgeTo(home, spotOf(home))...)
			}
			setHand(&v, me, c.hand)
			legal(&v, c.legal(home)...)
			assertAction(t, Decide(v, me), c.want(home))
		})
	}
}

// TestMainRoad: with no settlement site reachable, the bot builds the road that leads towards one; with no site
// anywhere it saves its cards. GAME-RULES §7; ARCHITECTURE §9.
func TestMainRoad(t *testing.T) {
	for _, target := range []int{0, 9, 17} {
		v := blankView(game.PhaseMain)
		s, want := roadFixture(t, target)
		build(&v, me, s, game.Settlement)
		setHex(&v, target, game.Forest, 6)
		setHand(&v, me, game.Hand{1, 1, 0, 0, 0})
		v.DevDeckSize = 0
		legal(&v, game.LegalAction{Type: game.ActBuildRoad, Edges: isle.Vertices[s].Edges},
			game.LegalAction{Type: game.ActEndTurn})
		assertAction(t, Decide(v, me), game.Action{Type: game.ActBuildRoad, Seat: me, Edge: want})
	}
	v := blankView(game.PhaseMain)
	home := inlandVertex(t)
	build(&v, me, home, game.Settlement)
	for _, u := range isle.Vertices[home].Vertices { // every site within reach is taken by the distance rule
		for _, w := range isle.Vertices[u].Vertices {
			if w != home && !slices.Contains(isle.Vertices[home].Vertices, w) {
				build(&v, 1, w, game.Settlement)
			}
		}
	}
	setHand(&v, me, game.Hand{1, 1, 0, 0, 0})
	v.DevDeckSize = 0
	legal(&v, game.LegalAction{Type: game.ActBuildRoad, Edges: isle.Vertices[home].Edges},
		game.LegalAction{Type: game.ActEndTurn})
	assertAction(t, Decide(v, me), game.Action{Type: game.ActEndTurn, Seat: me})
}

// spotOf is a vertex two edges from home: far enough for the distance rule.
func spotOf(home int) int {
	for _, w := range isle.Vertices[home].Vertices {
		for _, u := range isle.Vertices[w].Vertices {
			if u != home && !slices.Contains(isle.Vertices[home].Vertices, u) {
				return u
			}
		}
	}
	return -1
}

// edgeTo is the two-edge path from home to spot.
func edgeTo(home, spot int) []int {
	for _, e1 := range isle.Vertices[home].Edges {
		w := isle.Edges[e1].Vertices[0] + isle.Edges[e1].Vertices[1] - home
		for _, e2 := range isle.Vertices[w].Edges {
			if slices.Contains(isle.Edges[e2].Vertices[:], spot) {
				return []int{e1, e2}
			}
		}
	}
	return nil
}

// TestBankTrade: the bot trades at its best rate only when bank trades alone complete a goal this turn, giving what
// it has most to spare; with more than 7 cards and nothing to complete, it trades down. GAME-RULES §6.1;
// ARCHITECTURE §9 (hand size).
func TestBankTrade(t *testing.T) {
	cases := []struct {
		name  string
		hand  game.Hand
		rates game.Hand
		want  game.Action
	}{
		{"4:1 completes the city", game.Hand{0, 0, 4, 2, 2}, game.Hand{4, 4, 4, 4, 4},
			game.Action{Type: game.ActBankTrade, Seat: me, GiveOne: game.Wool, GetOne: game.Ore}},
		{"2:1 port completes the city", game.Hand{4, 0, 0, 2, 1}, game.Hand{2, 4, 4, 4, 4},
			game.Action{Type: game.ActBankTrade, Seat: me, GiveOne: game.Brick, GetOne: game.Ore}},
		{"4:1 cannot complete it: no trade", game.Hand{4, 0, 0, 2, 1}, game.Hand{4, 4, 4, 4, 4},
			game.Action{Type: game.ActEndTurn, Seat: me}},
		{"too far to complete: no trade", game.Hand{0, 0, 4, 0, 0}, game.Hand{4, 4, 4, 4, 4},
			game.Action{Type: game.ActEndTurn, Seat: me}},
		{"over 7 cards: trade down", game.Hand{0, 0, 8, 0, 0}, game.Hand{4, 4, 4, 4, 4},
			game.Action{Type: game.ActBankTrade, Seat: me, GiveOne: game.Wool, GetOne: game.Brick}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, _ := mainView(t)
			v.Players[me].PiecesLeft.Settlements = 0 // no settlement goal: the city goal leads
			v.DevDeckSize = 0
			setHand(&v, me, c.hand)
			legal(&v, game.LegalAction{Type: game.ActBankTrade, TradeRates: &c.rates},
				game.LegalAction{Type: game.ActEndTurn})
			assertAction(t, Decide(v, me), c.want)
		})
	}
}

// TestDevPlays: in main the bot plays a monopoly on the resource opponents hold most of (counted from the public
// supply), an invention for the cards its goals lack, and road building when it has roads. GAME-RULES §8.
func TestDevPlays(t *testing.T) {
	v, _ := mainView(t)
	v.Supply = game.Hand{19, 19, 12, 19, 19} // opponents hold 7 wool
	setHand(&v, me, game.Hand{0, 0, 0, 0, 0})
	legal(&v, game.LegalAction{Type: game.ActPlayMonopoly}, game.LegalAction{Type: game.ActEndTurn})
	assertAction(t, Decide(v, me), game.Action{Type: game.ActPlayMonopoly, Seat: me, Resource: game.Wool})

	v.Supply = game.Hand{19, 19, 18, 19, 19} // only 1 wool out: not worth a monopoly
	assertAction(t, Decide(v, me), game.Action{Type: game.ActEndTurn, Seat: me})

	v.Players[me].PiecesLeft.Settlements = 0 // city goal first: needs 2 grain, 3 ore
	setHand(&v, me, game.Hand{0, 0, 0, 2, 1})
	legal(&v, game.LegalAction{Type: game.ActPlayInvention}, game.LegalAction{Type: game.ActEndTurn})
	assertAction(t, Decide(v, me), game.Action{Type: game.ActPlayInvention, Seat: me, A: game.Ore, B: game.Ore})

	legal(&v, game.LegalAction{Type: game.ActPlayRoadBuilding}, game.LegalAction{Type: game.ActEndTurn})
	assertAction(t, Decide(v, me), game.Action{Type: game.ActPlayRoadBuilding, Seat: me})
}

// TestRespondTrade: an addressed bot accepts only if it holds what is asked, the proposer is not within 2 VP of
// winning, and the trade brings a goal closer; it never counters, and an inherited own offer is cancelled.
// GAME-RULES §6.2; ARCHITECTURE §9 (trades).
func TestRespondTrade(t *testing.T) {
	cases := []struct {
		name       string
		hand       game.Hand
		give, get  game.Counts // the proposer's side
		proposerVP int
		want       string
	}{
		{"completes a settlement", game.Hand{0, 1, 1, 1, 2}, game.Counts{game.Brick: 1}, game.Counts{game.Ore: 1}, 4,
			game.RespAccept},
		{"does not hold the ask", game.Hand{0, 1, 1, 1, 0}, game.Counts{game.Brick: 1}, game.Counts{game.Ore: 1}, 4,
			game.RespReject},
		{"proposer near winning", game.Hand{0, 1, 1, 1, 2}, game.Counts{game.Brick: 1}, game.Counts{game.Ore: 1}, 8,
			game.RespReject},
		{"gives away what it needs", game.Hand{1, 1, 1, 1, 0}, game.Counts{game.Ore: 1}, game.Counts{game.Brick: 1}, 4,
			game.RespReject},
		{"two for one that brings nothing closer", game.Hand{0, 1, 1, 1, 0}, game.Counts{game.Ore: 1},
			game.Counts{game.Lumber: 1, game.Wool: 1}, 4, game.RespReject},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, _ := mainView(t)
			road(&v, me, edgeTo(inlandVertex(t), spotOf(inlandVertex(t)))...)
			v.CurrentSeat = 1
			v.Players[1].PublicVP = c.proposerVP
			setHand(&v, me, c.hand)
			v.PendingTrade = &game.TradeView{FromSeat: 1, Give: c.give, Get: c.get}
			legal(&v, game.LegalAction{Type: game.ActRespondTrade})
			assertAction(t, Decide(v, me), game.Action{Type: game.ActRespondTrade, Seat: me, Response: c.want})
		})
	}
	t.Run("own inherited offer is cancelled", func(t *testing.T) {
		v, _ := mainView(t)
		v.PendingTrade = &game.TradeView{FromSeat: me, Give: game.Counts{game.Ore: 1}, Get: game.Counts{game.Wool: 1}}
		legal(&v, game.LegalAction{Type: game.ActConfirmTrade, Seats: []int{2}},
			game.LegalAction{Type: game.ActCancelTrade})
		assertAction(t, Decide(v, me), game.Action{Type: game.ActCancelTrade, Seat: me})
	})
}

// TestDecideIdle: a seat with nothing to do gets an empty action, the same as Fallback's.
func TestDecideIdle(t *testing.T) {
	v := blankView(game.PhaseMain)
	v.CurrentSeat = 2
	legal(&v)
	assertAction(t, Decide(v, me), game.Action{Seat: me})
}

// TestFallback: every phase has a deterministic move drawn from the listed targets (ARCHITECTURE §6.1 table).
func TestFallback(t *testing.T) {
	cases := []struct {
		name  string
		phase game.Phase
		hand  game.Hand
		legal []game.LegalAction
		want  game.Action
	}{
		{"nothing to do", game.PhaseMain, game.Hand{}, nil, game.Action{Seat: 1}},
		{"main ends the turn", game.PhaseMain, game.Hand{},
			[]game.LegalAction{{Type: game.ActBuildRoad, Edges: []int{4}}, {Type: game.ActEndTurn}},
			game.Action{Type: game.ActEndTurn, Seat: 1}},
		{"road building takes the lowest edge", game.PhaseRoadBuilding, game.Hand{},
			[]game.LegalAction{{Type: game.ActBuildRoad, Edges: []int{4, 7}}},
			game.Action{Type: game.ActBuildRoad, Seat: 1, Edge: 4}},
		{"pre_roll rolls", game.PhasePreRoll, game.Hand{},
			[]game.LegalAction{{Type: game.ActPlayKnight}, {Type: game.ActRoll}},
			game.Action{Type: game.ActRoll, Seat: 1}},
		{"setup takes the lowest vertex", game.PhaseSetupSettlement, game.Hand{},
			[]game.LegalAction{{Type: game.ActPlaceSettlement, Vertices: []int{3, 9}}},
			game.Action{Type: game.ActPlaceSettlement, Seat: 1, Vertex: 3}},
		{"setup road takes the lowest edge", game.PhaseSetupRoad, game.Hand{},
			[]game.LegalAction{{Type: game.ActPlaceRoad, Edges: []int{8, 12}}},
			game.Action{Type: game.ActPlaceRoad, Seat: 1, Edge: 8}},
		{"responder rejects", game.PhaseMain, game.Hand{}, []game.LegalAction{{Type: game.ActRespondTrade}},
			game.Action{Type: game.ActRespondTrade, Seat: 1, Response: game.RespReject}},
		{"proposer cancels", game.PhaseMain, game.Hand{},
			[]game.LegalAction{{Type: game.ActConfirmTrade, Seats: []int{2}}, {Type: game.ActCancelTrade}},
			game.Action{Type: game.ActCancelTrade, Seat: 1}},
		{"discard in canonical order", game.PhaseDiscard, game.Hand{1, 0, 3, 2, 3},
			[]game.LegalAction{{Type: game.ActDiscard, Discard: 4}},
			game.Action{Type: game.ActDiscard, Seat: 1, Cards: game.Counts{game.Brick: 1, game.Wool: 3}}},
		{"robber: first hex, first victim", game.PhaseMoveRobber, game.Hand{},
			[]game.LegalAction{{Type: game.ActMoveRobber, RobberTargets: []game.RobberTarget{
				{Hex: 3, Victims: []int{2, 0}}, {Hex: 4, Victims: []int{}}}}},
			game.Action{Type: game.ActMoveRobber, Seat: 1, Hex: 3, Victim: 2}},
		{"robber: no victim is -1", game.PhaseMoveRobber, game.Hand{},
			[]game.LegalAction{{Type: game.ActMoveRobber, RobberTargets: []game.RobberTarget{
				{Hex: 0, Victims: []int{}}, {Hex: 4, Victims: []int{2}}}}},
			game.Action{Type: game.ActMoveRobber, Seat: 1, Hex: 0, Victim: -1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := game.View{You: 1, Phase: c.phase, LegalActions: c.legal, Players: make([]game.PlayerView, 3)}
			v.Players[1].Resources = &c.hand
			assertAction(t, Fallback(v, 1), c.want)
		})
	}
}
