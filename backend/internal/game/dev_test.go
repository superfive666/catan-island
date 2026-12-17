package game

import "testing"

// withCards gives seat the listed playable cards (bought on an earlier turn).
func withCards(s *State, seat int, cards ...DevCard) {
	for _, c := range cards {
		s.Players[seat].DevCards = append(s.Players[seat].DevCards, HeldCard{Card: c})
	}
}

// TestDevCardTiming: at most one play per turn, never a card bought this turn, only in pre_roll or main
// (GAME-RULES §8).
func TestDevCardTiming(t *testing.T) {
	s := mainState(t, 3)
	withCards(&s, 0, Knight, MonopolyCard)
	fresh := mainState(t, 3)
	fresh.Players[0].DevCards = []HeldCard{{Card: Knight, BoughtThisTurn: true}}
	played := s.clone()
	played.DevPlayed = true
	discard := s.clone()
	discard.Phase = PhaseDiscard
	discard.Players[0].MustDiscard = 4
	robber := s.clone()
	robber.Phase, robber.ResumePhase = PhaseMoveRobber, PhaseMain
	runFails(t, []failCase{
		{"bought this turn", fresh, act(0, ActPlayKnight), CodeIllegalAction},
		{"not held", s, act(0, ActPlayRoadBuilding), CodeIllegalAction},
		{"second play this turn", played, Action{Type: ActPlayMonopoly, Seat: 0, Resource: Ore}, CodeDevLimit},
		{"during discard", discard, act(0, ActPlayKnight), CodeIllegalAction},
		{"during robber move", robber, act(0, ActPlayKnight), CodeIllegalAction},
		{"victory point is never played", s, Action{Type: "play_victory_point", Seat: 0}, CodeIllegalAction},
		{"out of turn", s, act(1, ActPlayKnight), CodeNotYourTurn},
	})
	// One play uses the flag; the second card waits for the next turn.
	next, _ := mustApply(t, s, act(0, ActPlayKnight))
	if !next.DevPlayed || len(next.Players[0].DevCards) != 1 {
		t.Fatalf("knight not spent: %+v", next.Players[0].DevCards)
	}
	next, _ = mustApply(t, next, Action{Type: ActMoveRobber, Seat: 0, Hex: (s.Robber + 1) % NumHexes, Victim: noSeat})
	mustFail(t, next, Action{Type: ActPlayMonopoly, Seat: 0, Resource: Ore}, CodeDevLimit)
	// The card bought this turn is playable after the turn passes.
	fresh, _ = mustApply(t, fresh, act(0, ActEndTurn))
	fresh.CurrentSeat, fresh.Turn, fresh.Phase = 0, 0, PhasePreRoll
	mustApply(t, fresh, act(0, ActPlayKnight))
}

// TestKnight: knights +1, robber move without discard, then back to the phase it was played in (GAME-RULES §8).
func TestKnight(t *testing.T) {
	for _, from := range []Phase{PhasePreRoll, PhaseMain} {
		t.Run(string(from), func(t *testing.T) {
			s := mainState(t, 3)
			s.Phase = from
			withCards(&s, 0, Knight)
			give(&s, 1, hand(5, 5, 0, 0, 0)) // >7 cards, but a knight never triggers discards
			next, evs := mustApply(t, s, act(0, ActPlayKnight))
			assertPhase(t, next, PhaseMoveRobber)
			oneEvent(t, evs, EvKnightPlayed)
			if next.Players[0].Knights != 1 || next.Players[1].MustDiscard != 0 {
				t.Fatalf("knights %d, discard %d", next.Players[0].Knights, next.Players[1].MustDiscard)
			}
			next, _ = mustApply(t, next, Action{Type: ActMoveRobber, Seat: 0, Hex: (s.Robber + 1) % NumHexes,
				Victim: noSeat})
			assertPhase(t, next, from)
		})
	}
}

// TestMonopoly: every other player hands over all cards of the resource, zero is fine (GAME-RULES §8).
func TestMonopoly(t *testing.T) {
	s := mainState(t, 4)
	withCards(&s, 0, MonopolyCard)
	give(&s, 0, hand(0, 0, 1, 0, 0))
	give(&s, 1, hand(0, 0, 3, 1, 0))
	give(&s, 3, hand(2, 0, 2, 0, 0))
	mustFail(t, s, Action{Type: ActPlayMonopoly, Seat: 0, Resource: "gold"}, CodeIllegalAction)
	next, evs := mustApply(t, s, Action{Type: ActPlayMonopoly, Seat: 0, Resource: Wool})
	assertHand(t, next, 0, hand(0, 0, 6, 0, 0))
	assertHand(t, next, 1, hand(0, 0, 0, 1, 0))
	assertHand(t, next, 3, hand(2, 0, 0, 0, 0))
	if ev := oneEvent(t, evs, EvMonopolyPlayed); *ev.Count != 5 {
		t.Fatalf("monopoly total %d", *ev.Count)
	}
	assertConserved(t, next)
	// Nobody holds any: still a legal play.
	next, _ = mustApply(t, s, Action{Type: ActPlayMonopoly, Seat: 0, Resource: Ore})
	assertHand(t, next, 0, hand(0, 0, 1, 0, 0))
}

