package game

// Resource is one of the five resources, in the canonical order of GAME-RULES §2.2.
type Resource string

// Resources.
const (
	Brick  Resource = "brick"
	Lumber Resource = "lumber"
	Wool   Resource = "wool"
	Grain  Resource = "grain"
	Ore    Resource = "ore"
)

// Resources lists every resource in canonical order (used for hand listing, steal index and discards).
var Resources = [5]Resource{Brick, Lumber, Wool, Grain, Ore}

// Terrain is a land hex type; the desert produces nothing.
type Terrain string

// Terrains.
const (
	Hills     Terrain = "hills"
	Forest    Terrain = "forest"
	Pasture   Terrain = "pasture"
	Fields    Terrain = "fields"
	Mountains Terrain = "mountains"
	Desert    Terrain = "desert"
)

// PortType is "generic" (3:1) or a resource (2:1).
type PortType string

// GenericPort is the 3:1 port type.
const GenericPort PortType = "generic"

// DevCard is a development card type (GAME-RULES §8).
type DevCard string

// Development cards.
const (
	Knight       DevCard = "knight"
	VictoryPoint DevCard = "victory_point"
	RoadBuilding DevCard = "road_building"
	Invention    DevCard = "invention"
	MonopolyCard DevCard = "monopoly"
)

// Phase is the engine state machine's phase (GAME-RULES §3).
type Phase string

// Phases.
const (
	PhaseSetupSettlement Phase = "setup_settlement"
	PhaseSetupRoad       Phase = "setup_road"
	PhasePreRoll         Phase = "pre_roll"
	PhaseDiscard         Phase = "discard"
	PhaseMoveRobber      Phase = "move_robber"
	PhaseRoadBuilding    Phase = "road_building"
	PhaseMain            Phase = "main"
	PhaseGameOver        Phase = "game_over"
)

// ActionType names an action (contracts ActionType).
type ActionType string

// Action types.
const (
	ActPlaceSettlement  ActionType = "place_settlement"
	ActPlaceRoad        ActionType = "place_road"
	ActRoll             ActionType = "roll"
	ActDiscard          ActionType = "discard"
	ActMoveRobber       ActionType = "move_robber"
	ActBuildRoad        ActionType = "build_road"
	ActBuildSettlement  ActionType = "build_settlement"
	ActBuildCity        ActionType = "build_city"
	ActBuyDevCard       ActionType = "buy_dev_card"
	ActPlayKnight       ActionType = "play_knight"
	ActPlayMonopoly     ActionType = "play_monopoly"
	ActPlayRoadBuilding ActionType = "play_road_building"
	ActPlayInvention    ActionType = "play_invention"
	ActBankTrade        ActionType = "bank_trade"
	ActProposeTrade     ActionType = "propose_trade"
	ActRespondTrade     ActionType = "respond_trade"
	ActConfirmTrade     ActionType = "confirm_trade"
	ActCancelTrade      ActionType = "cancel_trade"
	ActEndTurn          ActionType = "end_turn"
)

// Counts maps resources to card counts.
type Counts map[Resource]int

// Action is one move by Seat. Dice and StealIndex are filled by the server from crypto/rand, never by clients;
// they are part of the stored action so a replay needs no randomness. TODO(freeze): settle with contracts 1.0.0.
type Action struct {
	Type       ActionType `json:"type"`
	Seat       int        `json:"seat"`
	Vertex     int        `json:"vertex,omitempty"`
	Edge       int        `json:"edge,omitempty"`
	Hex        int        `json:"hex,omitempty"`
	Victim     int        `json:"victim,omitempty"`
	StealIndex int        `json:"steal_index,omitempty"`
	Dice       [2]int     `json:"dice,omitzero"`
	Resource   Resource   `json:"resource,omitempty"`
	A          Resource   `json:"a,omitempty"`
	B          Resource   `json:"b,omitempty"`
	GiveOne    Resource   `json:"give_one,omitempty"` // bank_trade
	GetOne     Resource   `json:"get_one,omitempty"`  // bank_trade
	Give       Counts     `json:"give,omitempty"`     // propose_trade / counter
	Get        Counts     `json:"get,omitempty"`      // propose_trade / counter
	Cards      Counts     `json:"cards,omitempty"`    // discard
	Response   string     `json:"response,omitempty"` // respond_trade
	Target     int        `json:"target,omitempty"`   // confirm_trade seat
}

// Config holds the per-room settings the engine needs.
type Config struct {
	Players   int `json:"players"`    // 3 or 4
	MaxRounds int `json:"max_rounds"` // 20..100
}

// BoardLayout is the per-game island layout drawn by the server (GAME-RULES §2.2), indexed by hex id and port slot.
type BoardLayout struct {
	Terrain [NumHexes]Terrain      `json:"terrain"`
	Token   [NumHexes]int          `json:"token"`
	Port    [NumPortSlots]PortType `json:"port"`
}

// State is the full engine state. Its fields are designed with the engine (wp/backend); the skeleton only carries
// what the room layer and the bot need to compile against.
type State struct {
	Config      Config      `json:"config"`
	Layout      BoardLayout `json:"layout"`
	TurnOrder   []int       `json:"turn_order"`
	Phase       Phase       `json:"phase"`
	Round       int         `json:"round"`
	CurrentSeat int         `json:"current_seat"`
	Version     int         `json:"version"`
}

// Event describes one outcome of an action, for animation and the log. TODO(freeze): fields per event type.
type Event struct {
	Type string `json:"type"`
	Seat int    `json:"seat"`
}

// LegalAction is one action type a seat may submit now, with its legal targets (contracts LegalAction).
type LegalAction struct {
	Type     ActionType `json:"type"`
	Vertices []int      `json:"vertices,omitempty"`
	Edges    []int      `json:"edges,omitempty"`
	Seats    []int      `json:"seats,omitempty"`
	Discard  int        `json:"discard_count,omitempty"`
}

// View is one seat's view of the state (GAME-RULES §11). The room layer adds the timer before pushing it.
type View struct {
	You          int           `json:"you"`
	Phase        Phase         `json:"phase"`
	Round        int           `json:"round"`
	CurrentSeat  int           `json:"current_seat"`
	LegalActions []LegalAction `json:"legal_actions"`
}
