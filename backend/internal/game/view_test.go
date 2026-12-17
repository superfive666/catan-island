package game

import (
	"slices"
	"strings"
	"testing"
)

// scramble changes everything about seat o that other seats must not see: its hand composition (same total), its
// dev card types and bought marks (same count), and the deck order (GAME-RULES §11).
func scramble(s State, o int) State {
	x := s.clone()
	h := x.Players[o].Hand
	if from := slices.IndexFunc(h[:], func(n int) bool { return n > 0 }); from >= 0 {
		h[from]--
		h[(from+1)%5]++
		x.Players[o].Hand = h
	}
	for i, c := range x.Players[o].DevCards {
		c.Card = map[DevCard]DevCard{Knight: VictoryPoint, VictoryPoint: MonopolyCard, MonopolyCard: Invention,
			Invention: RoadBuilding, RoadBuilding: Knight}[c.Card]
		c.BoughtThisTurn = !c.BoughtThisTurn
		x.Players[o].DevCards[i] = c
	}
	slices.Reverse(x.DevDeck)
	return x
}

// TestViewHidesOtherSeats: across many states of seeded games, a seat's view is byte-identical whatever the other
// seats' hand composition, dev cards and the deck order are (GAME-RULES §11).
func TestViewHidesOtherSeats(t *testing.T) {
	for seed := uint64(1); seed <= 4; seed++ {
		in, log, _ := playRandomGame(t, 4, seed)
		s, err := NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
		if err != nil {
			t.Fatal(err)
		}
		for i, a := range log {
			if s, _, err = Apply(s, a); err != nil {
				t.Fatal(err)
			}
			if i%7 != 0 || s.Phase == PhaseGameOver || s.Trade != nil {
				continue // an open offer pins hands; scrambling would build an unreachable state
			}
			for viewer := range s.Players {
				want := toJSON(t, ViewFor(s, viewer))
				for o := range s.Players {
					if o != viewer && toJSON(t, ViewFor(scramble(s, o), viewer)) != want {
						t.Fatalf("seed %d step %d: seat %d's view leaks seat %d", seed, i, viewer, o)
					}
				}
			}
		}
	}
}

// TestViewContents: owners see their counts, cards and total VP; others see totals and public VP only; nobody sees
// the deck; everything is revealed at game_over (GAME-RULES §11).
func TestViewContents(t *testing.T) {
	s := mainState(t, 3)
	give(&s, 1, hand(1, 2, 0, 0, 0))
	settle(&s, 1, 10, Settlement)
	withCards(&s, 1, VictoryPoint, Knight)
	own, other := ViewFor(s, 1), ViewFor(s, 0)
	p := own.Players[1]
	if p.Resources == nil || *p.Resources != hand(1, 2, 0, 0, 0) || len(p.DevCards) != 2 || *p.VP != 2 ||
		p.PublicVP != 1 {
		t.Fatalf("own view %+v", p)
	}
	q := other.Players[1]
	if q.Resources != nil || q.DevCards != nil || q.VP != nil || q.ResourceCount != 3 || q.DevCardCount != 2 ||
		q.PublicVP != 1 {
		t.Fatalf("other view %+v", q)
	}
	raw := toJSON(t, other)
	for _, leak := range []string{`"victory_point"`, `"knight"`, `"dev_deck"`, `"hand"`} {
		if strings.Contains(raw, leak) {
			t.Fatalf("view leaks %s: %s", leak, raw)
		}
	}
	if other.DevDeckSize != 25 || other.PendingTrade != nil || !strings.Contains(raw, `"pending_trade":null`) {
		t.Fatalf("deck size %d / pending_trade %s", other.DevDeckSize, raw)
	}
	s.Phase, s.Winner = PhaseGameOver, 1
	for _, pv := range ViewFor(s, 0).Players {
		if pv.Resources == nil || pv.VP == nil || pv.DevCards == nil {
			t.Fatalf("not revealed at game over: %+v", pv)
		}
	}
}

// TestViewTrade: the open offer and every response are public; responders see respond_trade out of turn
// (GAME-RULES §6.2, §11).
func TestViewTrade(t *testing.T) {
	s := tradeState(t)
	s, _ = mustApply(t, s, propose(0, Counts{Wool: 1}, Counts{Ore: 1}))
	s, _ = mustApply(t, s, counter(2, Counts{Wool: 2}, Counts{Grain: 1}))
	v := ViewFor(s, 3)
	tv := v.PendingTrade
	if tv == nil || tv.FromSeat != 0 || tv.Give[Wool] != 1 || tv.Responses[1].Response != RespCounter ||
		tv.Responses[1].Get[Grain] != 1 || tv.Responses[1].ResponsesUsed != 1 {
		t.Fatalf("trade view %s", toJSON(t, tv))
	}
	if len(v.LegalActions) != 1 || v.LegalActions[0].Type != ActRespondTrade {
		t.Fatalf("responder legal %+v", v.LegalActions)
	}
	if la, ok := legal(s, 0, ActConfirmTrade); !ok || !slices.Equal(la.Seats, []int{2}) {
		t.Fatalf("proposer legal %+v", LegalActions(s, 0))
	}
}

// TestEventsFor: a stolen resource only for thief and victim, a bought card only for the buyer; the input is not
// modified (GAME-RULES §11).
func TestEventsFor(t *testing.T) {
	evs := []Event{
		{Type: EvStolen, Seat: ptr(1), ToSeat: ptr(2), Resource: Ore, Count: ptr(1)},
		{Type: EvDevCardBought, Seat: ptr(2), Card: VictoryPoint},
		{Type: EvMonopolyPlayed, Seat: ptr(0), Resource: Wool, Count: ptr(3)},
	}
	before := toJSON(t, evs)
	for seat, want := range map[int][3]string{
		0: {"", "", "wool"},
		1: {"ore", "", "wool"},
		2: {"ore", "victory_point", "wool"},
	} {
		got := EventsFor(evs, seat)
		if string(got[0].Resource) != want[0] || string(got[1].Card) != want[1] || string(got[2].Resource) != want[2] {
			t.Fatalf("seat %d: %s", seat, toJSON(t, got))
		}
	}
	if toJSON(t, evs) != before {
		t.Fatal("EventsFor modified its input")
	}
}