// TestRoadBuilding: two free roads, then back; the phase ends early without pieces or legal edges
// (GAME-RULES §8).
func TestRoadBuilding(t *testing.T) {
	s := mainState(t, 3)
	s.Phase = PhasePreRoll
	withCards(&s, 0, RoadBuilding)
	edges, verts := path(t, 20, 3)
	settle(&s, 0, verts[0], Settlement)
	next, _ := mustApply(t, s, act(0, ActPlayRoadBuilding))
	assertPhase(t, next, PhaseRoadBuilding)
	mustFail(t, next, rollAct(0, 1, 2), CodeIllegalAction)
	mustFail(t, next, act(0, ActEndTurn), CodeIllegalAction) // cannot end it early
	next, _ = mustApply(t, next, Action{Type: ActBuildRoad, Seat: 0, Edge: edges[0]})
	if next.FreeRoads != 1 || next.Players[0].Hand.Total() != 0 {
		t.Fatalf("free roads %d", next.FreeRoads)
	}
	next, _ = mustApply(t, next, Action{Type: ActBuildRoad, Seat: 0, Edge: edges[1]})
	assertPhase(t, next, PhasePreRoll)
	if next.FreeRoads != 0 || next.Players[0].RoadsLeft != 13 {
		t.Fatalf("after: free %d, roads left %d", next.FreeRoads, next.Players[0].RoadsLeft)
	}

	// One piece left: the phase ends after one road.
	last := s.clone()
	last.Players[0].RoadsLeft = 1
	next, _ = mustApply(t, last, act(0, ActPlayRoadBuilding))
	next, _ = mustApply(t, next, Action{Type: ActBuildRoad, Seat: 0, Edge: edges[0]})
	assertPhase(t, next, PhasePreRoll)

	// No legal edge at all: the card is spent and the phase ends at once.
	none := mainState(t, 3)
	withCards(&none, 0, RoadBuilding)
	next, _ = mustApply(t, none, act(0, ActPlayRoadBuilding))
	assertPhase(t, next, PhaseMain)
	if len(next.Players[0].DevCards) != 0 || !next.DevPlayed {
		t.Fatal("card not spent")
	}
}

// TestInvention: two cards from the supply, a = b allowed; supply_empty leaves the card unused (GAME-RULES §8).
func TestInvention(t *testing.T) {
	s := mainState(t, 3)
	withCards(&s, 0, Invention)
	next, _ := mustApply(t, s, Action{Type: ActPlayInvention, Seat: 0, A: Ore, B: Ore})
	assertHand(t, next, 0, hand(0, 0, 0, 0, 2))
	next, _ = mustApply(t, s, Action{Type: ActPlayInvention, Seat: 0, A: Brick, B: Grain})
	assertHand(t, next, 0, hand(1, 0, 0, 1, 0))
	assertConserved(t, next)

	short := s.clone()
	give(&short, 1, hand(0, 0, 0, 0, 18)) // one ore left
	mustFail(t, short, Action{Type: ActPlayInvention, Seat: 0, A: Ore, B: Ore}, CodeSupplyEmpty)
	mustFail(t, short, Action{Type: ActPlayInvention, Seat: 0, A: Ore, B: "gold"}, CodeIllegalAction)
	next, _ = mustApply(t, short, Action{Type: ActPlayInvention, Seat: 0, A: Ore, B: Wool})
	assertHand(t, next, 0, hand(0, 0, 1, 0, 1))
}

// TestVictoryPointCards: VP cards count from the moment they are bought, including that turn, and win then
// (GAME-RULES §8, §10).
func TestVictoryPointCards(t *testing.T) {
	s := mainState(t, 3)
	for _, v := range []int{0, 10, 20, 30} {
		settle(&s, 0, v, City) // 8 VP
	}
	withCards(&s, 0, VictoryPoint)
	s.DevDeck = []DevCard{VictoryPoint, Knight}
	give(&s, 0, hand(0, 0, 1, 1, 1))
	if s.VP(0) != 9 || s.PublicVP(0) != 8 {
		t.Fatalf("VP %d public %d", s.VP(0), s.PublicVP(0))
	}
	next, evs := mustApply(t, s, act(0, ActBuyDevCard))
	assertPhase(t, next, PhaseGameOver)
	if ev := oneEvent(t, evs, EvGameOver); *ev.Seat != 0 || ev.Reason != ReasonVictory || next.Winner != 0 {
		t.Fatalf("game over %s", toJSON(t, ev))
	}
}
