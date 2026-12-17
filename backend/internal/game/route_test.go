package game

import (
	"slices"
	"testing"
)

// thirdEdge returns the edge at v that is neither a nor b, or -1 when v has only two edges.
func thirdEdge(v, a, b int) int {
	for _, e := range isle.Vertices[v].Edges {
		if e != a && e != b {
			return e
		}
	}
	return -1
}

// disjoint fails the test when two road sets share an edge.
func disjoint(t *testing.T, a, b []int) {
	t.Helper()
	for _, e := range a {
		if slices.Contains(b, e) {
			t.Fatalf("test paths overlap on edge %d", e)
		}
	}
}

// TestRouteLength: the longest trail, branches never add up, loops count once, an opponent building cuts a trail
// but a trail may end at one (GAME-RULES §9).
func TestRouteLength(t *testing.T) {
	ring := isle.Hexes[9].Edges[:]
	ringV := isle.Hexes[9].Vertices
	tail := thirdEdge(ringV[0], ring[0], ring[5])
	edges, verts := path(t, 0, 5)
	branchAt := slices.IndexFunc(verts[1:4], func(v int) bool { return len(isle.Vertices[v].Edges) == 3 }) + 1
	if branchAt == 0 {
		t.Fatal("no interior vertex with a branch")
	}
	branch := thirdEdge(verts[branchAt], edges[branchAt-1], edges[branchAt])
	cases := []struct {
		name  string
		roads []int
		opp   int // vertex holding an opponent settlement, or -1
		want  int
	}{
		{"none", nil, -1, 0},
		{"single", edges[:1], -1, 1},
		{"path of 5", edges, -1, 5},
		{"ring of 6", ring, -1, 6},
		{"ring plus a tail", append(slices.Clone(ring), tail), -1, 7},
		{"branch does not add", append(slices.Clone(edges[:4]), branch), -1, 4},
		{"cut in the middle", edges, verts[2], 3},
		{"cut near the start", edges, verts[1], 4},
		{"opponent at the end", edges, verts[5], 5},
		{"opponent on the ring", ring, ringV[3], 6},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := mainState(t, 3)
			roads(&s, 0, c.roads...)
			if c.opp >= 0 {
				s.Buildings[c.opp] = Building{Seat: 1, Kind: Settlement}
			}
			if got := s.routeLength(0); got != c.want {
				t.Fatalf("route length %d, want %d", got, c.want)
			}
		})
	}
	// The owner's own building never cuts.
	s := mainState(t, 3)
	roads(&s, 0, edges...)
	settle(&s, 0, verts[2], Settlement)
	if s.routeLength(0) != 5 {
		t.Fatal("own settlement cut the route")
	}
}

// awardGame gives seat 0 a road path of n0 edges from vertex 0, ending one short so the next road completes it,
// and seat 1 a path of n1 edges from vertex 53.
func awardGame(t *testing.T, n0, n1 int) (State, []int, []int) {
	t.Helper()
	s := mainState(t, 3)
	e0, v0 := path(t, 0, n0)
	e1, _ := path(t, 53, n1)
	disjoint(t, e0, e1)
	settle(&s, 0, v0[0], Settlement)
	roads(&s, 0, e0[:n0-1]...)
	roads(&s, 1, e1...)
	give(&s, 0, hand(3, 3, 0, 0, 0))
	return s, e0, v0
}

