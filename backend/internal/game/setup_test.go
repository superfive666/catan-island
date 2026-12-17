package game

import (
	"errors"
	"slices"
	"testing"
)

// setupSpots returns 2n settlement vertices that are pairwise far apart, with one free edge each.
func setupSpots(t *testing.T, n int) []int {
	t.Helper()
	s := newTestGame(t, 4)
	var out []int
	for v := 0; v < NumVertices && len(out) < n; v++ {
		if s.settlementSpotFree(v) {
			s.Buildings[v] = Building{Seat: 0, Kind: Settlement}
			out = append(out, v)
		}
	}
	return out
}

// TestSetupSnakeDraft: round 1 in turn order, round 2 reversed, settlement then road each (GAME-RULES §1).
func TestSetupSnakeDraft(t *testing.T) {
	for _, tc := range []struct {
		order []int
		want  []int
	}{
		{[]int{2, 0, 1}, []int{2, 0, 1, 1, 0, 2}},
		{[]int{3, 1, 0, 2}, []int{3, 1, 0, 2, 2, 0, 1, 3}},
	} {
		in := testInit(len(tc.order), 1)
		s, err := NewGame(in.Config, tc.order, in.Layout, in.DevDeck)
		if err != nil {
			t.Fatal(err)
		}
		spots := setupSpots(t, len(tc.want))
		var got []int
		for i, v := range spots {
			assertPhase(t, s, PhaseSetupSettlement)
			got = append(got, s.CurrentSeat)
			seat := s.CurrentSeat
			s, _ = mustApply(t, s, Action{Type: ActPlaceSettlement, Seat: seat, Vertex: v})
			assertPhase(t, s, PhaseSetupRoad)
			if s.CurrentSeat != seat || s.Round != 0 {
				t.Fatalf("step %d: road by seat %d round %d", i, s.CurrentSeat, s.Round)
			}
			s, _ = mustApply(t, s, Action{Type: ActPlaceRoad, Seat: seat, Edge: isle.Vertices[v].Edges[0]})
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("order %v: placements by %v, want %v", tc.order, got, tc.want)
		}
		// After the last setup road the first player starts turn 1 in pre_roll (GAME-RULES §1).
		assertPhase(t, s, PhasePreRoll)
		if s.CurrentSeat != tc.order[0] || s.Round != 1 {
			t.Fatalf("turn 1: seat %d round %d", s.CurrentSeat, s.Round)
		}
	}
}

// TestSetupPlacementRules covers the setup settlement and road rules (GAME-RULES §1, distance rule §7).
func TestSetupPlacementRules(t *testing.T) {
	s := newTestGame(t, 3)
	v := 20
	nb := isle.Vertices[v].Vertices[0]
	s1, _ := mustApply(t, s, Action{Type: ActPlaceSettlement, Seat: 0, Vertex: v})
	notTouching := slices.IndexFunc(isle.Edges, func(e Edge) bool { return !edgeTouches(e.ID, v) })
	s2, _ := mustApply(t, s1, Action{Type: ActPlaceRoad, Seat: 0, Edge: isle.Vertices[v].Edges[0]})
	s3, _ := mustApply(t, s2, Action{Type: ActPlaceSettlement, Seat: 1, Vertex: 40})
	taken := isle.Vertices[40].Edges[0]
	s3.Roads[taken] = 0
	runFails(t, []failCase{
		{"vertex out of range", s, Action{Type: ActPlaceSettlement, Seat: 0, Vertex: NumVertices}, CodeInvalidPlacement},
		{"negative vertex", s, Action{Type: ActPlaceSettlement, Seat: 0, Vertex: -1}, CodeInvalidPlacement},
		{"wrong seat", s, Action{Type: ActPlaceSettlement, Seat: 1, Vertex: v}, CodeNotYourTurn},
		{"seat out of range", s, Action{Type: ActPlaceSettlement, Seat: 3, Vertex: v}, CodeNotYourTurn},
		{"road before settlement", s, Action{Type: ActPlaceRoad, Seat: 0, Edge: 0}, CodeIllegalAction},
		{"roll in setup", s, rollAct(0, 3, 4), CodeIllegalAction},
		{"road not touching the new settlement", s1, Action{Type: ActPlaceRoad, Seat: 0, Edge: notTouching},
			CodeInvalidPlacement},
		{"edge out of range", s1, Action{Type: ActPlaceRoad, Seat: 0, Edge: NumEdges}, CodeInvalidPlacement},
		{"second settlement instead of road", s1, Action{Type: ActPlaceSettlement, Seat: 0, Vertex: 0},
			CodeIllegalAction},
		{"occupied vertex", s2, Action{Type: ActPlaceSettlement, Seat: 1, Vertex: v}, CodeInvalidPlacement},
		{"distance rule", s2, Action{Type: ActPlaceSettlement, Seat: 1, Vertex: nb}, CodeInvalidPlacement},
		{"occupied edge", s3, Action{Type: ActPlaceRoad, Seat: 1, Edge: taken}, CodeInvalidPlacement},
	})
}

