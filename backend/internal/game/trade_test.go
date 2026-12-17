package game

import (
	"slices"
	"testing"
)

// portVertex returns a vertex on the port slot of type p in s's layout.
func portVertex(t *testing.T, s State, p PortType) int {
	t.Helper()
	slot := slices.Index(s.Layout.Port[:], p)
	return isle.Edges[isle.PortSlots[slot].Edge].Vertices[1]
}

func bank(seat int, give, get Resource) Action {
	return Action{Type: ActBankTrade, Seat: seat, GiveOne: give, GetOne: get}
}

// TestBankTradeRates: 4:1 by default, 3:1 at a generic port, 2:1 at the matching port only (GAME-RULES §6.1).
func TestBankTradeRates(t *testing.T) {
	s := mainState(t, 3)
	cases := []struct {
		name  string
		ports []PortType
		give  Resource
		want  int
	}{
		{"no port", nil, Brick, 4},
		{"generic port", []PortType{GenericPort}, Brick, 3},
		{"matching 2:1", []PortType{"brick"}, Brick, 2},
		{"2:1 does not lower other resources", []PortType{"brick"}, Ore, 4},
		{"2:1 and generic", []PortType{"brick", GenericPort}, Ore, 3},
		{"2:1 beats generic", []PortType{GenericPort, "brick"}, Brick, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			x := s.clone()
			for _, p := range c.ports {
				x.Buildings[portVertex(t, x, p)] = Building{Seat: 0, Kind: City}
			}
			if got := x.tradeRate(0, c.give); got != c.want {
				t.Fatalf("rate %d, want %d", got, c.want)
			}
			give(&x, 0, one(c.give, c.want))
			next, evs := mustApply(t, x, bank(0, c.give, Grain))
			assertHand(t, next, 0, one(Grain, 1))
			oneEvent(t, evs, EvBankTraded)
			assertConserved(t, next)
			x.Players[0].Hand = one(c.give, c.want-1)
			mustFail(t, x, bank(0, c.give, Grain), CodeInsufficientResources)
		})
	}
}

// TestBankTradeErrors (GAME-RULES §6.1): same resource, empty supply, out of turn, outside main.
func TestBankTradeErrors(t *testing.T) {
	s := mainState(t, 3)
	give(&s, 0, hand(4, 0, 0, 0, 0))
	empty := s.clone()
	give(&empty, 1, hand(0, 0, 0, 0, 19))
	pre := s.clone()
	pre.Phase = PhasePreRoll
	runFails(t, []failCase{
		{"give = get", s, bank(0, Brick, Brick), CodeIllegalAction},
		{"unknown resource", s, bank(0, Brick, "gold"), CodeIllegalAction},
		{"supply empty", empty, bank(0, Brick, Ore), CodeSupplyEmpty},
		{"not current", s, bank(1, Brick, Ore), CodeNotYourTurn},
		{"pre_roll", pre, bank(0, Brick, Ore), CodeIllegalAction},
	})
}

func propose(seat int, give, get Counts) Action {
	return Action{Type: ActProposeTrade, Seat: seat, Give: give, Get: get}
}

func respond(seat int, resp string) Action {
	return Action{Type: ActRespondTrade, Seat: seat, Response: resp}
}

func counter(seat int, give, get Counts) Action {
	return Action{Type: ActRespondTrade, Seat: seat, Response: RespCounter, Give: give, Get: get}
}

// tradeState: 4 players, seat 0 current in main holding 2 wool; seat 1 holds ore, seat 2 holds grain, seat 3 none.
func tradeState(t *testing.T) State {
	t.Helper()
	s := mainState(t, 4)
	give(&s, 0, hand(0, 0, 2, 0, 0))
	give(&s, 1, hand(0, 0, 0, 0, 2))
	give(&s, 2, hand(0, 0, 0, 3, 0))
	return s
}

