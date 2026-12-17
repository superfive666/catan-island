package game

// tradeRate is what seat pays per card of give at the supply: 2 at a matching port, else 3 at a generic port,
// else 4 (GAME-RULES §6.1).
func (s State) tradeRate(seat int, give Resource) int {
	rate := 4
	for v, slot := range isle.vertexPort {
		if slot < 0 || !s.owns(seat, v) {
			continue
		}
		switch s.Layout.Port[slot] {
		case PortType(give):
			return 2
		case GenericPort:
			rate = 3
		}
	}
	return rate
}

// bankTrade pays rate × give for one get (GAME-RULES §6.1).
func (t *tx) bankTrade(give, get Resource) error {
	if give.index() < 0 || get.index() < 0 || give == get {
		return fail(CodeIllegalAction, "bank trade %q for %q", give, get)
	}
	seat := t.s.CurrentSeat
	rate := t.s.tradeRate(seat, give)
	if t.s.Players[seat].Hand.Of(give) < rate {
		return fail(CodeInsufficientResources, "need %d %s", rate, give)
	}
	if t.s.Supply.Of(get) == 0 {
		return fail(CodeSupplyEmpty, "no %s in the supply", get)
	}
	paid, got := one(give, rate), one(get, 1)
	p := t.player(seat)
	p.Hand = p.Hand.Minus(paid).Plus(got)
	t.s.Supply = t.s.Supply.Plus(paid).Minus(got)
	t.emit(Event{Type: EvBankTraded, Seat: ptr(seat), Cards: paid.Counts(), Resource: get, Count: ptr(1)})
	return nil
}

// tradeTerms validates one side pair of an offer or counter (GAME-RULES §6.2): both sides non-empty, no resource
// on both sides, every listed count 1–19.
func tradeTerms(give, get Counts) (Hand, Hand, error) {
	g, okG := handOf(give, true)
	w, okW := handOf(get, true)
	if !okG || !okW || g.Total() == 0 || w.Total() == 0 {
		return Hand{}, Hand{}, fail(CodeInvalidTrade, "both sides need known resources with counts 1-19")
	}
	for i := range g {
		if g[i] > maxTradeCount || w[i] > maxTradeCount || (g[i] > 0 && w[i] > 0) {
			return Hand{}, Hand{}, fail(CodeInvalidTrade, "%s is over 19 or on both sides", Resources[i])
		}
	}
	return g, w, nil
}

// proposeTrade opens an offer to every other seat (GAME-RULES §6.2).
func (t *tx) proposeTrade(give, get Counts) error {
	g, w, err := tradeTerms(give, get)
	if err != nil {
		return err
	}
	seat := t.s.CurrentSeat
	if !t.s.Players[seat].Hand.Covers(g) {
		return fail(CodeInsufficientResources, "proposer does not hold the offer")
	}
	if t.s.ProposalsMade >= proposalLimit {
		return fail(CodeTradeLimit, "%d offers this turn", proposalLimit)
	}
	t.s.ProposalsMade++
	tr := &Trade{From: seat, Give: g, Get: w}
	n := len(t.s.TurnOrder)
	for k := 1; k < n; k++ {
		tr.Responses = append(tr.Responses, TradeResponse{Seat: t.s.TurnOrder[(t.s.Turn+k)%n], Response: RespPending})
	}
	t.s.Trade = tr
	t.emit(Event{Type: EvTradeProposed, Seat: ptr(seat), Cards: g.Counts()})
	return nil
}

// response returns seat's response slot in the open offer.
func (tr *Trade) response(seat int) *TradeResponse {
	for i := range tr.Responses {
		if tr.Responses[i].Seat == seat {
			return &tr.Responses[i]
		}
	}
	return nil
}

// respondTrade records a responder's accept, reject or counter; all-reject closes the offer (GAME-RULES §6.2).
func (t *tx) respondTrade(a Action) error {
	tr := t.s.Trade
	r := tr.response(a.Seat)
	if r.Used >= responseLimit {
		return fail(CodeTradeLimit, "%d responses to this offer", responseLimit)
	}
	hand := t.s.Players[a.Seat].Hand
	next := TradeResponse{Seat: a.Seat, Response: a.Response, Used: r.Used + 1}
	switch a.Response {
	case RespAccept:
		if !hand.Covers(tr.Get) {
			return fail(CodeInsufficientResources, "responder does not hold what the offer asks")
		}
	case RespReject:
	case RespCounter:
		g, w, err := tradeTerms(a.Give, a.Get)
		if err != nil {
			return err
		}
		if !hand.Covers(w) {
			return fail(CodeInsufficientResources, "responder does not hold the counter's get")
		}
		next.Give, next.Get = g, w
	default:
		return fail(CodeIllegalAction, "unknown response %q", a.Response)
	}
	*r = next
	t.emit(Event{Type: EvTradeResponded, Seat: ptr(a.Seat), Reason: a.Response})
	for _, x := range tr.Responses {
		if x.Response != RespReject {
			return nil
		}
	}
	t.s.Trade = nil
	t.emit(Event{Type: EvTradeClosed, Seat: ptr(tr.From), Reason: ReasonAllReject})
	return nil
}

// terms are what the proposer gives and gets if they confirm seat's current response, or ok=false.
func (tr *Trade) terms(seat int) (give, get Hand, ok bool) {
	r := tr.response(seat)
	switch {
	case r == nil:
		return Hand{}, Hand{}, false
	case r.Response == RespAccept:
		return tr.Give, tr.Get, true
	case r.Response == RespCounter:
		return r.Give, r.Get, true
	}
	return Hand{}, Hand{}, false
}

// confirmTrade closes the offer with seat's accept or counter, re-checking both hands (GAME-RULES §6.2).
func (t *tx) confirmTrade(seat int) error {
	tr := t.s.Trade
	give, get, ok := tr.terms(seat)
	if !ok {
		return fail(CodeIllegalAction, "seat %d has not accepted or countered", seat)
	}
	from := t.player(tr.From)
	to := t.player(seat)
	if !from.Hand.Covers(give) || !to.Hand.Covers(get) {
		return fail(CodeInsufficientResources, "a side no longer holds its cards")
	}
	from.Hand = from.Hand.Minus(give).Plus(get)
	to.Hand = to.Hand.Minus(get).Plus(give)
	t.s.Trade = nil
	t.emit(Event{Type: EvTradeConfirmed, Seat: ptr(tr.From), ToSeat: ptr(seat), Cards: give.Counts()})
	t.emit(Event{Type: EvTradeConfirmed, Seat: ptr(seat), ToSeat: ptr(tr.From), Cards: get.Counts()})
	return nil
}

func (t *tx) cancelTrade() error {
	t.emit(Event{Type: EvTradeCancelled, Seat: ptr(t.s.Trade.From)})
	t.s.Trade = nil
	return nil
}
