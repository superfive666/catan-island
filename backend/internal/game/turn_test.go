package game

import (
	"slices"
	"testing"
)

// preRoll is mainState moved back to seat 0's pre_roll.
func preRoll(t *testing.T, n int) State {
	t.Helper()
	s := mainState(t, n)
	s.Phase = PhasePreRoll
	return s
}

// tokenHexes returns the hexes carrying token n.
func tokenHexes(s State, n int) []int {
	var out []int
	for h, tok := range s.Layout.Token {
		if tok == n {
			out = append(out, h)
		}
	}
	return out
}

// onlyOn returns a vertex of hex a that touches none of the hexes in others.
func onlyOn(a int, others ...int) []int {
	var out []int
	for _, v := range isle.Hexes[a].Vertices {
		ok := true
		for _, h := range isle.Vertices[v].Hexes {
			if h != a && slices.Contains(others, h) {
				ok = false
			}
		}
		if ok {
			out = append(out, v)
		}
	}
	return out
}

// TestRollDiceValidation: each die must be 1–6 (GAME-RULES §3); only in pre_roll.
func TestRollDiceValidation(t *testing.T) {
	s := preRoll(t, 3)
	runFails(t, []failCase{
		{"zero", s, rollAct(0, 0, 3), CodeInvalidDice},
		{"seven pips", s, rollAct(0, 7, 1), CodeInvalidDice},
		{"negative", s, rollAct(0, 2, -1), CodeInvalidDice},
		{"other seat", s, rollAct(1, 2, 3), CodeNotYourTurn},
		{"roll in main", mainState(t, 3), rollAct(0, 2, 3), CodeIllegalAction},
		{"end turn before rolling", s, act(0, ActEndTurn), CodeIllegalAction},
	})
	next, evs := mustApply(t, s, rollAct(0, 2, 3))
	assertPhase(t, next, PhaseMain)
	if ev := oneEvent(t, evs, EvDiceRolled); *ev.Dice != [2]int{2, 3} || *next.LastDice != [2]int{2, 3} {
		t.Fatalf("dice event %s", toJSON(t, ev))
	}
}

// TestProduction: settlements earn 1, cities 2, every player earns, the robber's hex produces nothing
// (GAME-RULES §4).
func TestProduction(t *testing.T) {
	s := preRoll(t, 3)
	h := tokenHexes(s, 2)[0]
	r := terrainResource[s.Layout.Terrain[h]]
	vs := isle.Hexes[h].Vertices
	settle(&s, 1, vs[0], Settlement)
	settle(&s, 2, vs[3], City)
	next, evs := mustApply(t, s, rollAct(0, 1, 1))
	assertHand(t, next, 1, one(r, 1))
	assertHand(t, next, 2, one(r, 2))
	assertHand(t, next, 0, Hand{})
	if len(findEvents(evs, EvProduced)) != 2 {
		t.Fatalf("events %s", toJSON(t, evs))
	}
	assertConserved(t, next)

	s.Robber = h
	next, _ = mustApply(t, s, rollAct(0, 1, 1))
	assertHand(t, next, 1, Hand{})
	assertHand(t, next, 2, Hand{})
}

// TestProductionShortage covers the per-resource shortage rule (GAME-RULES §4).
func TestProductionShortage(t *testing.T) {
	base := preRoll(t, 4)
	h := tokenHexes(base, 2)[0]
	r := terrainResource[base.Layout.Terrain[h]]
	vs := isle.Hexes[h].Vertices
	cases := []struct {
		name         string
		supply       int  // r left in the supply before the roll
		seat1        bool // seat 1 earns 1 from a settlement; seat 0 always earns 2 from a city
		want0, want1 int
	}{
		{"total fits exactly", 3, true, 2, 1},
		{"two earners, too few: nobody", 2, true, 0, 0},
		{"one earner, too few: takes what remains", 1, false, 1, 0},
		{"one earner, supply empty", 0, false, 0, 0},
		{"one earner, plenty", 5, false, 2, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := base
			s.Players = slices.Clone(base.Players)
			settle(&s, 0, vs[0], City)
			if c.seat1 {
				settle(&s, 1, vs[3], Settlement)
			}
			give(&s, 3, one(r, supplyEach-c.supply))
			next, _ := mustApply(t, s, rollAct(0, 1, 1))
			if got := next.Players[0].Hand.Of(r); got != c.want0 {
				t.Errorf("seat 0 got %d, want %d", got, c.want0)
			}
			if got := next.Players[1].Hand.Of(r); got != c.want1 {
				t.Errorf("seat 1 got %d, want %d", got, c.want1)
			}
			assertConserved(t, next)
		})
	}
}

