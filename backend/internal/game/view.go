package game

import "slices"

// PiecesLeft counts a player's unplaced pieces.
type PiecesLeft struct {
	Roads       int `json:"roads"`
	Settlements int `json:"settlements"`
	Cities      int `json:"cities"`
}

// PlayerView is one seat as another seat sees it (GAME-RULES §11). Resources, DevCards and VP are set only for the
// viewer's own seat, and for every seat at game_over. The room layer adds name, kind and auto_played.
type PlayerView struct {
	Seat          int        `json:"seat"`
	ResourceCount int        `json:"resource_count"`
	Resources     *Hand      `json:"resources,omitempty"`
	DevCardCount  int        `json:"dev_card_count"`
	DevCards      []HeldCard `json:"dev_cards,omitzero"`
	KnightsPlayed int        `json:"knights_played"`
	PublicVP      int        `json:"public_vp"`
	VP            *int       `json:"vp,omitempty"`
	RouteLength   int        `json:"route_length"`
	PiecesLeft    PiecesLeft `json:"pieces_left"`
}

// PlacedBuilding is a building on the island.
type PlacedBuilding struct {
	Vertex int          `json:"vertex"`
	Seat   int          `json:"seat"`
	Kind   BuildingKind `json:"kind"`
}

// PlacedRoad is a road on the island.
type PlacedRoad struct {
	Edge int `json:"edge"`
	Seat int `json:"seat"`
}

// BoardView is the layout and every piece on the island (contracts BoardState).
type BoardView struct {
	Terrain   [NumHexes]Terrain      `json:"terrain"`
	Tokens    [NumHexes]int          `json:"tokens"`
	Ports     [NumPortSlots]PortType `json:"ports"`
	RobberHex int                    `json:"robber_hex"`
	Buildings []PlacedBuilding       `json:"buildings"`
	Roads     []PlacedRoad           `json:"roads"`
}

// ResponseView is one responder's public answer to the open offer.
type ResponseView struct {
	Seat          int    `json:"seat"`
	Response      string `json:"response"`
	Give          Counts `json:"give,omitempty"`
	Get           Counts `json:"get,omitempty"`
	ResponsesUsed int    `json:"responses_used"`
}

// TradeView is the open offer as every seat sees it; trades are public (GAME-RULES §6.2, §11).
type TradeView struct {
	FromSeat  int            `json:"from_seat"`
	Give      Counts         `json:"give"`
	Get       Counts         `json:"get"`
	Responses []ResponseView `json:"responses"`
}

// View is one seat's view of the state (GAME-RULES §11, contracts GameView). It never holds the deck order or
// another seat's hand or dev cards before game_over. The room layer adds the timer and seat names before pushing.
type View struct {
	Version          int           `json:"version"`
	You              int           `json:"you"`
	Phase            Phase         `json:"phase"`
	Round            int           `json:"round"`
	MaxRounds        int           `json:"max_rounds"`
	CurrentSeat      int           `json:"current_seat"`
	TurnOrder        []int         `json:"turn_order"`
	Board            BoardView     `json:"board"`
	Players          []PlayerView  `json:"players"`
	Supply           Hand          `json:"supply"`
	DevDeckSize      int           `json:"dev_deck_size"`
	LastDice         *[2]int       `json:"last_dice,omitempty"`
	DiscardPending   []int         `json:"discard_pending,omitempty"`
	FreeRoads        int           `json:"free_roads,omitempty"`
	LongestRouteSeat *int          `json:"longest_route_seat,omitempty"`
	LargestArmySeat  *int          `json:"largest_army_seat,omitempty"`
	WinnerSeat       *int          `json:"winner_seat,omitempty"`
	PendingTrade     *TradeView    `json:"pending_trade"`
	LegalActions     []LegalAction `json:"legal_actions"`
}

// ViewFor returns seat's view of s with hidden information removed (GAME-RULES §11). It is pure.
func ViewFor(s State, seat int) View {
	v := View{
		Version:          s.Version,
		You:              seat,
		Phase:            s.Phase,
		Round:            s.Round,
		MaxRounds:        s.Config.MaxRounds,
		CurrentSeat:      s.CurrentSeat,
		TurnOrder:        slices.Clone(s.TurnOrder),
		Board:            boardView(s),
		Supply:           s.Supply,
		DevDeckSize:      len(s.DevDeck),
		DiscardPending:   s.DiscardPending(),
		FreeRoads:        s.FreeRoads,
		LongestRouteSeat: seatPtr(s.LongestRoute),
		LargestArmySeat:  seatPtr(s.LargestArmy),
		WinnerSeat:       seatPtr(s.Winner),
		PendingTrade:     tradeView(s.Trade),
		LegalActions:     LegalActions(s, seat),
	}
	if s.LastDice != nil {
		v.LastDice = ptr(*s.LastDice)
	}
	reveal := s.Phase == PhaseGameOver
	for i, p := range s.Players {
		pv := PlayerView{
			Seat: i, ResourceCount: p.Hand.Total(), DevCardCount: len(p.DevCards), KnightsPlayed: p.Knights,
			PublicVP: s.PublicVP(i), RouteLength: p.RouteLength,
			PiecesLeft: PiecesLeft{Roads: p.RoadsLeft, Settlements: p.SettlementsLeft, Cities: p.CitiesLeft},
		}
		if i == seat || reveal {
			pv.Resources = ptr(p.Hand)
			pv.DevCards = slices.Clone(p.DevCards)
			pv.VP = ptr(s.VP(i))
		}
		v.Players = append(v.Players, pv)
	}
	return v
}

func seatPtr(seat int) *int {
	if seat == noSeat {
		return nil
	}
	return ptr(seat)
}

func boardView(s State) BoardView {
	b := BoardView{Terrain: s.Layout.Terrain, Tokens: s.Layout.Token, Ports: s.Layout.Port, RobberHex: s.Robber,
		Buildings: []PlacedBuilding{}, Roads: []PlacedRoad{}}
	for v, x := range s.Buildings {
		if x.Kind != "" {
			b.Buildings = append(b.Buildings, PlacedBuilding{Vertex: v, Seat: x.Seat, Kind: x.Kind})
		}
	}
	for e, seat := range s.Roads {
		if seat != noSeat {
			b.Roads = append(b.Roads, PlacedRoad{Edge: e, Seat: seat})
		}
	}
	return b
}

func tradeView(tr *Trade) *TradeView {
	if tr == nil {
		return nil
	}
	tv := &TradeView{FromSeat: tr.From, Give: tr.Give.Counts(), Get: tr.Get.Counts()}
	for _, r := range tr.Responses {
		tv.Responses = append(tv.Responses, ResponseView{Seat: r.Seat, Response: r.Response, Give: r.Give.Counts(),
			Get: r.Get.Counts(), ResponsesUsed: r.Used})
	}
	return tv
}

// EventsFor redacts events for seat (GAME-RULES §11): a stolen card's resource is shown only to the thief and the
// victim, a bought card's type only to the buyer. Everything else is public. The input is never modified.
func EventsFor(events []Event, seat int) []Event {
	out := make([]Event, len(events))
	for i, ev := range events {
		switch {
		case ev.Type == EvStolen && *ev.Seat != seat && *ev.ToSeat != seat:
			ev.Resource = ""
		case ev.Type == EvDevCardBought && *ev.Seat != seat:
			ev.Card = ""
		}
		out[i] = ev
	}
	return out
}
