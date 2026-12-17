package game

import (
	"encoding/json"
	"fmt"
)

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

// index is r's position in Resources, or -1 for anything else.
func (r Resource) index() int {
	for i, x := range Resources {
		if x == r {
			return i
		}
	}
	return -1
}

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

// terrainResource is the fixed terrain → resource mapping of GAME-RULES §2.2; the desert maps to "".
var terrainResource = map[Terrain]Resource{
	Hills: Brick, Forest: Lumber, Pasture: Wool, Fields: Grain, Mountains: Ore,
}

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

// BuildingKind is what stands on a vertex; the empty kind means nothing does.
type BuildingKind string

// Building kinds.
const (
	Settlement BuildingKind = "settlement"
	City       BuildingKind = "city"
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

// Trade responses (GAME-RULES §6.2). Pending is a responder's state before their first response, never a response.
const (
	RespPending = "pending"
	RespAccept  = "accept"
	RespReject  = "reject"
	RespCounter = "counter"
)

// Counts maps resources to card counts. It is the wire form of trade sides and discards; the engine converts it
// to a Hand at the boundary and never iterates it for anything order-dependent.
type Counts map[Resource]int

// Hand holds a count per resource, indexed in canonical order. It is a value type, so states copy it for free,
// and it marshals as the contract's Hand object ({"brick": n, …}).
type Hand [5]int

// Total is the number of cards in h.
func (h Hand) Total() int {
	return h[0] + h[1] + h[2] + h[3] + h[4]
}

// Covers reports whether h holds at least o of every resource.
func (h Hand) Covers(o Hand) bool {
	for i := range h {
		if h[i] < o[i] {
			return false
		}
	}
	return true
}

// Plus returns h + o.
func (h Hand) Plus(o Hand) Hand {
	for i := range h {
		h[i] += o[i]
	}
	return h
}

// Minus returns h − o.
func (h Hand) Minus(o Hand) Hand {
	for i := range h {
		h[i] -= o[i]
	}
	return h
}

// Of returns the count of r.
func (h Hand) Of(r Resource) int {
	if i := r.index(); i >= 0 {
		return h[i]
	}
	return 0
}

// Counts returns h as wire Counts, listing only non-zero resources (nil when h is empty).
func (h Hand) Counts() Counts {
	var c Counts
	for i, n := range h {
		if n != 0 {
			if c == nil {
				c = Counts{}
			}
			c[Resources[i]] = n
		}
	}
	return c
}

// one returns a hand holding n cards of r.
func one(r Resource, n int) Hand {
	var h Hand
	h[r.index()] = n
	return h
}

// MarshalJSON writes h as {"brick": n, "lumber": n, "wool": n, "grain": n, "ore": n} in canonical order.
func (h Hand) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, `{"brick":%d,"lumber":%d,"wool":%d,"grain":%d,"ore":%d}`, h[0], h[1], h[2], h[3],
		h[4]), nil
}

// UnmarshalJSON reads the object form written by MarshalJSON.
func (h *Hand) UnmarshalJSON(b []byte) error {
	var c Counts
	if err := json.Unmarshal(b, &c); err != nil {
		return err
	}
	got, ok := handOf(c, false)
	if !ok {
		return fmt.Errorf("hand: invalid counts %s", b)
	}
	*h = got
	return nil
}

// handOf converts wire counts to a Hand. Unknown resources and negative counts fail; so does a listed zero when
// positive is set (trade sides list only resources that actually move, GAME-RULES §6.2).
func handOf(c Counts, positive bool) (Hand, bool) {
	var h Hand
	for r, n := range c {
		i := r.index()
		if i < 0 || n < 0 || (positive && n == 0) {
			return Hand{}, false
		}
		h[i] = n
	}
	return h, true
}

// Action is one move by Seat. Dice and StealIndex are filled by the server from crypto/rand, never by clients;
// they are part of the stored action so a replay needs no randomness (GAME-RULES §13).
type Action struct {
	Type       ActionType `json:"type"`
	Seat       int        `json:"seat"`
	Vertex     int        `json:"vertex,omitempty"`
	Edge       int        `json:"edge,omitempty"`
	Hex        int        `json:"hex,omitempty"`
	Victim     int        `json:"victim,omitempty"`
	StealIndex int        `json:"steal_index,omitempty"`
	Dice       [2]int     `json:"dice,omitzero"`
	Resource   Resource   `json:"resource,omitempty"` // play_monopoly
	A          Resource   `json:"a,omitempty"`        // play_invention
	B          Resource   `json:"b,omitempty"`        // play_invention
	GiveOne    Resource   `json:"give_one,omitempty"` // bank_trade
	GetOne     Resource   `json:"get_one,omitempty"`  // bank_trade
	Give       Counts     `json:"give,omitempty"`     // propose_trade / counter, proposer's side
	Get        Counts     `json:"get,omitempty"`      // propose_trade / counter, proposer's side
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

// Event types (contracts GameEvent). game_started and auto_played belong to the room layer.
const (
	EvSettlementPlaced    = "settlement_placed"
	EvRoadPlaced          = "road_placed"
	EvSetupResources      = "setup_resources"
	EvDiceRolled          = "dice_rolled"
	EvProduced            = "produced"
	EvDiscarded           = "discarded"
	EvRobberMoved         = "robber_moved"
	EvStolen              = "stolen"
	EvRoadBuilt           = "road_built"
	EvSettlementBuilt     = "settlement_built"
	EvCityBuilt           = "city_built"
	EvDevCardBought       = "dev_card_bought"
	EvKnightPlayed        = "knight_played"
	EvMonopolyPlayed      = "monopoly_played"
	EvRoadBuildingPlayed  = "road_building_played"
	EvInventionPlayed     = "invention_played"
	EvBankTraded          = "bank_traded"
	EvTradeProposed       = "trade_proposed"
	EvTradeResponded      = "trade_responded"
	EvTradeConfirmed      = "trade_confirmed"
	EvTradeCancelled      = "trade_cancelled"
	EvTradeClosed         = "trade_closed"
	EvLongestRouteChanged = "longest_route_changed"
	EvLargestArmyChanged  = "largest_army_changed"
	EvTurnStarted         = "turn_started"
	EvGameOver            = "game_over"
)

// Event reasons: why a game ended (game_over), a resource was withheld (produced), or an offer closed.
const (
	ReasonVictory    = "victory"
	ReasonRoundLimit = "round_limit"
	ReasonShortage   = "shortage"
	ReasonAllReject  = "all_rejected"
)

// Event describes one outcome of an action, for animation and the log (contracts GameEvent). Where cards move
// between two seats, they move from Seat to ToSeat (stolen: victim → thief; trade_confirmed: one event per
// direction). Pointers mark optional ids, since 0 is a valid seat, vertex, edge and hex.
type Event struct {
	Type     string   `json:"type"`
	Seat     *int     `json:"seat,omitempty"`
	ToSeat   *int     `json:"to_seat,omitempty"`
	Vertex   *int     `json:"vertex,omitempty"`
	Edge     *int     `json:"edge,omitempty"`
	Hex      *int     `json:"hex,omitempty"`
	Dice     *[2]int  `json:"dice,omitempty"`
	Resource Resource `json:"resource,omitempty"`
	Cards    Counts   `json:"cards,omitempty"`
	Count    *int     `json:"count,omitempty"`
	Card     DevCard  `json:"card,omitempty"`
	Reason   string   `json:"reason,omitempty"`
}

// ptr returns a pointer to a copy of v.
func ptr[T any](v T) *T {
	return &v
}
