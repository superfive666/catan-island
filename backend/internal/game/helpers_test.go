package game

import (
	"encoding/json"
	"slices"
	"testing"
)

// prng is a splitmix64 generator: deterministic test randomness, so the engine package never imports math/rand.
type prng struct{ x uint64 }

func (r *prng) next() uint64 {
	r.x += 0x9e3779b97f4a7c15
	z := r.x
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *prng) intn(n int) int { return int(r.next() % uint64(n)) }

func shuffle[T any](r *prng, xs []T) {
	for i := len(xs) - 1; i > 0; i-- {
		j := r.intn(i + 1)
		xs[i], xs[j] = xs[j], xs[i]
	}
}

// randomLayout draws a valid layout the way the server does (GAME-RULES §2.2): shuffled terrain, tokens re-shuffled
// until the red rule holds, ports shuffled independently.
func randomLayout(seed uint64) BoardLayout {
	r := &prng{x: seed}
	terrain := []Terrain{Desert}
	for _, t := range []Terrain{Forest, Pasture, Fields} {
		terrain = append(terrain, t, t, t, t)
	}
	for _, t := range []Terrain{Hills, Mountains} {
		terrain = append(terrain, t, t, t)
	}
	shuffle(r, terrain)
	ports := []PortType{GenericPort, GenericPort, GenericPort, GenericPort, "brick", "lumber", "wool", "grain", "ore"}
	shuffle(r, ports)
	var l BoardLayout
	copy(l.Terrain[:], terrain)
	copy(l.Port[:], ports)
	for {
		tokens := slices.Clone(tokenSet)
		shuffle(r, tokens)
		k := 0
		for h := range NumHexes {
			l.Token[h] = 0
			if l.Terrain[h] != Desert {
				l.Token[h] = tokens[k]
				k++
			}
		}
		if validateLayout(l) == nil {
			return l
		}
	}
}

// testDeck is the 25-card deck in a fixed order: knights first.
func testDeck() []DevCard {
	var d []DevCard
	for _, c := range []DevCard{Knight, VictoryPoint, RoadBuilding, Invention, MonopolyCard} {
		for range deckCounts[c] {
			d = append(d, c)
		}
	}
	return d
}

func testInit(n int, seed uint64) Init {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	return Init{Config: Config{Players: n, MaxRounds: 60}, TurnOrder: order, Layout: randomLayout(seed),
		DevDeck: testDeck()}
}

