package bot

import (
	"slices"

	"github.com/superfive666/catan-island/backend/internal/game"
)

// noSeat marks an empty vertex or edge in a table.
const noSeat = -1

// tables is the fixed island topology plus the port slot of each vertex. It is immutable after package init.
type tables struct {
	game.Island
	vertexPort [game.NumVertices]int // port slot on the vertex, or -1
}

// isle is the one island every game is played on (GAME-RULES §2.1).
var isle = mustTables()

func mustTables() tables {
	is, err := game.LoadIsland()
	if err != nil {
		panic(err) // the embedded file is a build input checked by the game package's tests
	}
	t := tables{Island: is}
	for v := range t.vertexPort {
		t.vertexPort[v] = -1
	}
	for _, p := range is.PortSlots {
		for _, v := range is.Edges[p.Edge].Vertices {
			t.vertexPort[v] = p.ID
		}
	}
	return t
}

// terrainResource is the fixed terrain → resource mapping of GAME-RULES §2.2; the desert maps to nothing.
var terrainResource = map[game.Terrain]game.Resource{
	game.Hills: game.Brick, game.Forest: game.Lumber, game.Pasture: game.Wool, game.Fields: game.Grain,
	game.Mountains: game.Ore,
}

// resIndex is r's position in the canonical resource order, or -1.
func resIndex(r game.Resource) int {
	return slices.Index(game.Resources[:], r)
}

// pips is the number of the 36 dice outcomes that roll token (0 for the desert's token 0).
func pips(token int) int {
	if token == 0 {
		return 0
	}
	return 6 - max(token-7, 7-token)
}

// table is one seat's view indexed for lookups. Everything in it comes from the view, so the bot can only use
// what that seat may see (GAME-RULES §11).
type table struct {
	view   game.View
	seat   int
	me     game.PlayerView
	hand   game.Hand
	owner  [game.NumVertices]int
	kind   [game.NumVertices]game.BuildingKind
	road   [game.NumEdges]int
	income game.Hand // own expected production in pips per resource, cities counting twice
}

func newTable(view game.View, seat int) *table {
	t := &table{view: view, seat: seat}
	if seat >= 0 && seat < len(view.Players) {
		t.me = view.Players[seat]
	}
	if t.me.Resources != nil {
		t.hand = *t.me.Resources
	}
	for i := range t.owner {
		t.owner[i] = noSeat
	}
	for i := range t.road {
		t.road[i] = noSeat
	}
	for _, b := range view.Board.Buildings {
		t.owner[b.Vertex], t.kind[b.Vertex] = b.Seat, b.Kind
	}
	for _, r := range view.Board.Roads {
		t.road[r.Edge] = r.Seat
	}
	for v := range game.NumVertices {
		if t.owner[v] == seat {
			t.income = t.income.Plus(scale(t.production(v), weight(t.kind[v])))
		}
	}
	return t
}

// weight is how many cards a building earns per production.
func weight(k game.BuildingKind) int {
	if k == game.City {
		return 2
	}
	return 1
}

func scale(h game.Hand, n int) game.Hand {
	for i := range h {
		h[i] *= n
	}
	return h
}

// production is the pips per resource of the hexes touching v, ignoring the robber.
func (t *table) production(v int) game.Hand {
	var h game.Hand
	for _, hex := range isle.Vertices[v].Hexes {
		if r, ok := terrainResource[t.view.Board.Terrain[hex]]; ok {
			h[resIndex(r)] += pips(t.view.Board.Tokens[hex])
		}
	}
	return h
}

// settleable reports whether v is empty and passes the distance rule (GAME-RULES §7).
func (t *table) settleable(v int) bool {
	if t.kind[v] != "" {
		return false
	}
	for _, u := range isle.Vertices[v].Vertices {
		if t.kind[u] != "" {
			return false
		}
	}
	return true
}

// spotScore rates v as a settlement site: production first, then resources the seat does not yet produce, then a
// port that fits its production.
func (t *table) spotScore(v int) int {
	prod := t.production(v)
	score := 0
	for i, p := range prod {
		score += 3 * p
		if p > 0 && t.income[i] == 0 {
			score += 4
		}
	}
	if slot := isle.vertexPort[v]; slot >= 0 {
		port := t.view.Board.Ports[slot]
		if port == game.GenericPort {
			score += 2
		} else if i := resIndex(game.Resource(port)); i >= 0 && t.income[i]+prod[i] >= 4 {
			score += 3
		}
	}
	return score
}

// cityScore rates upgrading the own settlement on v: its total production.
func (t *table) cityScore(v int) int {
	return t.production(v).Total()
}

// touchesOwnRoad reports whether one of the seat's roads ends at v.
func (t *table) touchesOwnRoad(v int) bool {
	return slices.ContainsFunc(isle.Vertices[v].Edges, func(e int) bool { return t.road[e] == t.seat })
}

// spots lists the vertices the seat could build a settlement on now, resources aside (GAME-RULES §7).
func (t *table) spots() []int {
	var out []int
	for v := range game.NumVertices {
		if t.settleable(v) && t.touchesOwnRoad(v) {
			out = append(out, v)
		}
	}
	return out
}

// roadEdges lists the empty edges the seat could build a road on now, resources aside (GAME-RULES §7).
func (t *table) roadEdges() []int {
	var out []int
	for e := range game.NumEdges {
		if t.road[e] != noSeat {
			continue
		}
		for _, v := range isle.Edges[e].Vertices {
			if t.owner[v] == t.seat || (t.owner[v] == noSeat && t.touchesOwnRoad(v)) {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// roadScore rates a road on e by the settlement sites it opens: a site at its far end counts double, a site one
// edge further counts once. Ends the seat already holds or an opponent blocks lead nowhere new.
func (t *table) roadScore(e int) int {
	best := 0
	for _, w := range isle.Edges[e].Vertices {
		if t.kind[w] != "" {
			continue
		}
		if t.settleable(w) {
			best = max(best, 2*t.spotScore(w))
		}
		for _, u := range isle.Vertices[w].Vertices {
			if t.settleable(u) {
				best = max(best, t.spotScore(u))
			}
		}
	}
	return best
}

// hexIncome is what seat earns from hex in pips, cities counting twice.
func (t *table) hexIncome(hex, seat int) int {
	n := 0
	for _, v := range isle.Hexes[hex].Vertices {
		if t.owner[v] == seat {
			n += pips(t.view.Board.Tokens[hex]) * weight(t.kind[v])
		}
	}
	return n
}

// best returns the candidate with the highest score, the earliest on ties, and that score. ok is false when there
// are no candidates.
func best(cands []int, score func(int) int) (pick, top int, ok bool) {
	for _, c := range cands {
		if s := score(c); !ok || s > top {
			pick, top, ok = c, s, true
		}
	}
	return pick, top, ok
}