// TestShortageLeavesOtherResources: a shortage of one resource does not stop another resource on the same roll
// (GAME-RULES §4).
func TestShortageLeavesOtherResources(t *testing.T) {
	s := preRoll(t, 3)
	var a, b int
	found := false
	for tok := 3; tok <= 11 && !found; tok++ {
		hs := tokenHexes(s, tok)
		if len(hs) == 2 && s.Layout.Terrain[hs[0]] != s.Layout.Terrain[hs[1]] {
			a, b, found = hs[0], hs[1], true
		}
	}
	if !found {
		t.Skip("layout has no token on two different terrains")
	}
	ra, rb := terrainResource[s.Layout.Terrain[a]], terrainResource[s.Layout.Terrain[b]]
	va, vb := onlyOn(a, b), onlyOn(b, a)
	settle(&s, 0, va[0], Settlement)
	settle(&s, 1, va[len(va)-1], Settlement)
	settle(&s, 0, vb[0], City)
	give(&s, 2, one(ra, supplyEach-1)) // 1 left, 2 earners → nobody
	n := s.Layout.Token[a]
	next, evs := mustApply(t, s, rollAct(0, n/2, n-n/2))
	if next.Players[0].Hand.Of(ra) != 0 || next.Players[1].Hand.Of(ra) != 0 {
		t.Fatalf("short resource was paid out")
	}
	if next.Players[0].Hand.Of(rb) != 2 {
		t.Fatalf("other resource withheld: %v", next.Players[0].Hand)
	}
	if ev := findEvents(evs, EvProduced); ev[0].Reason != ReasonShortage || ev[0].Resource != ra {
		t.Fatalf("no shortage event: %s", toJSON(t, evs))
	}
}

// TestSevenDiscard: on a 7 every seat holding >7 cards owes ⌊hand/2⌋, simultaneously; dev cards do not count; with
// nobody over 7 the discard phase is skipped (GAME-RULES §5).
func TestSevenDiscard(t *testing.T) {
	cases := []struct {
		name  string
		hands []Hand
		owed  []int
	}{
		{"nobody over 7", []Hand{hand(7, 0, 0, 0, 0), hand(0, 3, 0, 0, 0), {}}, []int{0, 0, 0}},
		{"8 owes 4, 9 owes 4", []Hand{hand(2, 2, 2, 2, 0), hand(0, 3, 3, 3, 0), {}}, []int{4, 4, 0}},
		{"15 owes 7, current player too", []Hand{hand(3, 3, 3, 3, 3), {}, hand(1, 1, 1, 1, 4)}, []int{7, 0, 4}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := preRoll(t, 3)
			for seat, h := range c.hands {
				give(&s, seat, h)
			}
			s.Players[1].DevCards = []HeldCard{{Card: Knight}, {Card: Knight}} // never counted
			next, _ := mustApply(t, s, rollAct(0, 3, 4))
			for seat, want := range c.owed {
				if got := next.Players[seat].MustDiscard; got != want {
					t.Errorf("seat %d owes %d, want %d", seat, got, want)
				}
			}
			want := PhaseDiscard
			if slices.Max(c.owed) == 0 {
				want = PhaseMoveRobber
			}
			assertPhase(t, next, want)
		})
	}
}