// TestSetupSecondSettlementResources: only the round-2 settlement earns 1 card per touching terrain hex; the
// desert gives nothing (GAME-RULES §1).
func TestSetupSecondSettlementResources(t *testing.T) {
	s := newTestGame(t, 3)
	desert := hexOf(t, s, Desert)
	var dv int // a vertex touching the desert and two other hexes
	for _, v := range isle.Hexes[desert].Vertices {
		if len(isle.Vertices[v].Hexes) == 3 {
			dv = v
			break
		}
	}
	spots := setupSpots(t, 6)
	spots = slices.DeleteFunc(spots, func(v int) bool {
		return v == dv || slices.Contains(isle.Vertices[dv].Vertices, v)
	})
	order := []int{spots[0], spots[1], spots[2], spots[3], spots[4], dv}
	var want Hand
	for _, h := range isle.Vertices[dv].Hexes {
		if r, ok := terrainResource[s.Layout.Terrain[h]]; ok {
			want = want.Plus(one(r, 1))
		}
	}
	for i, v := range order {
		seat := s.CurrentSeat
		var evs []Event
		s, evs = mustApply(t, s, Action{Type: ActPlaceSettlement, Seat: seat, Vertex: v})
		if i < 3 && len(findEvents(evs, EvSetupResources)) != 0 {
			t.Fatalf("round-1 settlement earned resources")
		}
		if i >= 3 {
			oneEvent(t, evs, EvSetupResources)
		}
		if i == 5 {
			assertHand(t, s, seat, want)
			if want.Total() != 2 {
				t.Fatalf("desert corner earned %d cards, want 2", want.Total())
			}
		}
		edge := -1
		for _, e := range isle.Vertices[v].Edges {
			if s.Roads[e] == noSeat {
				edge = e
				break
			}
		}
		s, _ = mustApply(t, s, Action{Type: ActPlaceRoad, Seat: seat, Edge: edge})
	}
	assertConserved(t, s)
}