// TestProposeTradeValidation covers the offer's validity rules (GAME-RULES §6.2).
func TestProposeTradeValidation(t *testing.T) {
	s := tradeState(t)
	limit := s.clone()
	limit.ProposalsMade = 5
	ok := Counts{Wool: 1}
	runFails(t, []failCase{
		{"empty give (gift request)", s, propose(0, Counts{}, Counts{Ore: 1}), CodeInvalidTrade},
		{"empty get (gift)", s, propose(0, ok, nil), CodeInvalidTrade},
		{"like for like", s, propose(0, ok, Counts{Wool: 1}), CodeInvalidTrade},
		{"zero count", s, propose(0, Counts{Wool: 1, Ore: 0}, Counts{Grain: 1}), CodeInvalidTrade},
		{"negative count", s, propose(0, ok, Counts{Ore: -1}), CodeInvalidTrade},
		{"count over 19", s, propose(0, ok, Counts{Ore: 20}), CodeInvalidTrade},
		{"unknown resource", s, propose(0, ok, Counts{"gold": 1}), CodeInvalidTrade},
		{"not held", s, propose(0, Counts{Wool: 3}, Counts{Ore: 1}), CodeInsufficientResources},
		{"sixth offer this turn", limit, propose(0, ok, Counts{Ore: 1}), CodeTradeLimit},
		{"not current", s, propose(1, Counts{Ore: 1}, ok), CodeNotYourTurn},
	})
	next, evs := mustApply(t, s, propose(0, ok, Counts{Ore: 1}))
	oneEvent(t, evs, EvTradeProposed)
	tr := next.Trade
	if tr == nil || tr.From != 0 || next.ProposalsMade != 1 || len(tr.Responses) != 3 {
		t.Fatalf("trade %+v", tr)
	}
	for i, r := range tr.Responses {
		if r.Seat != i+1 || r.Response != RespPending {
			t.Fatalf("responses %+v", tr.Responses)
		}
	}
}

// TestTradeResponses: accept needs the offer's get, counter needs its own get, at most 3 responses each, and the
// turn is frozen while the offer is open (GAME-RULES §6.2).
func TestTradeResponses(t *testing.T) {
	s := tradeState(t)
	s, _ = mustApply(t, s, propose(0, Counts{Wool: 1}, Counts{Ore: 1}))
	used := s.clone()
	used.Trade.Responses[0].Used = 3
	runFails(t, []failCase{
		{"accept without the cards", s, respond(2, RespAccept), CodeInsufficientResources},
		{"counter without its get", s, counter(2, Counts{Wool: 1}, Counts{Ore: 1}), CodeInsufficientResources},
		{"invalid counter", s, counter(2, Counts{Wool: 1}, Counts{Wool: 1}), CodeInvalidTrade},
		{"unknown response", s, respond(1, "maybe"), CodeIllegalAction},
		{"fourth response", used, respond(1, RespReject), CodeTradeLimit},
		{"proposer responds", s, respond(0, RespAccept), CodeIllegalAction},
		{"proposer builds", s, act(0, ActBuyDevCard), CodeIllegalAction},
		{"proposer ends turn", s, act(0, ActEndTurn), CodeIllegalAction},
		{"proposer proposes again", s, propose(0, Counts{Wool: 1}, Counts{Grain: 1}), CodeIllegalAction},
		{"responder acts otherwise", s, act(1, ActEndTurn), CodeNotYourTurn},
		{"confirm a pending seat", s, Action{Type: ActConfirmTrade, Seat: 0, Target: 1}, CodeIllegalAction},
	})
	// Responses may change; the last one stands and every response is counted.
	s, _ = mustApply(t, s, respond(1, RespReject))
	s, _ = mustApply(t, s, respond(1, RespAccept))
	s, evs := mustApply(t, s, counter(2, Counts{Wool: 2}, Counts{Grain: 1}))
	if ev := oneEvent(t, evs, EvTradeResponded); *ev.Seat != 2 || ev.Reason != RespCounter {
		t.Fatalf("event %s", toJSON(t, ev))
	}
	if r := s.Trade.Responses[0]; r.Response != RespAccept || r.Used != 2 {
		t.Fatalf("seat 1 response %+v", r)
	}
	if r := s.Trade.Responses[1]; r.Give != one(Wool, 2) || r.Get != one(Grain, 1) {
		t.Fatalf("counter %+v", r)
	}
	// Confirming seat 2's counter swaps the counter's terms.
	next, evs := mustApply(t, s, Action{Type: ActConfirmTrade, Seat: 0, Target: 2})
	if next.Trade != nil || len(findEvents(evs, EvTradeConfirmed)) != 2 {
		t.Fatalf("not closed: %s", toJSON(t, evs))
	}
	assertHand(t, next, 0, hand(0, 0, 0, 1, 0))
	assertHand(t, next, 2, hand(0, 0, 2, 2, 0))
	assertPhase(t, next, PhaseMain)
	if next.ProposalsMade != 1 {
		t.Fatal("closing refunded the proposal")
	}
	// Confirming seat 1's accept swaps the offer's terms instead.
	next, _ = mustApply(t, s, Action{Type: ActConfirmTrade, Seat: 0, Target: 1})
	assertHand(t, next, 0, hand(0, 0, 1, 0, 1))
	assertHand(t, next, 1, hand(0, 0, 1, 0, 1))
	assertConserved(t, next)
}