// TestDiscardRules covers discard validation and the simultaneous, order-independent discard (GAME-RULES §5).
func TestDiscardRules(t *testing.T) {
	s := preRoll(t, 3)
	give(&s, 1, hand(4, 4, 0, 0, 0))
	give(&s, 2, hand(0, 0, 5, 5, 0))
	s, _ = mustApply(t, s, rollAct(0, 6, 1))
	assertPhase(t, s, PhaseDiscard)
	if !slices.Equal(s.DiscardPending(), []int{1, 2}) {
		t.Fatalf("pending %v", s.DiscardPending())
	}
	d1 := Action{Type: ActDiscard, Seat: 1, Cards: Counts{Brick: 2, Lumber: 2}}
	d2 := Action{Type: ActDiscard, Seat: 2, Cards: Counts{Wool: 5}}
	runFails(t, []failCase{
		{"too few", s, Action{Type: ActDiscard, Seat: 1, Cards: Counts{Brick: 3}}, CodeInvalidDiscard},
		{"too many", s, Action{Type: ActDiscard, Seat: 1, Cards: Counts{Brick: 4, Lumber: 1}}, CodeInvalidDiscard},
		{"not held", s, Action{Type: ActDiscard, Seat: 1, Cards: Counts{Ore: 4}}, CodeInvalidDiscard},
		{"negative", s, Action{Type: ActDiscard, Seat: 1, Cards: Counts{Brick: 5, Lumber: -1}}, CodeInvalidDiscard},
		{"unknown resource", s, Action{Type: ActDiscard, Seat: 1, Cards: Counts{"gold": 4}}, CodeInvalidDiscard},
		{"seat not pending", s, Action{Type: ActDiscard, Seat: 0, Cards: Counts{}}, CodeNotYourTurn},
		{"other action while pending", s, Action{Type: ActMoveRobber, Seat: 1}, CodeIllegalAction},
		{"current player cannot move robber yet", s, Action{Type: ActMoveRobber, Seat: 0, Hex: 0},
			CodeNotYourTurn},
	})
	a, _ := mustApply(t, s, d1)
	assertPhase(t, a, PhaseDiscard)
	mustFail(t, a, d1, CodeNotYourTurn) // one discard per seat
	ab, _ := mustApply(t, a, d2)
	b, _ := mustApply(t, s, d2)
	ba, _ := mustApply(t, b, d1)
	assertPhase(t, ab, PhaseMoveRobber)
	ab.Version, ba.Version = 0, 0
	if toJSON(t, ab) != toJSON(t, ba) {
		t.Fatal("discard order changed the outcome")
	}
	assertHand(t, ab, 1, hand(2, 2, 0, 0, 0))
	assertConserved(t, ab)
}

// TestMoveRobber covers the robber move, victim eligibility and the steal (GAME-RULES §5).
func TestMoveRobber(t *testing.T) {
	s := mainState(t, 4)
	s.Phase, s.ResumePhase = PhaseMoveRobber, PhaseMain
	desert := s.Robber
	h := (desert + 5) % NumHexes
	vs := isle.Hexes[h].Vertices
	settle(&s, 0, vs[0], Settlement) // the mover's own building: never a victim
	settle(&s, 1, vs[2], Settlement)
	settle(&s, 2, vs[4], City) // holds no cards: still eligible
	give(&s, 1, hand(0, 2, 0, 1, 1))
	empty := -1
	for x := range NumHexes {
		if x != desert && len(s.robberVictims(0, x)) == 0 {
			empty = x
			break
		}
	}
	mv := func(hex, victim, idx int) Action {
		return Action{Type: ActMoveRobber, Seat: 0, Hex: hex, Victim: victim, StealIndex: idx}
	}
	runFails(t, []failCase{
		{"same hex", s, mv(desert, noSeat, 0), CodeInvalidRobberHex},
		{"off the island", s, mv(NumHexes, noSeat, 0), CodeInvalidRobberHex},
		{"negative hex", s, mv(-1, noSeat, 0), CodeInvalidRobberHex},
		{"no victim named", s, mv(h, noSeat, 0), CodeInvalidVictim},
		{"steal from yourself", s, mv(h, 0, 0), CodeInvalidVictim},
		{"victim not on hex", s, mv(h, 3, 0), CodeInvalidVictim},
		{"victim where none eligible", s, mv(empty, 1, 0), CodeInvalidVictim},
		{"steal index too high", s, mv(h, 1, 4), CodeInvalidRandom},
		{"negative steal index", s, mv(h, 1, -1), CodeInvalidRandom},
		{"steal index from empty hand", s, mv(h, 2, 1), CodeInvalidRandom},
		{"steal index without victim", s, mv(empty, noSeat, 1), CodeInvalidRandom},
	})
	// Canonical order lumber, lumber, grain, ore: index 2 is grain.
	next, evs := mustApply(t, s, mv(h, 1, 2))
	assertHand(t, next, 1, hand(0, 2, 0, 0, 1))
	assertHand(t, next, 0, one(Grain, 1))
	if next.Robber != h || next.Phase != PhaseMain || next.ResumePhase != "" {
		t.Fatalf("robber %d phase %s", next.Robber, next.Phase)
	}
	if ev := oneEvent(t, evs, EvStolen); *ev.Seat != 1 || *ev.ToSeat != 0 || ev.Resource != Grain {
		t.Fatalf("stolen %s", toJSON(t, ev))
	}
	// A victim with no cards: nothing stolen.
	next, evs = mustApply(t, s, mv(h, 2, 0))
	if len(findEvents(evs, EvStolen)) != 0 || next.Players[0].Hand.Total() != 0 {
		t.Fatal("stole from an empty hand")
	}
	// No eligible victim, desert allowed later: victim -1.
	next, _ = mustApply(t, s, mv(empty, noSeat, 0))
	assertPhase(t, next, PhaseMain)
	s2 := s
	s2.Robber = h
	victim := noSeat
	if vs := s2.robberVictims(0, desert); len(vs) > 0 {
		victim = vs[len(vs)-1]
	}
	mustApply(t, s2, mv(desert, victim, 0))
}

