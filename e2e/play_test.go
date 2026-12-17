package e2e

import (
	"net/http"
	"testing"
	"time"
)

// basicMove is the simplest legal move for the caller's view, read from legal_actions only (as a client must):
// discard canonically, reject offers, cancel own offers, place on the first listed target, move the robber to the
// first listed hex, roll, end the turn. nil when the caller may not act.
func basicMove(v gameView) map[string]any {
	switch {
	case v.legal("discard") != nil:
		return map[string]any{"type": "discard", "cards": discardCards(v.me().Resources, v.legal("discard").DiscardCount)}
	case v.legal("respond_trade") != nil:
		return map[string]any{"type": "respond_trade", "response": "reject"}
	case v.legal("cancel_trade") != nil:
		return map[string]any{"type": "cancel_trade"}
	case v.legal("place_settlement") != nil:
		return map[string]any{"type": "place_settlement", "vertex": v.legal("place_settlement").Vertices[0]}
	case v.legal("place_road") != nil:
		return map[string]any{"type": "place_road", "edge": v.legal("place_road").Edges[0]}
	case v.legal("move_robber") != nil:
		return robberMove(v, false)
	case v.Phase == "road_building" && v.legal("build_road") != nil:
		return map[string]any{"type": "build_road", "edge": v.legal("build_road").Edges[0]}
	case v.legal("roll") != nil:
		return map[string]any{"type": "roll"}
	case v.legal("end_turn") != nil:
		return map[string]any{"type": "end_turn"}
	}
	return nil
}

// discardCards picks n cards from the hand, most plentiful resource first (ties in canonical order).
func discardCards(hand resources, n int) resources {
	left := resources{}
	for r, c := range hand {
		left[r] = c
	}
	out := resources{}
	for range n {
		best := ""
		for _, r := range resourceOrder {
			if left[r] > 0 && (best == "" || left[r] > left[best]) {
				best = r
			}
		}
		left[best]--
		out[best]++
	}
	return out
}

// robberMove picks a robber target; with steal set it prefers a hex where a victim holds cards.
func robberMove(v gameView, steal bool) map[string]any {
	targets := v.legal("move_robber").RobberTargets
	pick := map[string]any{"type": "move_robber", "hex": targets[0].Hex, "victim": firstVictim(targets[0].Victims)}
	if !steal {
		return pick
	}
	for _, tg := range targets {
		for _, victim := range tg.Victims {
			if v.Players[victim].ResourceCount > 0 {
				return map[string]any{"type": "move_robber", "hex": tg.Hex, "victim": victim}
			}
		}
	}
	return pick
}

func firstVictim(victims []int) int {
	if len(victims) == 0 {
		return -1
	}
	return victims[0]
}

// driveUntil plays the given humans with basicMove until done holds for their fresh views (index-aligned with
// clients). Bots and clocks play the other seats meanwhile. A move that lost a race (409/403) is simply retried
// from a fresh view.
func driveUntil(t *testing.T, number string, clients []*client, timeout time.Duration,
	done func([]gameState) bool) []gameState {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		states := make([]gameState, len(clients))
		for i, c := range clients {
			states[i] = c.game(number)
		}
		if done(states) {
			return states
		}
		acted := false
		for i, c := range clients {
			move := basicMove(states[i].View)
			if move == nil || states[i].View.Phase == "game_over" {
				continue
			}
			switch r := c.act(number, states[i].Version, move); r.status {
			case http.StatusOK:
				acted = true
			case http.StatusConflict, http.StatusForbidden:
			default:
				t.Fatalf("%s: basic move %v at v%d: %d %s", c.name, move, states[i].Version, r.status,
					truncate(r.body))
			}
		}
		if !acted {
			time.Sleep(15 * time.Millisecond)
		}
	}
	t.Fatalf("game %s: condition not reached within %s", number, timeout)
	return nil
}

// waitState polls the caller's view, without acting, until pred holds.
func waitState(t *testing.T, c *client, number string, timeout time.Duration, what string,
	pred func(gameState) bool) gameState {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		gs := c.game(number)
		if pred(gs) {
			return gs
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: waiting for %s: still v%d phase %s current %d", c.name, what, gs.Version, gs.View.Phase,
				gs.View.CurrentSeat)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// canAct reports whether the view lists anything for its seat.
func canAct(gs gameState) bool { return len(gs.View.LegalActions) > 0 }
