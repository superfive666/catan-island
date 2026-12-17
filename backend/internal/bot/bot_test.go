package bot

import (
	"testing"

	"github.com/superfive666/catan-island/backend/internal/game"
)

func TestFallback(t *testing.T) {
	cases := []struct {
		name  string
		phase game.Phase
		legal []game.LegalAction
		want  game.Action
	}{
		{"nothing to do", game.PhaseMain, nil, game.Action{Seat: 1}},
		{"main ends the turn", game.PhaseMain,
			[]game.LegalAction{{Type: game.ActBuildRoad, Edges: []int{4}}, {Type: game.ActEndTurn}},
			game.Action{Type: game.ActEndTurn, Seat: 1}},
		{"road building takes the lowest edge", game.PhaseRoadBuilding,
			[]game.LegalAction{{Type: game.ActBuildRoad, Edges: []int{4, 7}}},
			game.Action{Type: game.ActBuildRoad, Seat: 1, Edge: 4}},
		{"pre_roll rolls", game.PhasePreRoll, []game.LegalAction{{Type: game.ActPlayKnight}, {Type: game.ActRoll}},
			game.Action{Type: game.ActRoll, Seat: 1}},
		{"setup takes the lowest vertex", game.PhaseSetupSettlement,
			[]game.LegalAction{{Type: game.ActPlaceSettlement, Vertices: []int{3, 9}}},
			game.Action{Type: game.ActPlaceSettlement, Seat: 1, Vertex: 3}},
		{"responder rejects", game.PhaseMain, []game.LegalAction{{Type: game.ActRespondTrade}},
			game.Action{Type: game.ActRespondTrade, Seat: 1, Response: "reject"}},
		{"proposer cancels", game.PhaseMain,
			[]game.LegalAction{{Type: game.ActConfirmTrade, Seats: []int{2}}, {Type: game.ActCancelTrade}},
			game.Action{Type: game.ActCancelTrade, Seat: 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Fallback(game.View{You: 1, Phase: c.phase, LegalActions: c.legal}, 1)
			if got.Type != c.want.Type || got.Vertex != c.want.Vertex || got.Edge != c.want.Edge ||
				got.Response != c.want.Response || got.Seat != c.want.Seat {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}