// TestRobberBlocksAfterMove: once moved, the robber's hex stops producing (GAME-RULES §4, §5).
func TestRobberBlocksAfterMove(t *testing.T) {
	s := preRoll(t, 3)
	h := tokenHexes(s, 12)[0]
	settle(&s, 1, isle.Hexes[h].Vertices[0], Settlement)
	s, _ = mustApply(t, s, rollAct(0, 6, 6))
	if s.Players[1].Hand.Total() != 1 {
		t.Fatal("no production before the robber")
	}
	s.Phase, s.ResumePhase = PhaseMoveRobber, PhaseMain
	s, _ = mustApply(t, s, Action{Type: ActMoveRobber, Seat: 0, Hex: h, Victim: 1, StealIndex: 0})
	s, _ = mustApply(t, s, act(0, ActEndTurn))
	s, _ = mustApply(t, s, rollAct(1, 6, 6))
	if s.Players[1].Hand.Total() != 0 {
		t.Fatal("robbed hex produced")
	}
}

// TestEndTurn: the turn passes in turn order, per-turn flags reset, and the round advances when it wraps
// (GAME-RULES §3).
func TestEndTurn(t *testing.T) {
	in := testInit(3, 1)
	s, err := NewGame(in.Config, []int{2, 0, 1}, in.Layout, in.DevDeck)
	if err != nil {
		t.Fatal(err)
	}
	s.Phase, s.Round, s.Turn, s.CurrentSeat = PhaseMain, 1, 0, 2
	s.DevPlayed, s.ProposalsMade = true, 3
	s.Players[2].DevCards = []HeldCard{{Card: Knight, BoughtThisTurn: true}}
	want := []struct{ seat, round int }{{0, 1}, {1, 1}, {2, 2}, {0, 2}}
	for i, w := range want {
		var evs []Event
		s, evs = mustApply(t, s, act(s.CurrentSeat, ActEndTurn))
		if s.CurrentSeat != w.seat || s.Round != w.round || s.Phase != PhasePreRoll {
			t.Fatalf("end %d: seat %d round %d phase %s", i, s.CurrentSeat, s.Round, s.Phase)
		}
		if i == 0 && (s.DevPlayed || s.ProposalsMade != 0 || s.Players[2].DevCards[0].BoughtThisTurn) {
			t.Fatal("per-turn flags not reset")
		}
		oneEvent(t, evs, EvTurnStarted)
		s.Phase = PhaseMain
	}
}
