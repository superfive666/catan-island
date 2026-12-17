package game

import (
	"slices"
	"testing"
)

func types(las []LegalAction) []ActionType {
	out := make([]ActionType, len(las))
	for i, la := range las {
		out[i] = la.Type
	}
	return out
}

// TestLegalActionsPerPhase spot-checks the §3 matrix as LegalActions reports it, feasibility included.
func TestLegalActionsPerPhase(t *testing.T) {
	setup := newTestGame(t, 3)
	pre := preRoll(t, 3)
	withCards(&pre, 0, Knight, VictoryPoint)
	rich := mainState(t, 3)
	settle(&rich, 0, 20, Settlement)
	twoRoads, _ := path(t, 20, 2) // the far end clears the distance rule
	roads(&rich, 0, twoRoads...)
	give(&rich, 0, hand(4, 4, 4, 4, 4))
	withCards(&rich, 0, MonopolyCard)
	rich.Players[0].DevCards = append(rich.Players[0].DevCards, HeldCard{Card: Invention, BoughtThisTurn: true})
	poor := mainState(t, 3)
	discard := preRoll(t, 3)
	give(&discard, 1, hand(8, 0, 0, 0, 0))
	discard, _ = mustApply(t, discard, rollAct(0, 3, 4))
	cases := []struct {
		name string
		s    State
		seat int
		want []ActionType
	}{
		{"setup settlement", setup, 0, []ActionType{ActPlaceSettlement}},
		{"setup, other seat", setup, 1, []ActionType{}},
		{"pre_roll: roll and playable cards, never a VP card", pre, 0, []ActionType{ActRoll, ActPlayKnight}},
		{"main with cards", rich, 0, []ActionType{ActBuildRoad, ActBuildSettlement, ActBuildCity, ActBuyDevCard,
			ActPlayMonopoly, ActBankTrade, ActProposeTrade, ActEndTurn}},
		{"main with nothing", poor, 0, []ActionType{ActEndTurn}},
		{"main, other seat", rich, 1, []ActionType{}},
		{"discard: pending seat", discard, 1, []ActionType{ActDiscard}},
		{"discard: current player owes nothing", discard, 0, []ActionType{}},
		{"seat out of range", rich, 7, []ActionType{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := LegalActions(c.s, c.seat)
			if got == nil || !slices.Equal(types(got), c.want) {
				t.Fatalf("legal %v, want %v", types(got), c.want)
			}
		})
	}
	if la, _ := legal(discard, 1, ActDiscard); la.Discard != 4 {
		t.Fatalf("discard count %d", la.Discard)
	}
	if la, _ := legal(rich, 0, ActBankTrade); *la.TradeRates != (Hand{4, 4, 4, 4, 4}) {
		t.Fatalf("rates %v", la.TradeRates)
	}
	if la, _ := legal(rich, 0, ActBuildCity); !slices.Equal(la.Vertices, []int{20}) {
		t.Fatalf("city targets %v", la.Vertices)
	}
}

// TestLegalRobberTargets: every hex but the robber's, with its eligible victims (GAME-RULES §5).
func TestLegalRobberTargets(t *testing.T) {
	s := mainState(t, 3)
	s.Phase, s.ResumePhase = PhaseMoveRobber, PhaseMain
	h := (s.Robber + 3) % NumHexes
	settle(&s, 2, isle.Hexes[h].Vertices[0], Settlement)
	settle(&s, 0, isle.Hexes[h].Vertices[3], Settlement)
	la, ok := legal(s, 0, ActMoveRobber)
	if !ok || len(la.RobberTargets) != NumHexes-1 {
		t.Fatalf("targets %+v", la.RobberTargets)
	}
	for _, tg := range la.RobberTargets {
		if tg.Hex == s.Robber {
			t.Fatal("robber's own hex listed")
		}
		if tg.Hex == h && !slices.Equal(tg.Victims, []int{2}) {
			t.Fatalf("victims on %d: %v", h, tg.Victims)
		}
	}
}

// TestPlacementTargetsComplete: in states from seeded games, a placement is accepted exactly when its target is
// listed (GAME-RULES §1, §7), so clients never need their own placement rules.
func TestPlacementTargetsComplete(t *testing.T) {
	in, log, _ := playRandomGame(t, 4, 11)
	s, err := NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
	if err != nil {
		t.Fatal(err)
	}
	checked := map[ActionType]int{}
	for i, a := range log {
		seat := actorOf(s)
		for _, typ := range []ActionType{ActPlaceSettlement, ActBuildSettlement, ActBuildCity} {
			la, listed := legal(s, seat, typ)
			for v := range NumVertices {
				_, _, err := Apply(s, Action{Type: typ, Seat: seat, Vertex: v})
				if (err == nil) != (listed && slices.Contains(la.Vertices, v)) {
					t.Fatalf("step %d %s vertex %d: listed %v, apply err %v", i, typ, v, la.Vertices, err)
				}
				if err == nil {
					checked[typ]++
				}
			}
		}
		for _, typ := range []ActionType{ActPlaceRoad, ActBuildRoad} {
			la, listed := legal(s, seat, typ)
			for e := range NumEdges {
				_, _, err := Apply(s, Action{Type: typ, Seat: seat, Edge: e})
				if (err == nil) != (listed && slices.Contains(la.Edges, e)) {
					t.Fatalf("step %d %s edge %d: listed %v, apply err %v", i, typ, e, la.Edges, err)
				}
				if err == nil {
					checked[typ]++
				}
			}
		}
		if s, _, err = Apply(s, a); err != nil {
			t.Fatal(err)
		}
	}
	for _, typ := range []ActionType{ActPlaceSettlement, ActPlaceRoad, ActBuildRoad, ActBuildSettlement,
		ActBuildCity} {
		if checked[typ] == 0 {
			t.Errorf("%s never exercised", typ)
		}
	}
}
