// Package bot is the pure bot policy (docs/ARCHITECTURE.md §9). It sees only one seat's game.View, never the full
// state, and imports nothing from the project but game.
//
// Decide is the policy that fills bot seats and plays timed-out or disconnected humans. Fallback is the watchdog's
// guaranteed-legal move (ARCHITECTURE §6.1): the room actor submits it whenever Decide misses its deadline, panics,
// or returns an action the engine rejects, so a bot can never stall a game.
//
// Neither fills the server-drawn values: the room sets roll's dice and move_robber's steal_index from crypto/rand
// before applying (GAME-RULES §5, §13).
package bot

import "github.com/superfive666/catan-island/backend/internal/game"

// Decide returns seat's next action for view. It is pure and deterministic: the same view always gives the same
// action. Out-of-turn choices come first (a discard owed, an own offer to cancel, an offer to answer), then the
// phase's decision. When view offers seat nothing, it returns an action with an empty type, as Fallback does.
// Bots never propose and never counter (GAME-RULES §6.2).
func Decide(view game.View, seat int) game.Action {
	t := newTable(view, seat)
	if la, ok := t.legal(game.ActDiscard); ok {
		return t.discard(la.Discard)
	}
	if _, ok := t.legal(game.ActCancelTrade); ok {
		return t.act(game.ActCancelTrade) // an auto-played proposer cancels the offer it inherits
	}
	if _, ok := t.legal(game.ActRespondTrade); ok {
		return t.respond()
	}
	switch view.Phase {
	case game.PhaseSetupSettlement:
		if la, ok := t.legal(game.ActPlaceSettlement); ok {
			return t.setupSettlement(la)
		}
	case game.PhaseSetupRoad:
		if la, ok := t.legal(game.ActPlaceRoad); ok {
			return t.setupRoad(la)
		}
	case game.PhasePreRoll:
		if _, ok := t.legal(game.ActRoll); ok {
			return t.preRoll()
		}
	case game.PhaseMoveRobber:
		if la, ok := t.legal(game.ActMoveRobber); ok && len(la.RobberTargets) > 0 {
			return t.moveRobber(la)
		}
	case game.PhaseRoadBuilding:
		if la, ok := t.legal(game.ActBuildRoad); ok {
			return t.freeRoad(la)
		}
	case game.PhaseMain:
		if _, ok := t.legal(game.ActEndTurn); ok {
			return t.main()
		}
	}
	return Fallback(view, seat)
}

// pendingChoices are answered first in any phase: an open offer of the seat's own is cancelled, an offer to it is
// rejected (never accepted), and a required discard is made.
var pendingChoices = []game.ActionType{game.ActCancelTrade, game.ActRespondTrade, game.ActDiscard}

// phaseChoice is the one free, always-safe move of each phase. A build_road outside road_building would cost
// cards, so main just ends the turn.
var phaseChoice = map[game.Phase]game.ActionType{
	game.PhaseSetupSettlement: game.ActPlaceSettlement,
	game.PhaseSetupRoad:       game.ActPlaceRoad,
	game.PhasePreRoll:         game.ActRoll,
	game.PhaseMoveRobber:      game.ActMoveRobber,
	game.PhaseRoadBuilding:    game.ActBuildRoad,
	game.PhaseMain:            game.ActEndTurn,
}

// Fallback picks a legal action deterministically from view.LegalActions (ARCHITECTURE §6.1), or returns an action
// with an empty type when view offers seat nothing. Every target comes from what the engine lists: the lowest
// listed vertex or edge, the first robber target and its first victim (-1 when it has none), and for a discard the
// required count taken from the seat's own hand in canonical resource order.
func Fallback(view game.View, seat int) game.Action {
	choices := pendingChoices
	if c, ok := phaseChoice[view.Phase]; ok {
		choices = append(choices[:len(choices):len(choices)], c)
	}
	for _, want := range choices {
		for _, la := range view.LegalActions {
			if la.Type == want {
				return fallbackAction(view, seat, la)
			}
		}
	}
	return game.Action{Seat: seat}
}

func fallbackAction(view game.View, seat int, la game.LegalAction) game.Action {
	a := game.Action{Type: la.Type, Seat: seat}
	switch {
	case la.Type == game.ActRespondTrade:
		a.Response = game.RespReject
	case la.Type == game.ActDiscard:
		a.Cards = canonicalDiscard(view, seat, la.Discard).Counts()
	case la.Type == game.ActMoveRobber && len(la.RobberTargets) > 0:
		tg := la.RobberTargets[0]
		a.Hex, a.Victim = tg.Hex, noSeat
		if len(tg.Victims) > 0 {
			a.Victim = tg.Victims[0]
		}
	case len(la.Vertices) > 0:
		a.Vertex = la.Vertices[0]
	case len(la.Edges) > 0:
		a.Edge = la.Edges[0]
	}
	return a
}

// canonicalDiscard takes n cards from seat's hand in canonical resource order: bricks first, then lumber, and so on.
func canonicalDiscard(view game.View, seat, n int) game.Hand {
	var out game.Hand
	if seat < 0 || seat >= len(view.Players) || view.Players[seat].Resources == nil {
		return out
	}
	h := *view.Players[seat].Resources
	for i := range h {
		take := min(h[i], n)
		out[i], n = take, n-take
	}
	return out
}