// newTestGame starts an n-player game, turn order 0..n-1, on layout seed 1.
func newTestGame(t testing.TB, n int) State {
	t.Helper()
	in := testInit(n, 1)
	s, err := NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// mainState is an n-player game whose setup was skipped: seat 0's turn 1 in phase main, nothing on the island.
// Tests place pieces and hand out cards with the helpers below, which keep supply and pieces consistent.
func mainState(t testing.TB, n int) State {
	t.Helper()
	s := newTestGame(t, n)
	s.Phase, s.Round, s.Turn, s.CurrentSeat = PhaseMain, 1, 0, 0
	s.SetupStep = 2 * n
	return s
}

// settle puts seat's building of kind on v, taking the piece from seat.
func settle(s *State, seat, v int, kind BuildingKind) {
	s.Buildings[v] = Building{Seat: seat, Kind: kind}
	if kind == City {
		s.Players[seat].CitiesLeft--
	} else {
		s.Players[seat].SettlementsLeft--
	}
	s.Players[seat].RouteLength = s.routeLength(seat)
}

// roads puts seat's roads on edges and refreshes route lengths.
func roads(s *State, seat int, edges ...int) {
	for _, e := range edges {
		s.Roads[e] = seat
		s.Players[seat].RoadsLeft--
	}
	for i := range s.Players {
		s.Players[i].RouteLength = s.routeLength(i)
	}
}

// give moves h from the supply into seat's hand.
func give(s *State, seat int, h Hand) {
	s.Supply = s.Supply.Minus(h)
	s.Players[seat].Hand = s.Players[seat].Hand.Plus(h)
}

// hand builds a Hand from brick, lumber, wool, grain, ore counts.
func hand(b, l, w, g, o int) Hand { return Hand{b, l, w, g, o} }

// path finds a simple path of n edges starting at vertex v (first found in id order) and returns its edges and
// vertices (n+1 of them).
func path(t testing.TB, v, n int) ([]int, []int) {
	t.Helper()
	edges, verts := []int{}, []int{v}
	var walk func(v int) bool
	walk = func(v int) bool {
		if len(edges) == n {
			return true
		}
		for _, e := range isle.Vertices[v].Edges {
			w := isle.otherEnd(e, v)
			if slices.Contains(verts, w) {
				continue
			}
			edges, verts = append(edges, e), append(verts, w)
			if walk(w) {
				return true
			}
			edges, verts = edges[:len(edges)-1], verts[:len(verts)-1]
		}
		return false
	}
	if !walk(v) {
		t.Fatalf("no simple path of %d edges from vertex %d", n, v)
	}
	return edges, verts
}

// hexOf returns a hex with the given terrain in s's layout.
func hexOf(t testing.TB, s State, terrain Terrain) int {
	t.Helper()
	i := slices.Index(s.Layout.Terrain[:], terrain)
	if i < 0 {
		t.Fatalf("no %s hex", terrain)
	}
	return i
}

func act(seat int, typ ActionType) Action { return Action{Type: typ, Seat: seat} }

func rollAct(seat, a, b int) Action { return Action{Type: ActRoll, Seat: seat, Dice: [2]int{a, b}} }

// mustApply applies a, failing the test on error, and asserts that the input state was not mutated and that the
// version moved by one (GAME-RULES §13).
func mustApply(t testing.TB, s State, a Action) (State, []Event) {
	t.Helper()
	before := toJSON(t, s)
	next, evs, err := Apply(s, a)
	if err != nil {
		t.Fatalf("Apply(%+v): %v", a, err)
	}
	if toJSON(t, s) != before {
		t.Fatalf("Apply mutated its input state")
	}
	if next.Version != s.Version+1 {
		t.Errorf("version %d -> %d, want +1", s.Version, next.Version)
	}
	return next, evs
}

// mustFail applies a, expects rule code want, and asserts the state is unchanged with no events (GAME-RULES §14).
func mustFail(t testing.TB, s State, a Action, want Code) {
	t.Helper()
	before := toJSON(t, s)
	got, evs, err := Apply(s, a)
	if code := ErrorCode(err); code != want {
		t.Fatalf("Apply(%+v) error = %v, want %s", a, err, want)
	}
	if len(evs) != 0 {
		t.Errorf("events on error: %s", toJSON(t, evs))
	}
	if toJSON(t, got) != before || toJSON(t, s) != before {
		t.Errorf("state changed on error")
	}
}

func toJSON(t testing.TB, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func findEvents(evs []Event, typ string) []Event {
	var out []Event
	for _, ev := range evs {
		if ev.Type == typ {
			out = append(out, ev)
		}
	}
	return out
}

func oneEvent(t testing.TB, evs []Event, typ string) Event {
	t.Helper()
	got := findEvents(evs, typ)
	if len(got) != 1 {
		t.Fatalf("want exactly one %s event, got %d in %s", typ, len(got), toJSON(t, evs))
	}
	return got[0]
}

func assertPhase(t testing.TB, s State, want Phase) {
	t.Helper()
	if s.Phase != want {
		t.Fatalf("phase = %s, want %s", s.Phase, want)
	}
}

func assertHand(t testing.TB, s State, seat int, want Hand) {
	t.Helper()
	if got := s.Players[seat].Hand; got != want {
		t.Fatalf("seat %d hand = %v, want %v", seat, got, want)
	}
}

// assertConserved checks that every resource's cards in hands plus the supply total 19 (GAME-RULES §2.3).
func assertConserved(t testing.TB, s State) {
	t.Helper()
	total := s.Supply
	for _, p := range s.Players {
		total = total.Plus(p.Hand)
	}
	if total != (Hand{supplyEach, supplyEach, supplyEach, supplyEach, supplyEach}) {
		t.Fatalf("cards not conserved: %v", total)
	}
}

func legal(s State, seat int, typ ActionType) (LegalAction, bool) {
	for _, la := range LegalActions(s, seat) {
		if la.Type == typ {
			return la, true
		}
	}
	return LegalAction{}, false
}

// failCase is one table row: applying a to s must fail with want and change nothing.
type failCase struct {
	name string
	s    State
	a    Action
	want Code
}

func runFails(t *testing.T, cases []failCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { mustFail(t, c.s, c.a, c.want) })
	}
}
