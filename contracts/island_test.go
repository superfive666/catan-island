package contracts

// island.json is generated, not hand-edited: TestIslandGolden derives every table from the hex geometry below and
// the rule constants in islandRules (docs/GAME-RULES.md §2), then compares the result with the committed file.
// After changing the generator run, in contracts/:
//
//	go test -run TestIslandGolden -update
//
// and then `make contracts-sync` at the repo root. TestIslandInvariants re-checks the committed file on its own
// terms (counts, symmetry, port spacing, rule constants), independently of the generator.

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"slices"
	"sort"
	"testing"
)

var update = flag.Bool("update", false, "rewrite island.json from the generator")

const islandFile = "island.json"

// Geometry. Hexes are pointy-top with axial coordinates (q, r), |q|, |r|, |q+r| ≤ 2. Positions use an integer
// lattice: x in units of (√3/2)·size, y in units of size/2, so a hex centre is (2q+r, 3r) and every corner and
// doubled edge midpoint is an integer point. y grows downwards (screen order).
const islandRadius = 2

// Corners of a hex, clockwise from the top: N, NE, SE, S, SW, NW. Side k joins corner k and corner k+1, so side 0
// is the N–NE side and side 5 the NW–N side.
var (
	cornerDX = [6]int{0, 1, 1, 0, -1, -1}
	cornerDY = [6]int{-2, -1, 1, 2, 1, -1}
)

// portPerimeterIndexes picks the 9 port slots among the 30 coastal edges, counted clockwise from north. Gaps of 3 or
// 4 edges spread them evenly and keep any two slots from sharing a vertex. The positions are ours (GAME-RULES §2.1).
var portPerimeterIndexes = []int{0, 3, 7, 10, 13, 17, 20, 23, 27}

type point struct{ X, Y int }