// TestLongestRouteAward covers taking and keeping the award (GAME-RULES §9).
func TestLongestRouteAward(t *testing.T) {
	t.Run("first route of 5 takes it", func(t *testing.T) {
		s, e0, _ := awardGame(t, 5, 3)
		s.LongestRoute = noSeat
		next, evs := mustApply(t, s, Action{Type: ActBuildRoad, Seat: 0, Edge: e0[4]})
		if ev := oneEvent(t, evs, EvLongestRouteChanged); *ev.Seat != 0 || *ev.Count != 5 {
			t.Fatalf("event %s", toJSON(t, ev))
		}
		if next.LongestRoute != 0 || next.PublicVP(0) != 3 {
			t.Fatalf("holder %d VP %d", next.LongestRoute, next.PublicVP(0))
		}
	})
	t.Run("4 is not enough", func(t *testing.T) {
		s, e0, _ := awardGame(t, 4, 3)
		next, _ := mustApply(t, s, Action{Type: ActBuildRoad, Seat: 0, Edge: e0[3]})
		if next.LongestRoute != noSeat {
			t.Fatal("award for a route of 4")
		}
	})
	t.Run("a tie never takes it from the holder", func(t *testing.T) {
		s, e0, _ := awardGame(t, 5, 5)
		s.LongestRoute = 1
		next, evs := mustApply(t, s, Action{Type: ActBuildRoad, Seat: 0, Edge: e0[4]})
		if next.LongestRoute != 1 || len(findEvents(evs, EvLongestRouteChanged)) != 0 {
			t.Fatal("tie took the award")
		}
	})
	t.Run("a longer route takes it", func(t *testing.T) {
		s, e0, _ := awardGame(t, 6, 5)
		s.LongestRoute = 1
		next, _ := mustApply(t, s, Action{Type: ActBuildRoad, Seat: 0, Edge: e0[5]})
		if next.LongestRoute != 0 || next.PublicVP(1) != 0 {
			t.Fatalf("holder %d", next.LongestRoute)
		}
	})
	t.Run("a tie for first with no holder leaves it in the supply", func(t *testing.T) {
		s, e0, _ := awardGame(t, 5, 5)
		next, _ := mustApply(t, s, Action{Type: ActBuildRoad, Seat: 0, Edge: e0[4]})
		if next.LongestRoute != noSeat {
			t.Fatal("tie awarded")
		}
	})
}

// cutGame: seat 0 holds the award with a complete path of n0 from vertex 0; seat 1 (current) has a path of n1 from
// vertex 53, plus a road on a branch edge at seat 0's path vertex v0[cut], ready to settle there. cuts lists the
// acceptable cut positions (all give the same split lengths); the first with a free branch edge is used.
func cutGame(t *testing.T, n0, n1 int, cuts ...int) (State, int) {
	t.Helper()
	s := mainState(t, 3)
	e0, v0 := path(t, 0, n0)
	e1, _ := path(t, 53, n1)
	disjoint(t, e0, e1)
	cut, branch := -1, -1
	for _, c := range cuts {
		if b := thirdEdge(v0[c], e0[c-1], e0[c]); b >= 0 && !slices.Contains(e1, b) {
			cut, branch = c, b
			break
		}
	}
	if cut < 0 {
		t.Fatalf("no cut position in %v has a free branch", cuts)
	}
	roads(&s, 0, e0...)
	roads(&s, 1, e1...)
	roads(&s, 1, branch)
	s.LongestRoute = 0
	s.CurrentSeat, s.Turn = 1, 1
	give(&s, 1, hand(1, 1, 1, 1, 0))
	return s, v0[cut]
}

// TestLongestRouteCut: a settlement cuts the holder's route; the holder keeps it while ≥5 and not exceeded,
// otherwise it goes to a unique longest ≥5 or back to the supply (GAME-RULES §9).
func TestLongestRouteCut(t *testing.T) {
	cases := []struct {
		name       string
		n0, n1     int
		cuts       []int
		wantHolder int
		wantLen0   int
	}{
		{"holder cut below 5, other has 5", 7, 5, []int{3, 4}, 1, 4},
		{"holder cut below 5, nobody else", 7, 3, []int{3, 4}, noSeat, 4},
		{"holder still 5 after cut, tie with other: keeps", 7, 5, []int{2, 5}, 0, 5},
		{"holder still longest after cut", 8, 5, []int{2, 6}, 0, 6},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, v := cutGame(t, c.n0, c.n1, c.cuts...)
			next, _ := mustApply(t, s, Action{Type: ActBuildSettlement, Seat: 1, Vertex: v})
			if next.Players[0].RouteLength != c.wantLen0 {
				t.Fatalf("holder route %d, want %d", next.Players[0].RouteLength, c.wantLen0)
			}
			if next.LongestRoute != c.wantHolder {
				t.Fatalf("award holder %d, want %d", next.LongestRoute, c.wantHolder)
			}
		})
	}
}