// TestNewGameValidation: NewGame rejects every layout breaking GAME-RULES §2.2 with invalid_layout, and bad config,
// turn order or deck (§1, §8) with ErrInvalidInit.
func TestNewGameValidation(t *testing.T) {
	good := testInit(4, 5)
	type mut func(*Init)
	swapTo := func(f func(l *BoardLayout)) mut { return func(in *Init) { f(&in.Layout) } }
	layoutCases := map[string]mut{
		"desert token": swapTo(func(l *BoardLayout) {
			d := slices.Index(l.Terrain[:], Desert)
			o := (d + 1) % NumHexes
			l.Token[d], l.Token[o] = l.Token[o], l.Token[d]
		}),
		"terrain count": swapTo(func(l *BoardLayout) {
			for h, tr := range l.Terrain {
				if tr == Hills {
					l.Terrain[h] = Forest
					return
				}
			}
		}),
		"two deserts": swapTo(func(l *BoardLayout) {
			for h, tr := range l.Terrain {
				if tr == Hills {
					l.Terrain[h], l.Token[h] = Desert, 0
					return
				}
			}
		}),
		"token set": swapTo(func(l *BoardLayout) {
			for h, tok := range l.Token {
				if tok == 2 {
					l.Token[h] = 3
					return
				}
			}
		}),
		"port composition": swapTo(func(l *BoardLayout) {
			l.Port[slices.IndexFunc(l.Port[:], func(p PortType) bool { return p != GenericPort })] = GenericPort
		}),
		"red rule": swapTo(func(l *BoardLayout) {
			// Put the 6 and an 8 on two adjacent non-desert hexes by swapping tokens.
			six := slices.Index(l.Token[:], 6)
			for _, n := range isle.hexNeighbors[six] {
				if l.Terrain[n] == Desert || isRed(l.Token[n]) {
					continue
				}
				eight := slices.Index(l.Token[:], 8)
				l.Token[n], l.Token[eight] = l.Token[eight], l.Token[n]
				return
			}
		}),
	}
	for name, m := range layoutCases {
		t.Run(name, func(t *testing.T) {
			in := good
			m(&in)
			_, err := NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
			if ErrorCode(err) != CodeInvalidLayout {
				t.Fatalf("err = %v, want invalid_layout", err)
			}
		})
	}
	initCases := map[string]mut{
		"2 players":       func(in *Init) { in.Config.Players, in.TurnOrder = 2, []int{0, 1} },
		"5 players":       func(in *Init) { in.Config.Players, in.TurnOrder = 5, []int{0, 1, 2, 3, 4} },
		"max_rounds 19":   func(in *Init) { in.Config.MaxRounds = 19 },
		"max_rounds 101":  func(in *Init) { in.Config.MaxRounds = 101 },
		"turn order dup":  func(in *Init) { in.TurnOrder = []int{0, 1, 1, 2} },
		"turn order seat": func(in *Init) { in.TurnOrder = []int{0, 1, 2, 4} },
		"short deck":      func(in *Init) { in.DevDeck = in.DevDeck[1:] },
		"wrong deck":      func(in *Init) { in.DevDeck = slices.Clone(in.DevDeck); in.DevDeck[0] = VictoryPoint },
	}
	for name, m := range initCases {
		t.Run(name, func(t *testing.T) {
			in := good
			m(&in)
			if _, err := NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck); !errors.Is(err, ErrInvalidInit) {
				t.Fatalf("err = %v, want ErrInvalidInit", err)
			}
		})
	}
}

// TestNewGameInitialState: supply 19 each, 25-card deck, 15/5/4 pieces, robber on the desert, round 0, first
// player placing (GAME-RULES §1, §2).
func TestNewGameInitialState(t *testing.T) {
	in := testInit(3, 7)
	in.TurnOrder = []int{1, 2, 0}
	s, err := NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
	if err != nil {
		t.Fatal(err)
	}
	if s.Supply != (Hand{19, 19, 19, 19, 19}) || len(s.DevDeck) != 25 || s.Round != 0 || s.CurrentSeat != 1 {
		t.Fatalf("initial state: %+v", s)
	}
	if s.Layout.Terrain[s.Robber] != Desert {
		t.Fatalf("robber starts on %s", s.Layout.Terrain[s.Robber])
	}
	for _, p := range s.Players {
		if p.RoadsLeft != 15 || p.SettlementsLeft != 5 || p.CitiesLeft != 4 || p.Hand.Total() != 0 {
			t.Fatalf("player %+v", p)
		}
	}
	// NewGame copies its slice inputs.
	in.TurnOrder[0], in.DevDeck[0] = 0, MonopolyCard
	if s.TurnOrder[0] != 1 || s.DevDeck[0] != Knight {
		t.Fatal("NewGame aliases its inputs")
	}
	// Many server-style random layouts are all accepted.
	for seed := uint64(1); seed <= 200; seed++ {
		if err := validateLayout(randomLayout(seed)); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
	}
}