type islandHex struct {
	ID       int    `json:"id"`
	Q        int    `json:"q"`
	R        int    `json:"r"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Vertices [6]int `json:"vertices"`
	Edges    [6]int `json:"edges"`
}

type islandVertex struct {
	ID       int   `json:"id"`
	X        int   `json:"x"`
	Y        int   `json:"y"`
	Vertices []int `json:"vertices"`
	Edges    []int `json:"edges"`
	Hexes    []int `json:"hexes"`
}

type islandEdge struct {
	ID       int    `json:"id"`
	Vertices [2]int `json:"vertices"`
	Hexes    []int  `json:"hexes"`
	Coastal  bool   `json:"coastal"`
}

type portSlot struct {
	ID   int `json:"id"`
	Edge int `json:"edge"`
	Hex  int `json:"hex"`
	Side int `json:"side"`
}

type terrainSpec struct {
	Terrain  string `json:"terrain"`
	Resource string `json:"resource,omitempty"`
	Count    int    `json:"count"`
}

type portSpec struct {
	Type  string `json:"type"`
	Rate  int    `json:"rate"`
	Count int    `json:"count"`
}

type cardSpec struct {
	Card  string `json:"card"`
	Count int    `json:"count"`
}

type intRange struct {
	Min     int `json:"min"`
	Max     int `json:"max"`
	Default int `json:"default,omitempty"`
}

type pieceCounts struct {
	Roads       int `json:"roads"`
	Settlements int `json:"settlements"`
	Cities      int `json:"cities"`
}

// rules holds the constants of docs/GAME-RULES.md §1, §2.2, §2.3, §5, §6, §7, §8, §9 and §10.
type rules struct {
	Players           intRange                  `json:"players"`
	MaxRounds         intRange                  `json:"max_rounds"`
	VictoryPoints     int                       `json:"victory_points"`
	Resources         []string                  `json:"resources"`
	Terrains          []terrainSpec             `json:"terrains"`
	NumberTokens      []int                     `json:"number_tokens"`
	RedNumbers        []int                     `json:"red_numbers"`
	Ports             []portSpec                `json:"ports"`
	DefaultTradeRate  int                       `json:"default_trade_rate"`
	SupplyPerResource int                       `json:"supply_per_resource"`
	Pieces            pieceCounts               `json:"pieces"`
	DevelopmentDeck   []cardSpec                `json:"development_deck"`
	Costs             map[string]map[string]int `json:"costs"`
	DiscardAbove      int                       `json:"discard_above"`
	LongestRouteMin   int                       `json:"longest_route_min"`
	LargestArmyMin    int                       `json:"largest_army_min"`
	AwardVP           int                       `json:"award_vp"`
	ProposalsPerTurn  int                       `json:"proposals_per_turn"`
	ResponsesPerOffer int                       `json:"responses_per_offer"`
}

var islandRules = rules{
	Players:       intRange{Min: 3, Max: 4},
	MaxRounds:     intRange{Min: 20, Max: 100, Default: 60},
	VictoryPoints: 10,
	Resources:     []string{"brick", "lumber", "wool", "grain", "ore"},
	Terrains: []terrainSpec{
		{"hills", "brick", 3}, {"forest", "lumber", 4}, {"pasture", "wool", 4}, {"fields", "grain", 4},
		{"mountains", "ore", 3}, {"desert", "", 1},
	},
	NumberTokens: []int{2, 3, 3, 4, 4, 5, 5, 6, 6, 8, 8, 9, 9, 10, 10, 11, 11, 12},
	RedNumbers:   []int{6, 8},
	Ports: []portSpec{
		{"generic", 3, 4}, {"brick", 2, 1}, {"lumber", 2, 1}, {"wool", 2, 1}, {"grain", 2, 1}, {"ore", 2, 1},
	},
	DefaultTradeRate:  4,
	SupplyPerResource: 19,
	Pieces:            pieceCounts{Roads: 15, Settlements: 5, Cities: 4},
	DevelopmentDeck: []cardSpec{
		{"knight", 14}, {"victory_point", 5}, {"road_building", 2}, {"invention", 2}, {"monopoly", 2},
	},
	Costs: map[string]map[string]int{
		"road":             {"brick": 1, "lumber": 1},
		"settlement":       {"brick": 1, "lumber": 1, "wool": 1, "grain": 1},
		"city":             {"grain": 2, "ore": 3},
		"development_card": {"wool": 1, "grain": 1, "ore": 1},
	},
	DiscardAbove:      7,
	LongestRouteMin:   5,
	LargestArmyMin:    3,
	AwardVP:           2,
	ProposalsPerTurn:  5,
	ResponsesPerOffer: 3,
}

// island mirrors island.json.
type island struct {
	Version   int            `json:"version"`
	Source    string         `json:"source"`
	Geometry  string         `json:"geometry"`
	Rules     rules          `json:"rules"`
	Hexes     []islandHex    `json:"hexes"`
	Vertices  []islandVertex `json:"vertices"`
	Edges     []islandEdge   `json:"edges"`
	PortSlots []portSlot     `json:"port_slots"`
}

const (
	islandSource   = "Generated by contracts/island_test.go (go test -run TestIslandGolden -update). Do not edit."
	islandGeometry = "Pointy-top hexes, axial (q, r) with |q|,|r|,|q+r| <= 2. Integer positions: x in units of " +
		"sqrt(3)/2*size, y in units of size/2 (down is +y); a hex centre is (2q+r, 3r). Hex ids are row-major " +
		"(r ascending, then q). Vertex ids sort by (y, x); edge ids by their midpoint (y, x). A hex lists its " +
		"corners N, NE, SE, S, SW, NW and its sides N-NE, NE-SE, SE-S, S-SW, SW-NW, NW-N. Port slots run clockwise " +
		"from north; side indexes the hex's sides."
)

// generateIsland derives the whole island from the geometry and islandRules.
func generateIsland() island {
	var hexes []islandHex
	for r := -islandRadius; r <= islandRadius; r++ {
		for q := -islandRadius; q <= islandRadius; q++ {
			if abs(q+r) <= islandRadius {
				hexes = append(hexes, islandHex{ID: len(hexes), Q: q, R: r, X: 2*q + r, Y: 3 * r})
			}
		}
	}
	vertexIDs := idsByPosition(hexCorners(hexes))
	edgeIDs := idsByPosition(hexSideMidpoints(hexes))
	vertices := make([]islandVertex, len(vertexIDs))
	edges := make([]islandEdge, len(edgeIDs))
	for p, id := range vertexIDs {
		vertices[id] = islandVertex{ID: id, X: p.X, Y: p.Y}
	}
	for i := range hexes {
		h := &hexes[i]
		for k := range 6 {
			a, b := corner(*h, k), corner(*h, (k+1)%6)
			va, vb := vertexIDs[a], vertexIDs[b]
			e := edgeIDs[point{a.X + b.X, a.Y + b.Y}]
			h.Vertices[k], h.Edges[k] = va, e
			edges[e].ID, edges[e].Vertices = e, [2]int{min(va, vb), max(va, vb)}
			edges[e].Hexes = appendUnique(edges[e].Hexes, h.ID)
			vertices[va].Hexes = appendUnique(vertices[va].Hexes, h.ID)
		}
	}
	for _, e := range edges {
		a, b := e.Vertices[0], e.Vertices[1]
		vertices[a].Vertices = appendUnique(vertices[a].Vertices, b)
		vertices[b].Vertices = appendUnique(vertices[b].Vertices, a)
		vertices[a].Edges = appendUnique(vertices[a].Edges, e.ID)
		vertices[b].Edges = appendUnique(vertices[b].Edges, e.ID)
	}
	for i := range edges {
		edges[i].Coastal = len(edges[i].Hexes) == 1
	}
	for i := range vertices {
		sort.Ints(vertices[i].Vertices)
		sort.Ints(vertices[i].Edges)
		sort.Ints(vertices[i].Hexes)
	}
	return island{Version: 1, Source: islandSource, Geometry: islandGeometry, Rules: islandRules, Hexes: hexes,
		Vertices: vertices, Edges: edges, PortSlots: portSlots(hexes, vertices, edges)}
}

func corner(h islandHex, k int) point {
	return point{h.X + cornerDX[k], h.Y + cornerDY[k]}
}

func hexCorners(hexes []islandHex) []point {
	var out []point
	for _, h := range hexes {
		for k := range 6 {
			out = append(out, corner(h, k))
		}
	}
	return out
}

// hexSideMidpoints returns each side's doubled midpoint (an integer point).
func hexSideMidpoints(hexes []islandHex) []point {
	var out []point
	for _, h := range hexes {
		for k := range 6 {
			a, b := corner(h, k), corner(h, (k+1)%6)
			out = append(out, point{a.X + b.X, a.Y + b.Y})
		}
	}
	return out
}

// idsByPosition numbers the distinct points top to bottom, then left to right.
func idsByPosition(points []point) map[point]int {
	uniq := map[point]bool{}
	for _, p := range points {
		uniq[p] = true
	}
	sorted := make([]point, 0, len(uniq))
	for p := range uniq {
		sorted = append(sorted, p)
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Y != sorted[j].Y {
			return sorted[i].Y < sorted[j].Y
		}
		return sorted[i].X < sorted[j].X
	})
	ids := make(map[point]int, len(sorted))
	for i, p := range sorted {
		ids[p] = i
	}
	return ids
}

// portSlots orders the coastal edges clockwise from north and takes portPerimeterIndexes of them.
func portSlots(hexes []islandHex, vertices []islandVertex, edges []islandEdge) []portSlot {
	var coastal []islandEdge
	for _, e := range edges {
		if e.Coastal {
			coastal = append(coastal, e)
		}
	}
	bearing := func(e islandEdge) float64 {
		a, b := vertices[e.Vertices[0]], vertices[e.Vertices[1]]
		x := float64(a.X+b.X) * math.Sqrt(3) / 2
		y := float64(a.Y+b.Y) / 2
		t := math.Atan2(x, -y) // clockwise from north
		if t < 0 {
			t += 2 * math.Pi
		}
		return t
	}
	sort.Slice(coastal, func(i, j int) bool { return bearing(coastal[i]) < bearing(coastal[j]) })
	slots := make([]portSlot, 0, len(portPerimeterIndexes))
	for i, idx := range portPerimeterIndexes {
		e := coastal[idx]
		h := hexes[e.Hexes[0]]
		slots = append(slots, portSlot{ID: i, Edge: e.ID, Hex: h.ID, Side: slices.Index(h.Edges[:], e.ID)})
	}
	return slots
}

func appendUnique(s []int, v int) []int {
	if slices.Contains(s, v) {
		return s
	}
	return append(s, v)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// encodeIsland writes island.json: small fields indented, one table row per line so diffs stay readable.
func encodeIsland(is island) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("{\n")
	fmt.Fprintf(&buf, "  \"version\": %d,\n", is.Version)
	for _, kv := range [][2]string{{"source", is.Source}, {"geometry", is.Geometry}} {
		var s bytes.Buffer
		enc := json.NewEncoder(&s)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(kv[1]); err != nil {
			return nil, err
		}
		fmt.Fprintf(&buf, "  %q: %s,\n", kv[0], bytes.TrimSpace(s.Bytes()))
	}
	r, err := json.MarshalIndent(is.Rules, "  ", "  ")
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(&buf, "  \"rules\": %s,\n", r)
	tables := []struct {
		name string
		rows any
	}{{"hexes", is.Hexes}, {"vertices", is.Vertices}, {"edges", is.Edges}, {"port_slots", is.PortSlots}}
	for i, t := range tables {
		if err := writeTable(&buf, t.name, t.rows, i == len(tables)-1); err != nil {
			return nil, err
		}
	}
	buf.WriteString("}\n")
	return buf.Bytes(), nil
}

func writeTable(buf *bytes.Buffer, name string, rows any, last bool) error {
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return err
	}
	fmt.Fprintf(buf, "  %q: [\n", name)
	for i, it := range items {
		sep := ","
		if i == len(items)-1 {
			sep = ""
		}
		fmt.Fprintf(buf, "    %s%s\n", it, sep)
	}
	if last {
		buf.WriteString("  ]\n")
	} else {
		buf.WriteString("  ],\n")
	}
	return nil
}

func TestIslandGolden(t *testing.T) {
	want, err := encodeIsland(generateIsland())
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(islandFile, want, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(islandFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("island.json differs from its generator; run `go test -run TestIslandGolden -update` in contracts/")
	}
}

func loadIsland(t *testing.T) island {
	t.Helper()
	raw, err := os.ReadFile(islandFile)
	if err != nil {
		t.Fatal(err)
	}
	var is island
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&is); err != nil {
		t.Fatalf("parse island.json: %v", err)
	}
	return is
}

// TestIslandInvariants checks the committed topology against GAME-RULES §2.1 without trusting the generator.
func TestIslandInvariants(t *testing.T) {
	is := loadIsland(t)
	if len(is.Hexes) != 19 || len(is.Vertices) != 54 || len(is.Edges) != 72 || len(is.PortSlots) != 9 {
		t.Fatalf("counts: %d hexes, %d vertices, %d edges, %d port slots; want 19, 54, 72, 9",
			len(is.Hexes), len(is.Vertices), len(is.Edges), len(is.PortSlots))
	}
	checkHexes(t, is)
	checkVertices(t, is)
	checkEdges(t, is)
	checkPortSlots(t, is)
}

func checkHexes(t *testing.T, is island) {
	t.Helper()
	rowLens := map[int]int{}
	for i, h := range is.Hexes {
		if h.ID != i {
			t.Errorf("hex %d has id %d", i, h.ID)
		}
		if abs(h.Q) > 2 || abs(h.R) > 2 || abs(h.Q+h.R) > 2 {
			t.Errorf("hex %d: (%d,%d) outside the island", i, h.Q, h.R)
		}
		if i > 0 {
			p := is.Hexes[i-1]
			if p.R > h.R || (p.R == h.R && p.Q >= h.Q) {
				t.Errorf("hex %d: not row-major after hex %d", i, i-1)
			}
		}
		rowLens[h.R]++
		for k := range 6 {
			v, e := h.Vertices[k], h.Edges[k]
			if !slices.Contains(is.Vertices[v].Hexes, h.ID) {
				t.Errorf("hex %d corner %d: vertex %d does not list the hex", i, k, v)
			}
			want := [2]int{min(v, h.Vertices[(k+1)%6]), max(v, h.Vertices[(k+1)%6])}
			if is.Edges[e].Vertices != want {
				t.Errorf("hex %d side %d: edge %d joins %v, want %v", i, k, e, is.Edges[e].Vertices, want)
			}
		}
	}
	for r, n := range map[int]int{-2: 3, -1: 4, 0: 5, 1: 4, 2: 3} {
		if rowLens[r] != n {
			t.Errorf("row r=%d has %d hexes, want %d", r, rowLens[r], n)
		}
	}
}

func checkVertices(t *testing.T, is island) {
	t.Helper()
	for i, v := range is.Vertices {
		if v.ID != i {
			t.Errorf("vertex %d has id %d", i, v.ID)
		}
		if n := len(v.Vertices); n < 2 || n > 3 || len(v.Edges) != n {
			t.Errorf("vertex %d: %d neighbours, %d edges", i, n, len(v.Edges))
		}
		if len(v.Hexes) < 1 || len(v.Hexes) > 3 {
			t.Errorf("vertex %d touches %d hexes", i, len(v.Hexes))
		}
		for _, w := range v.Vertices {
			if !slices.Contains(is.Vertices[w].Vertices, i) {
				t.Errorf("adjacency %d-%d is not symmetric", i, w)
			}
		}
		for _, e := range v.Edges {
			if !slices.Contains(is.Edges[e].Vertices[:], i) {
				t.Errorf("vertex %d lists edge %d, which does not touch it", i, e)
			}
		}
		for _, h := range v.Hexes {
			if !slices.Contains(is.Hexes[h].Vertices[:], i) {
				t.Errorf("vertex %d lists hex %d, which does not have it", i, h)
			}
		}
	}
}

func checkEdges(t *testing.T, is island) {
	t.Helper()
	coastal := 0
	for i, e := range is.Edges {
		if e.ID != i {
			t.Errorf("edge %d has id %d", i, e.ID)
		}
		a, b := e.Vertices[0], e.Vertices[1]
		if a >= b || !slices.Contains(is.Vertices[a].Vertices, b) {
			t.Errorf("edge %d: vertices %v are not an ordered adjacent pair", i, e.Vertices)
		}
		if n := len(e.Hexes); n < 1 || n > 2 || e.Coastal != (n == 1) {
			t.Errorf("edge %d: %d hexes, coastal=%v", i, n, e.Coastal)
		}
		for _, h := range e.Hexes {
			if !slices.Contains(is.Hexes[h].Edges[:], i) {
				t.Errorf("edge %d lists hex %d, which does not have it", i, h)
			}
		}
		if e.Coastal {
			coastal++
		}
	}
	if coastal != 30 {
		t.Errorf("%d coastal edges, want 30", coastal)
	}
}

func checkPortSlots(t *testing.T, is island) {
	t.Helper()
	seenVertex := map[int]int{}
	for i, p := range is.PortSlots {
		if p.ID != i {
			t.Errorf("port slot %d has id %d", i, p.ID)
		}
		e := is.Edges[p.Edge]
		if !e.Coastal {
			t.Errorf("port slot %d: edge %d is not coastal", i, p.Edge)
		}
		if p.Side < 0 || p.Side > 5 || is.Hexes[p.Hex].Edges[p.Side] != p.Edge || e.Hexes[0] != p.Hex {
			t.Errorf("port slot %d: hex %d side %d is not edge %d", i, p.Hex, p.Side, p.Edge)
		}
		for _, v := range e.Vertices {
			if other, dup := seenVertex[v]; dup {
				t.Errorf("vertex %d belongs to port slots %d and %d", v, other, i)
			}
			seenVertex[v] = i
		}
	}
}

// TestIslandRules pins the constants to GAME-RULES §2.2, §2.3 and §8.
func TestIslandRules(t *testing.T) {
	r := loadIsland(t).Rules
	terrains := 0
	for _, s := range r.Terrains {
		terrains += s.Count
	}
	if terrains != 19 {
		t.Errorf("terrain count %d, want 19", terrains)
	}
	nonDesert := terrains - 1
	if len(r.NumberTokens) != nonDesert {
		t.Errorf("%d number tokens for %d non-desert hexes", len(r.NumberTokens), nonDesert)
	}
	want := []int{2, 3, 3, 4, 4, 5, 5, 6, 6, 8, 8, 9, 9, 10, 10, 11, 11, 12}
	if !slices.Equal(r.NumberTokens, want) {
		t.Errorf("number tokens %v, want %v", r.NumberTokens, want)
	}
	ports := map[string]int{}
	for _, p := range r.Ports {
		ports[fmt.Sprintf("%s:%d", p.Type, p.Rate)] += p.Count
	}
	wantPorts := map[string]int{"generic:3": 4, "brick:2": 1, "lumber:2": 1, "wool:2": 1, "grain:2": 1, "ore:2": 1}
	if fmt.Sprint(ports) != fmt.Sprint(wantPorts) {
		t.Errorf("ports %v, want %v", ports, wantPorts)
	}
	deck := 0
	for _, c := range r.DevelopmentDeck {
		deck += c.Count
	}
	if deck != 25 {
		t.Errorf("development deck %d cards, want 25", deck)
	}
	if !slices.Equal(r.Resources, []string{"brick", "lumber", "wool", "grain", "ore"}) {
		t.Errorf("resource order %v", r.Resources)
	}
}