// TestConfirmRechecksHands: the proposer need not hold a counter's give at counter time; confirming then fails
// with insufficient_resources and the offer stays open (GAME-RULES §6.2).
func TestConfirmRechecksHands(t *testing.T) {
	s := tradeState(t)
	s, _ = mustApply(t, s, propose(0, Counts{Wool: 1}, Counts{Ore: 1}))
	s, _ = mustApply(t, s, counter(1, Counts{Wool: 2, Brick: 1}, Counts{Ore: 2}))
	mustFail(t, s, Action{Type: ActConfirmTrade, Seat: 0, Target: 1}, CodeInsufficientResources)
	if _, ok := legal(s, 0, ActConfirmTrade); ok {
		t.Fatal("confirm listed for terms the proposer cannot pay")
	}
	next, evs := mustApply(t, s, act(0, ActCancelTrade))
	oneEvent(t, evs, EvTradeCancelled)
	if next.Trade != nil || next.Players[0].Hand != s.Players[0].Hand {
		t.Fatal("cancel changed something")
	}
}

// TestTradeAutoClose: once every responder rejects, the offer closes by itself (GAME-RULES §6.2).
func TestTradeAutoClose(t *testing.T) {
	s := tradeState(t)
	s, _ = mustApply(t, s, propose(0, Counts{Wool: 1}, Counts{Ore: 1}))
	s, _ = mustApply(t, s, respond(1, RespReject))
	s, _ = mustApply(t, s, respond(3, RespReject))
	if s.Trade == nil {
		t.Fatal("closed with a responder still pending")
	}
	s, evs := mustApply(t, s, respond(2, RespReject))
	if ev := oneEvent(t, evs, EvTradeClosed); ev.Reason != ReasonAllReject || s.Trade != nil {
		t.Fatalf("not closed: %s", toJSON(t, evs))
	}
	// The proposer continues in main and may propose again (2 of 5 used after this).
	s, _ = mustApply(t, s, propose(0, Counts{Wool: 1}, Counts{Grain: 1}))
	if s.ProposalsMade != 2 {
		t.Fatalf("proposals %d", s.ProposalsMade)
	}
}

// TestTradeOnlyInMain: no offers outside main or by non-current seats (GAME-RULES §6).
func TestTradeOnlyInMain(t *testing.T) {
	s := tradeState(t)
	s.Phase = PhasePreRoll
	mustFail(t, s, propose(0, Counts{Wool: 1}, Counts{Ore: 1}), CodeIllegalAction)
	mustFail(t, s, respond(1, RespAccept), CodeNotYourTurn)
}
