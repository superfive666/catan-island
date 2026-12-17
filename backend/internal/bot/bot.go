// Package bot is the pure bot policy (docs/ARCHITECTURE.md §9). It sees only one seat's game.View, never the full
// state, and imports nothing from the project but game.
//
// Decide is the policy that fills bot seats and plays timed-out or disconnected humans; it is a placeholder until
// wp/backend writes the v1 policy. Fallback is the watchdog's guaranteed-legal move (ARCHITECTURE §6.1): the room
// actor submits it whenever Decide misses its deadline, panics, or returns an action the engine rejects, so a bot
// can never stall a game.
package bot

import "github.com/superfive666/catan-island/backend/internal/game"

// Decide returns seat's next action for view. Placeholder: it plays the fallback.
func Decide(view game.View, seat int) game.Action {
	return Fallback(view, seat)
}

// pendingChoices are answered first in any phase: an open offer of the seat's own is cancelled, an offer to it is
// rejected (never accepted), and a required discard is made.
var pendingChoices = []game.ActionType{game.ActCancelTrade, game.ActRespondTrade, game.ActDiscard}

// phaseChoice is the one free, always-safe move of each phase. Placement actions take the lowest listed target,
// which the engine guarantees legal; a build_road outside road_building would cost cards, so main just ends.
var phaseChoice = map[game.Phase]game.ActionType{
	game.PhaseSetupSettlement: game.ActPlaceSettlement,
	game.PhaseSetupRoad:       game.ActPlaceRoad,
	game.PhasePreRoll:         game.ActRoll,
	game.PhaseMoveRobber:      game.ActMoveRobber,
	game.PhaseRoadBuilding:    game.ActBuildRoad,
	game.PhaseMain:            game.ActEndTurn,
}

// Fallback picks a legal action deterministically from view.LegalActions, or returns an action with an empty type
// when view offers nothing (the seat has nothing to do). Targets the view does not list (discard cards, robber
// victim) are filled by the engine-side helpers wp/backend adds; until then they stay zero.
func Fallback(view game.View, seat int) game.Action {
	choices := pendingChoices
	if c, ok := phaseChoice[view.Phase]; ok {
		choices = append(choices[:len(choices):len(choices)], c)
	}
	for _, want := range choices {
		for _, la := range view.LegalActions {
			if la.Type != want {
				continue
			}
			a := game.Action{Type: want, Seat: seat}
			switch {
			case want == game.ActRespondTrade:
				a.Response = "reject"
			case len(la.Vertices) > 0:
				a.Vertex = la.Vertices[0]
			case len(la.Edges) > 0:
				a.Edge = la.Edges[0]
			}
			return a
		}
	}
	return game.Action{Seat: seat}
}
