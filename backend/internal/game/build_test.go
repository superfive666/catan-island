package game

import "testing"

// TestBuildRoad covers road cost, pieces and the connection rule, including the block by an opponent building
// (GAME-RULES §7).
func TestBuildRoad(t *testing.T) {
	s := mainState(t, 3)
	edges, verts := path(t, 20, 3) // verts[0] -e0- verts[1] -e1- verts[2] -e2- verts[3]
	settle(&s, 0, verts[0], Settlement)
	roads(&s, 0, edges[0])
	give(&s, 0, hand(3, 3, 0, 0, 0))
	far := -1
	for e := range NumEdges {
		if !s.canRoad(0, e) && s.Roads[e] == noSeat {
			far = e
			break
		}
	}
	blocked := s.clone()
	settle(&blocked, 1, verts[1], Settlement)
	poor := mainState(t, 3)
	settle(&poor, 0, verts[0], Settlement)
	give(&poor, 0, hand(1, 0, 0, 0, 0))
	noPieces := s.clone()
	noPieces.Players[0].RoadsLeft = 0
	b := func(e int) Action { return Action{Type: ActBuildRoad, Seat: 0, Edge: e} }
	runFails(t, []failCase{
		{"unconnected edge", s, b(far), CodeInvalidPlacement},
		{"occupied edge", s, b(edges[0]), CodeInvalidPlacement},
		{"edge out of range", s, b(NumEdges), CodeInvalidPlacement},
		{"through an opponent settlement", blocked, b(edges[1]), CodeInvalidPlacement},
		{"insufficient resources", poor, b(isle.Vertices[verts[0]].Edges[0]), CodeInsufficientResources},
		{"no road pieces", noPieces, b(edges[1]), CodeNoPieces},
		{"other seat", s, Action{Type: ActBuildRoad, Seat: 1, Edge: edges[1]}, CodeNotYourTurn},
		{"in pre_roll", func() State { x := s; x.Phase = PhasePreRoll; return x }(), b(edges[1]), CodeIllegalAction},
	})
	// Extending from the road's far end (case b) and from the settlement (case a) both work.
	next, evs := mustApply(t, s, b(edges[1]))
	oneEvent(t, evs, EvRoadBuilt)
	if next.Roads[edges[1]] != 0 || next.Players[0].RoadsLeft != s.Players[0].RoadsLeft-1 {
		t.Fatal("road not placed")
	}
	assertHand(t, next, 0, hand(2, 2, 0, 0, 0))
	assertConserved(t, next)
	for _, e := range isle.Vertices[verts[0]].Edges {
		if e != edges[0] {
			mustApply(t, s, b(e))
		}
	}
	// A road may still end at the opponent building, coming from the own side.
	blocked2 := s.clone()
	settle(&blocked2, 1, verts[2], Settlement)
	mustApply(t, blocked2, b(edges[1]))
}

// TestBuildSettlement covers cost, pieces, the distance rule and the own-road connection (GAME-RULES §7).
func TestBuildSettlement(t *testing.T) {
	s := mainState(t, 3)
	edges, verts := path(t, 20, 3)
	settle(&s, 0, verts[0], Settlement)
	roads(&s, 0, edges[0], edges[1])
	give(&s, 0, hand(2, 2, 2, 2, 0))
	opp := s.clone()
	opp.Roads[edges[1]] = 1 // verts[2] touched only by an opponent road
	poor := s.clone()
	poor.Players[0].Hand = hand(1, 1, 1, 0, 0)
	noPieces := s.clone()
	noPieces.Players[0].SettlementsLeft = 0
	b := func(v int) Action { return Action{Type: ActBuildSettlement, Seat: 0, Vertex: v} }
	runFails(t, []failCase{
		{"distance rule", s, b(verts[1]), CodeInvalidPlacement},
		{"occupied", s, b(verts[0]), CodeInvalidPlacement},
		{"no own road", s, b(verts[3]), CodeInvalidPlacement},
		{"only an opponent road", opp, b(verts[2]), CodeInvalidPlacement},
		{"out of range", s, b(NumVertices), CodeInvalidPlacement},
		{"insufficient resources", poor, b(verts[2]), CodeInsufficientResources},
		{"no settlement pieces", noPieces, b(verts[2]), CodeNoPieces},
	})
	next, evs := mustApply(t, s, b(verts[2]))
	oneEvent(t, evs, EvSettlementBuilt)
	if next.Buildings[verts[2]] != (Building{Seat: 0, Kind: Settlement}) || next.Players[0].SettlementsLeft != 3 {
		t.Fatal("settlement not placed")
	}
	assertHand(t, next, 0, hand(1, 1, 1, 1, 0))
	assertConserved(t, next)
}

// TestBuildCity: only on the player's own settlement; the settlement piece returns (GAME-RULES §7).
func TestBuildCity(t *testing.T) {
	s := mainState(t, 3)
	settle(&s, 0, 10, Settlement)
	settle(&s, 0, 30, City)
	settle(&s, 1, 40, Settlement)
	give(&s, 0, hand(0, 0, 0, 2, 3))
	poor := s.clone()
	poor.Players[0].Hand = hand(0, 0, 0, 2, 2)
	noPieces := s.clone()
	noPieces.Players[0].CitiesLeft = 0
	b := func(v int) Action { return Action{Type: ActBuildCity, Seat: 0, Vertex: v} }
	runFails(t, []failCase{
		{"opponent settlement", s, b(40), CodeInvalidPlacement},
		{"own city", s, b(30), CodeInvalidPlacement},
		{"empty vertex", s, b(0), CodeInvalidPlacement},
		{"out of range", s, b(-1), CodeInvalidPlacement},
		{"insufficient resources", poor, b(10), CodeInsufficientResources},
		{"no city pieces", noPieces, b(10), CodeNoPieces},
	})
	next, evs := mustApply(t, s, b(10))
	oneEvent(t, evs, EvCityBuilt)
	p := next.Players[0]
	if next.Buildings[10].Kind != City || p.CitiesLeft != 2 || p.SettlementsLeft != s.Players[0].SettlementsLeft+1 {
		t.Fatalf("city: %+v", p)
	}
	if next.PublicVP(0) != 4 {
		t.Fatalf("VP %d, want 4 (two cities)", next.PublicVP(0))
	}
	assertConserved(t, next)
}

// TestBuyDevCard: costs ore + wool + grain, takes the deck's front card, marks it bought this turn
// (GAME-RULES §7, §8).
func TestBuyDevCard(t *testing.T) {
	s := mainState(t, 3)
	s.DevDeck = []DevCard{Invention, Knight}
	give(&s, 0, hand(0, 0, 1, 1, 1))
	next, evs := mustApply(t, s, act(0, ActBuyDevCard))
	if ev := oneEvent(t, evs, EvDevCardBought); ev.Card != Invention {
		t.Fatalf("event %s", toJSON(t, ev))
	}
	if got := next.Players[0].DevCards; len(got) != 1 || got[0] != (HeldCard{Card: Invention, BoughtThisTurn: true}) ||
		len(next.DevDeck) != 1 {
		t.Fatalf("dev cards %+v deck %v", got, next.DevDeck)
	}
	assertConserved(t, next)
	mustFail(t, next, act(0, ActBuyDevCard), CodeInsufficientResources)
	empty := s.clone()
	empty.DevDeck = nil
	mustFail(t, empty, act(0, ActBuyDevCard), CodeDeckEmpty)
}
