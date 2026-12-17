package game

import "testing"

// cities gives seat a city on each vertex (2 VP each).
func cities(s *State, seat int, vs ...int) {
	for _, v := range vs {
		settle(s, seat, v, City)
	}
}

// TestWinOnOwnTurn: the current player reaching 10 VP by any action ends the game at once (GAME-RULES §10).
func TestWinOnOwnTurn(t *testing.T) {
	s := mainState(t, 3)
	cities(&s, 0, 0, 10, 30)      // 6 VP
	settle(&s, 0, 20, Settlement) // 7
	settle(&s, 0, 40, Settlement) // 8
	edges, verts := path(t, 50, 1)
	settle(&s, 0, verts[0], Settlement) // 9 VP
	roads(&s, 0, edges...)
	give(&s, 0, hand(0, 0, 0, 2, 3))
	next, evs := mustApply(t, s, Action{Type: ActBuildCity, Seat: 0, Vertex: verts[0]})
	assertPhase(t, next, PhaseGameOver)
	if ev := oneEvent(t, evs, EvGameOver); *ev.Seat != 0 || ev.Reason != ReasonVictory {
		t.Fatalf("event %s", toJSON(t, ev))
	}
	runFails(t, []failCase{
		{"no action after game over", next, act(0, ActEndTurn), CodeIllegalAction},
		{"not even by others", next, act(1, ActEndTurn), CodeIllegalAction},
	})
	if got := LegalActions(next, 0); len(got) != 0 {
		t.Fatalf("legal actions at game over: %+v", got)
	}
}

// TestWinInPreRoll: a knight before rolling that brings largest army and 10 VP wins in pre_roll
// (GAME-RULES §9, §10).
func TestWinInPreRoll(t *testing.T) {
	s := mainState(t, 3)
	s.Phase = PhasePreRoll
	cities(&s, 0, 0, 10, 30, 40) // 8 VP
	s.Players[0].Knights = 2
	withCards(&s, 0, Knight)
	next, _ := mustApply(t, s, act(0, ActPlayKnight))
	assertPhase(t, next, PhaseGameOver)
	if next.Winner != 0 {
		t.Fatalf("winner %d", next.Winner)
	}
}

// TestNoWinOnOthersTurn: seat 1 cuts seat 0's route during its own turn, which passes the longest route award to
// seat 2 and lifts seat 2 to 10 VP. That never ends the game during seat 1's turn; seat 2 wins at the start of its
// own next turn, before rolling (GAME-RULES §9, §10).
func TestNoWinOnOthersTurn(t *testing.T) {
	s, v := cutGame(t, 7, 3, 3, 4)
	roads(&s, 2, freePath(t, s, 5)...)
	cities(&s, 2, freeVertices(t, s, 4)...) // 8 VP + award = 10
	next, _ := mustApply(t, s, Action{Type: ActBuildSettlement, Seat: 1, Vertex: v})
	if next.LongestRoute != 2 || next.VP(2) != 10 {
		t.Fatalf("holder %d, seat 2 VP %d", next.LongestRoute, next.VP(2))
	}
	assertPhase(t, next, PhaseMain)
	next, evs := mustApply(t, next, act(1, ActEndTurn))
	assertPhase(t, next, PhaseGameOver)
	if next.Winner != 2 || next.CurrentSeat != 2 {
		t.Fatalf("winner %d current %d", next.Winner, next.CurrentSeat)
	}
	oneEvent(t, evs, EvTurnStarted)
	oneEvent(t, evs, EvGameOver)
}

// TestRoundCap: passing beyond max_rounds ends the game; most VP wins, ties to the earliest in turn order
// (GAME-RULES §10).
func TestRoundCap(t *testing.T) {
	cases := []struct {
		name   string
		vp     map[int][]int // seat -> city vertices
		winner int
	}{
		{"most VP", map[int][]int{0: {0}, 2: {10, 30}}, 2},
		{"tie goes to the earliest in turn order", map[int][]int{0: {0}, 1: {10}, 2: {30}}, 1},
		{"nobody built: first in turn order", nil, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := testInit(3, 1)
			s, err := NewGame(Config{Players: 3, MaxRounds: 20}, []int{1, 2, 0}, in.Layout, in.DevDeck)
			if err != nil {
				t.Fatal(err)
			}
			for seat, vs := range c.vp {
				cities(&s, seat, vs...)
			}
			s.Phase, s.Round = PhaseMain, 20
			s.Turn, s.CurrentSeat = 1, 2
			next, _ := mustApply(t, s, act(2, ActEndTurn)) // not the last seat: round 20 continues
			if next.Phase != PhasePreRoll || next.Round != 20 {
				t.Fatalf("ended early: %s round %d", next.Phase, next.Round)
			}
			next.Phase = PhaseMain
			next, evs := mustApply(t, next, act(0, ActEndTurn))
			assertPhase(t, next, PhaseGameOver)
			if ev := oneEvent(t, evs, EvGameOver); ev.Reason != ReasonRoundLimit || next.Winner != c.winner {
				t.Fatalf("winner %d, want %d (%s)", next.Winner, c.winner, toJSON(t, ev))
			}
		})
	}
}
