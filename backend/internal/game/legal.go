package game

// RobberTarget is one hex the robber may move to, with the victims a move there may name (GAME-RULES §5).
type RobberTarget struct {
	Hex     int   `json:"hex"`
	Victims []int `json:"victims"`
}

// LegalAction is one action type a seat may submit now, with its legal targets (contracts LegalAction).
type LegalAction struct {
	Type          ActionType     `json:"type"`
	Vertices      []int          `json:"vertices,omitempty"`
	Edges         []int          `json:"edges,omitempty"`
	RobberTargets []RobberTarget `json:"robber_targets,omitempty"`
	Seats         []int          `json:"seats,omitempty"`
	Discard       int            `json:"discard_count,omitempty"`
	TradeRates    *Hand          `json:"trade_rates,omitempty"`
}

// LegalActions lists what seat may successfully do in s right now, in any phase (GAME-RULES §3): the phase matrix
// filtered by feasibility, so every listed action has at least one target that Apply accepts. Placement targets
// are listed in full; the bot's fallback relies on that. Empty (never nil) when the seat has nothing to do.
func LegalActions(s State, seat int) []LegalAction {
	out := []LegalAction{}
	if s.Phase == PhaseGameOver || seat < 0 || seat >= len(s.Players) {
		return out
	}
	switch {
	case s.Phase == PhaseDiscard:
		if n := s.Players[seat].MustDiscard; n > 0 {
			out = append(out, LegalAction{Type: ActDiscard, Discard: n})
		}
		return out
	case s.Trade != nil:
		return append(out, tradeActions(s, seat)...)
	case seat != s.CurrentSeat:
		return out
	}
	switch s.Phase {
	case PhaseSetupSettlement:
		out = append(out, LegalAction{Type: ActPlaceSettlement, Vertices: setupVertices(s)})
	case PhaseSetupRoad:
		out = append(out, LegalAction{Type: ActPlaceRoad, Edges: setupEdges(s)})
	case PhasePreRoll:
		out = append(out, LegalAction{Type: ActRoll})
		out = append(out, devActions(s, seat)...)
	case PhaseMoveRobber:
		out = append(out, LegalAction{Type: ActMoveRobber, RobberTargets: robberTargets(s, seat)})
	case PhaseRoadBuilding:
		out = append(out, LegalAction{Type: ActBuildRoad, Edges: s.roadEdges(seat)})
	case PhaseMain:
		out = append(out, mainActions(s, seat)...)
	}
	return out
}

// tradeActions: the proposer may confirm a seat whose terms both hands still cover, or cancel; a responder with
// responses left may respond (GAME-RULES §6.2).
func tradeActions(s State, seat int) []LegalAction {
	tr := s.Trade
	if seat == tr.From {
		var seats []int
		for _, r := range tr.Responses {
			give, get, ok := tr.terms(r.Seat)
			if ok && s.Players[seat].Hand.Covers(give) && s.Players[r.Seat].Hand.Covers(get) {
				seats = append(seats, r.Seat)
			}
		}
		out := []LegalAction{{Type: ActCancelTrade}}
		if len(seats) > 0 {
			out = append([]LegalAction{{Type: ActConfirmTrade, Seats: seats}}, out...)
		}
		return out
	}
	if r := tr.response(seat); r != nil && r.Used < responseLimit {
		return []LegalAction{{Type: ActRespondTrade}}
	}
	return nil
}

func setupVertices(s State) []int {
	var out []int
	for v := range NumVertices {
		if s.settlementSpotFree(v) {
			out = append(out, v)
		}
	}
	return out
}

func setupEdges(s State) []int {
	var out []int
	for _, e := range isle.Vertices[s.LastSettlement].Edges {
		if s.Roads[e] == noSeat {
			out = append(out, e)
		}
	}
	return out
}

func robberTargets(s State, seat int) []RobberTarget {
	var out []RobberTarget
	for h := range NumHexes {
		if h == s.Robber {
			continue
		}
		victims := s.robberVictims(seat, h)
		if victims == nil {
			victims = []int{}
		}
		out = append(out, RobberTarget{Hex: h, Victims: victims})
	}
	return out
}

// devActions lists the card plays seat may make now (GAME-RULES §8).
func devActions(s State, seat int) []LegalAction {
	var out []LegalAction
	if s.DevPlayed {
		return out
	}
	for _, typ := range []ActionType{ActPlayKnight, ActPlayMonopoly, ActPlayRoadBuilding, ActPlayInvention} {
		if s.playableIndex(seat, devCardOf[typ]) < 0 || (typ == ActPlayInvention && !inventionPossible(s.Supply)) {
			continue
		}
		out = append(out, LegalAction{Type: typ})
	}
	return out
}

// inventionPossible: the supply holds two cards of one resource, or one each of two resources.
func inventionPossible(supply Hand) bool {
	nonEmpty := 0
	for _, n := range supply {
		if n >= 2 {
			return true
		}
		if n == 1 {
			nonEmpty++
		}
	}
	return nonEmpty >= 2
}

func mainActions(s State, seat int) []LegalAction {
	p := s.Players[seat]
	var out []LegalAction
	if p.RoadsLeft > 0 && p.Hand.Covers(costRoad) {
		if edges := s.roadEdges(seat); len(edges) > 0 {
			out = append(out, LegalAction{Type: ActBuildRoad, Edges: edges})
		}
	}
	if p.SettlementsLeft > 0 && p.Hand.Covers(costSettlement) {
		if vs := settleVertices(s, seat); len(vs) > 0 {
			out = append(out, LegalAction{Type: ActBuildSettlement, Vertices: vs})
		}
	}
	if p.CitiesLeft > 0 && p.Hand.Covers(costCity) {
		if vs := cityVertices(s, seat); len(vs) > 0 {
			out = append(out, LegalAction{Type: ActBuildCity, Vertices: vs})
		}
	}
	if len(s.DevDeck) > 0 && p.Hand.Covers(costDevCard) {
		out = append(out, LegalAction{Type: ActBuyDevCard})
	}
	out = append(out, devActions(s, seat)...)
	if rates, ok := bankRates(s, seat); ok {
		out = append(out, LegalAction{Type: ActBankTrade, TradeRates: &rates})
	}
	if p.Hand.Total() > 0 && s.ProposalsMade < proposalLimit {
		out = append(out, LegalAction{Type: ActProposeTrade})
	}
	return append(out, LegalAction{Type: ActEndTurn})
}

func settleVertices(s State, seat int) []int {
	var out []int
	for v := range NumVertices {
		if s.canSettle(seat, v) {
			out = append(out, v)
		}
	}
	return out
}

func cityVertices(s State, seat int) []int {
	var out []int
	for v, b := range s.Buildings {
		if b.Kind == Settlement && b.Seat == seat {
			out = append(out, v)
		}
	}
	return out
}

// bankRates returns seat's rate per resource, and whether any bank trade is possible now (GAME-RULES §6.1).
func bankRates(s State, seat int) (Hand, bool) {
	var rates Hand
	possible := false
	for i, give := range Resources {
		rates[i] = s.tradeRate(seat, give)
		if s.Players[seat].Hand[i] < rates[i] {
			continue
		}
		for k := range Resources {
			if k != i && s.Supply[k] > 0 {
				possible = true
			}
		}
	}
	return rates, possible
}
