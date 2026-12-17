package game

import "slices"

// noSeat marks an empty road edge, an unheld award and an undecided winner.
const noSeat = -1

// Building is what stands on one vertex. An empty Kind means the vertex is free (Seat is then meaningless).
type Building struct {
	Seat int          `json:"seat"`
	Kind BuildingKind `json:"kind,omitempty"`
}

// HeldCard is a development card in a player's hidden hand (GAME-RULES §8).
type HeldCard struct {
	Card           DevCard `json:"card"`
	BoughtThisTurn bool    `json:"bought_this_turn"`
}

// Player is one seat's private and public counters. Players are indexed by seat.
type Player struct {
	Seat            int        `json:"seat"`
	Hand            Hand       `json:"hand"`
	DevCards        []HeldCard `json:"dev_cards"`
	Knights         int        `json:"knights"`
	RoadsLeft       int        `json:"roads_left"`
	SettlementsLeft int        `json:"settlements_left"`
	CitiesLeft      int        `json:"cities_left"`
	RouteLength     int        `json:"route_length"`
	MustDiscard     int        `json:"must_discard"` // cards still owed in phase discard; 0 = not pending
}

// TradeResponse is one responder's standing answer to the open offer. Give/Get hold a counter's terms, written
// from the proposer's side (GAME-RULES §6.2).
type TradeResponse struct {
	Seat     int    `json:"seat"`
	Response string `json:"response"`
	Give     Hand   `json:"give"`
	Get      Hand   `json:"get"`
	Used     int    `json:"used"`
}

// Trade is the open player-to-player offer: From gives Give and gets Get.
type Trade struct {
	From      int             `json:"from"`
	Give      Hand            `json:"give"`
	Get       Hand            `json:"get"`
	Responses []TradeResponse `json:"responses"` // in turn order after the proposer
}

// State is the full engine state, including hidden information (hands, dev cards, deck order). It never leaves
// the server; clients get ViewFor. It holds no maps, so its JSON is canonical and replay can compare it bytewise.
type State struct {
	Config      Config      `json:"config"`
	Layout      BoardLayout `json:"layout"`
	TurnOrder   []int       `json:"turn_order"`
	Phase       Phase       `json:"phase"`
	Round       int         `json:"round"` // 0 during setup
	CurrentSeat int         `json:"current_seat"`
	Version     int         `json:"version"`

	Turn           int `json:"turn"`            // index of CurrentSeat in TurnOrder after setup
	SetupStep      int `json:"setup_step"`      // index into the snake draft sequence (GAME-RULES §1)
	LastSettlement int `json:"last_settlement"` // setup: the vertex the setup road must touch

	Players   []Player              `json:"players"`
	Supply    Hand                  `json:"supply"`
	DevDeck   []DevCard             `json:"dev_deck"` // front card is drawn next; secret (GAME-RULES §11)
	Robber    int                   `json:"robber"`
	Buildings [NumVertices]Building `json:"buildings"`
	Roads     [NumEdges]int         `json:"roads"` // owner seat per edge, noSeat when empty

	LastDice      *[2]int `json:"last_dice,omitempty"`
	DevPlayed     bool    `json:"dev_played"`
	ProposalsMade int     `json:"proposals_made"`
	ResumePhase   Phase   `json:"resume_phase,omitempty"` // where move_robber / road_building return to
	FreeRoads     int     `json:"free_roads"`
	LongestRoute  int     `json:"longest_route"` // holder seat or noSeat
	LargestArmy   int     `json:"largest_army"`  // holder seat or noSeat
	Trade         *Trade  `json:"trade,omitempty"`
	Winner        int     `json:"winner"` // noSeat until game_over
}

// clone deep-copies s so Apply can write to the copy without touching its input.
func (s State) clone() State {
	c := s
	c.TurnOrder = slices.Clone(s.TurnOrder)
	c.DevDeck = slices.Clone(s.DevDeck)
	c.Players = slices.Clone(s.Players)
	for i := range c.Players {
		c.Players[i].DevCards = slices.Clone(s.Players[i].DevCards)
	}
	if s.LastDice != nil {
		c.LastDice = ptr(*s.LastDice)
	}
	if s.Trade != nil {
		t := *s.Trade
		t.Responses = slices.Clone(s.Trade.Responses)
		c.Trade = &t
	}
	return c
}

// VP is seat's total victory points, VP cards included (GAME-RULES §10).
func (s State) VP(seat int) int {
	vp := s.PublicVP(seat)
	for _, c := range s.Players[seat].DevCards {
		if c.Card == VictoryPoint {
			vp++
		}
	}
	return vp
}

// PublicVP is seat's VP without VP cards: what every other seat sees (GAME-RULES §11).
func (s State) PublicVP(seat int) int {
	vp := 0
	for _, b := range s.Buildings {
		if b.Seat == seat && b.Kind == Settlement {
			vp++
		} else if b.Seat == seat && b.Kind == City {
			vp += 2
		}
	}
	if s.LongestRoute == seat {
		vp += 2
	}
	if s.LargestArmy == seat {
		vp += 2
	}
	return vp
}

// DiscardPending lists the seats that still owe a discard, in seat order (GAME-RULES §5).
func (s State) DiscardPending() []int {
	var out []int
	for _, p := range s.Players {
		if p.MustDiscard > 0 {
			out = append(out, p.Seat)
		}
	}
	return out
}

// owns reports whether seat has a building (any kind) on vertex v.
func (s *State) owns(seat, v int) bool {
	return s.Buildings[v].Kind != "" && s.Buildings[v].Seat == seat
}

// opponentAt reports whether v holds a building of someone other than seat.
func (s *State) opponentAt(seat, v int) bool {
	return s.Buildings[v].Kind != "" && s.Buildings[v].Seat != seat
}
