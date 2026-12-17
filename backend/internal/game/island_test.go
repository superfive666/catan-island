package game

import (
	"errors"
	"testing"
)

func TestLoadIsland(t *testing.T) {
	is, err := LoadIsland()
	if err != nil {
		t.Fatal(err)
	}
	// Spot-check that the engine-facing tables agree with each other.
	for _, h := range is.Hexes {
		for k, e := range h.Edges {
			want := [2]int{min(h.Vertices[k], h.Vertices[(k+1)%6]), max(h.Vertices[k], h.Vertices[(k+1)%6])}
			if is.Edges[e].Vertices != want {
				t.Fatalf("hex %d side %d: edge %d joins %v, want %v", h.ID, k, e, is.Edges[e].Vertices, want)
			}
		}
	}
	for _, p := range is.PortSlots {
		if !is.Edges[p.Edge].Coastal {
			t.Errorf("port slot %d is not on a coastal edge", p.ID)
		}
	}
}

func TestEngineIsPlaceholder(t *testing.T) {
	if _, err := NewGame(Config{Players: 4, MaxRounds: 60}, []int{0, 1, 2, 3}, BoardLayout{}, nil); !errors.Is(err,
		ErrNotImplemented) {
		t.Fatalf("NewGame: %v", err)
	}
	s := State{Phase: PhaseMain, CurrentSeat: 2}
	got, _, err := Apply(s, Action{Type: ActEndTurn, Seat: 2})
	if !errors.Is(err, ErrNotImplemented) || got.CurrentSeat != 2 {
		t.Fatalf("Apply must leave the state unchanged: %v", err)
	}
	if v := ViewFor(s, 1); v.You != 1 || v.Phase != PhaseMain {
		t.Fatalf("ViewFor: %+v", v)
	}
}
