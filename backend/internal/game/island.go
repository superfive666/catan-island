package game

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed data/island.json
var islandJSON []byte

// Island sizes fixed by GAME-RULES §2.1.
const (
	NumHexes     = 19
	NumVertices  = 54
	NumEdges     = 72
	NumPortSlots = 9
)

// Hex is a land hex: its corners (N, NE, SE, S, SW, NW) and sides (N-NE … NW-N) as vertex and edge ids.
type Hex struct {
	ID       int    `json:"id"`
	Q        int    `json:"q"`
	R        int    `json:"r"`
	Vertices [6]int `json:"vertices"`
	Edges    [6]int `json:"edges"`
}

// Vertex is an intersection with its adjacent vertices, edges and hexes.
type Vertex struct {
	ID       int   `json:"id"`
	Vertices []int `json:"vertices"`
	Edges    []int `json:"edges"`
	Hexes    []int `json:"hexes"`
}

// Edge is a path between two vertices.
type Edge struct {
	ID       int    `json:"id"`
	Vertices [2]int `json:"vertices"`
	Hexes    []int  `json:"hexes"`
	Coastal  bool   `json:"coastal"`
}

// PortSlot is a coastal edge that carries one of the game's ports.
type PortSlot struct {
	ID   int `json:"id"`
	Edge int `json:"edge"`
	Hex  int `json:"hex"`
}

// Island is the static topology the engine looks everything up in; it never computes geometry.
type Island struct {
	Hexes     []Hex      `json:"hexes"`
	Vertices  []Vertex   `json:"vertices"`
	Edges     []Edge     `json:"edges"`
	PortSlots []PortSlot `json:"port_slots"`
}

// LoadIsland parses the embedded island.json and checks its table sizes. Rendering-only fields are ignored.
func LoadIsland() (Island, error) {
	var is Island
	if err := json.Unmarshal(islandJSON, &is); err != nil {
		return Island{}, fmt.Errorf("parse island.json: %w", err)
	}
	if len(is.Hexes) != NumHexes || len(is.Vertices) != NumVertices || len(is.Edges) != NumEdges ||
		len(is.PortSlots) != NumPortSlots {
		return Island{}, fmt.Errorf("island.json: %d hexes, %d vertices, %d edges, %d port slots",
			len(is.Hexes), len(is.Vertices), len(is.Edges), len(is.PortSlots))
	}
	return is, nil
}

// IslandJSON returns the embedded island.json for GET /api/v1/island.
func IslandJSON() []byte {
	return append([]byte(nil), islandJSON...)
}