// TestLongestRouteTieAfterCut: when the cut leaves two others tied for longest, the award returns to the supply
// (GAME-RULES §9).
func TestLongestRouteTieAfterCut(t *testing.T) {
	s, v := cutGame(t, 7, 5, 3, 4)
	e2 := freePath(t, s, 5)
	roads(&s, 2, e2...)
	if s.routeLength(2) != 5 {
		t.Fatalf("seat 2 route %d", s.routeLength(2))
	}
	next, evs := mustApply(t, s, Action{Type: ActBuildSettlement, Seat: 1, Vertex: v})
	if next.LongestRoute != noSeat {
		t.Fatalf("holder %d, want none", next.LongestRoute)
	}
	if ev := oneEvent(t, evs, EvLongestRouteChanged); ev.Seat != nil {
		t.Fatalf("event %s", toJSON(t, ev))
	}
}

// TestLargestArmy: 3 knights takes it, a tie does not, more knights take it over; it never returns
// (GAME-RULES §9).
func TestLargestArmy(t *testing.T) {
	cases := []struct {
		name          string
		before, other int // knights before the play, the holder's (seat 1) knights or -1 for no holder
		wantHolder    int
	}{
		{"third knight takes it", 2, -1, 0},
		{"second knight does not", 1, -1, noSeat},
		{"tie with holder does not", 2, 3, 1},
		{"more than holder takes it", 3, 3, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := mainState(t, 3)
			withCards(&s, 0, Knight)
			s.Players[0].Knights = c.before
			if c.other >= 0 {
				s.Players[1].Knights, s.LargestArmy = c.other, 1
			}
			next, evs := mustApply(t, s, act(0, ActPlayKnight))
			if next.LargestArmy != c.wantHolder {
				t.Fatalf("holder %d, want %d", next.LargestArmy, c.wantHolder)
			}
			if changed := len(findEvents(evs, EvLargestArmyChanged)) == 1; changed != (c.wantHolder == 0) {
				t.Fatalf("events %s", toJSON(t, evs))
			}
		})
	}
}

// freePath finds a simple path of n edges whose vertices touch no road or building yet.
func freePath(t *testing.T, s State, n int) []int {
	t.Helper()
	untouched := func(v int) bool {
		return s.Buildings[v].Kind == "" &&
			!slices.ContainsFunc(isle.Vertices[v].Edges, func(e int) bool { return s.Roads[e] != noSeat })
	}
	for v := NumVertices - 1; v >= 0; v-- {
		if e, vs := path(t, v, n); !slices.ContainsFunc(vs, func(x int) bool { return !untouched(x) }) {
			return e
		}
	}
	t.Fatal("no free path")
	return nil
}

// freeVertices finds k vertices touching no road or building, pairwise non-adjacent.
func freeVertices(t *testing.T, s State, k int) []int {
	t.Helper()
	var out []int
	for v := 0; v < NumVertices && len(out) < k; v++ {
		if s.settlementSpotFree(v) &&
			!slices.ContainsFunc(isle.Vertices[v].Edges, func(e int) bool { return s.Roads[e] != noSeat }) {
			s.Buildings[v] = Building{Seat: 0, Kind: Settlement}
			out = append(out, v)
		}
	}
	if len(out) < k {
		t.Fatal("not enough free vertices")
	}
	return out
}
