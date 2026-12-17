package room

import (
	"slices"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

const grace = 1500 * time.Millisecond

func timerOf(t *testing.T, gs wire.GameState) wire.Timer {
	t.Helper()
	if gs.View.Timer == nil {
		t.Fatal("no timer in a running game")
	}
	return *gs.View.Timer
}

// lastActor returns the actor of the newest logged action.
func lastAction(h *harness, number string) store.StoredAction {
	log := h.actorsLog(number)
	return log[len(log)-1]
}

// TestSetupClock: each placement has its own 30s clock plus the grace, and no turn cap; on expiry bot.Decide
// places for the human (actor timeout). Bots place after the bot delay. ARCHITECTURE §6.0, §6.4, §7.
func TestSetupClock(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3)
	h.start("ada", number)
	ada := h.user("ada").ID
	first := h.n.lastState(t, ada)
	if len(first.Events) != 1 || first.Events[0].Type != EvGameStarted {
		t.Fatalf("first push events %+v", first.Events)
	}
	seat := h.seatOf(number, "ada")
	h.runUntil(10*time.Second, func() bool {
		s := h.state(number)
		return s.CurrentSeat == seat && s.Phase == game.PhaseSetupSettlement
	})
	gs := h.n.lastState(t, ada)
	tm := timerOf(t, gs)
	if tm.Kind != wire.TimerSetup || !slices.Equal(tm.Seats, []int{seat}) || tm.TurnCapAt != nil ||
		!tm.DeadlineAt.Equal(gs.ServerTime.Add(30*time.Second+grace)) {
		t.Fatalf("setup timer %+v at %v", tm, gs.ServerTime)
	}
	v := h.state(number).Version
	h.clock.set(gs.ServerTime)
	h.run(30*time.Second + grace - time.Millisecond)
	if h.state(number).Version != v {
		t.Fatal("placed before the deadline")
	}
	h.run(2 * time.Millisecond)
	if a := lastAction(h, number); a.Seat != seat || a.Actor != store.ActorTimeout {
		t.Fatalf("timed-out placement logged as %+v", a)
	}
	if h.n.lastState(t, ada).View.Players[seat].AutoPlayed {
		t.Fatal("a setup timeout must not mark the seat auto-played")
	}
}

// craftMain puts seat in main on a fresh turn, with every seat holding hand.
func craftMain(t *testing.T, h *harness, number string, seat int, hand game.Hand) {
	t.Helper()
	h.craft(number, func(s game.State) game.State {
		s = turnTo(t, throughSetup(t, s), seat)
		s = mustApply(t, s, game.Action{Type: game.ActRoll, Seat: seat, Dice: [2]int{2, 2}})
		for p := range s.Players {
			s = give(s, p, hand)
		}
		return s
	})
}

// TestTurnClockPausesForTradesAndCapEndsTurn: the turn clock gets the grace, pauses while an offer is open and
// resumes with what was left; trade clocks are clipped to the turn cap; at the cap the open offer is cancelled and
// the turn ended. A timed-out responder is rejected, never marked auto-played. ARCHITECTURE §6.0, §6.2, §6.4;
// GAME-RULES §6.2.
func TestTurnClockPausesForTradesAndCapEndsTurn(t *testing.T) {
	h := newHarness(t, func(o *Options) { o.Timers.Trade = 100 * time.Second })
	number := h.create("ada", 3, "bob")
	h.start("ada", number)
	adaSeat, bobSeat := h.seatOf(number, "ada"), h.seatOf(number, "bob")
	ada := h.user("ada").ID
	t0 := h.clock.Now()
	craftMain(t, h, number, adaSeat, game.Hand{5, 5, 5, 5, 5})
	tm := timerOf(t, h.n.lastState(t, ada))
	capAt := t0.Add(180*time.Second + grace)
	if tm.Kind != wire.TimerTurn || !tm.DeadlineAt.Equal(t0.Add(60*time.Second+grace)) || tm.TurnCapAt == nil ||
		!tm.TurnCapAt.Equal(capAt) {
		t.Fatalf("turn timer %+v", tm)
	}

	h.run(10 * time.Second)
	propose := game.Action{Type: game.ActProposeTrade, Give: game.Counts{game.Brick: 1}, Get: game.Counts{game.Wool: 1}}
	if _, err := h.act(number, "ada", propose); err != nil {
		t.Fatal(err)
	}
	tm = timerOf(t, h.n.lastState(t, ada))
	if tm.Kind != wire.TimerTradeResponse || !tm.DeadlineAt.Equal(t0.Add(110*time.Second+grace)) ||
		!slices.Contains(tm.Seats, bobSeat) {
		t.Fatalf("trade timer %+v", tm)
	}
	// The bot answers after its delay; bob never does and is rejected at the deadline.
	h.runUntil(110*time.Second, func() bool {
		s := h.state(number)
		return s.Trade == nil || s.Trade.Responses[slices.IndexFunc(s.Trade.Responses,
			func(r game.TradeResponse) bool { return r.Seat == bobSeat })].Response != game.RespPending
	})
	if now := h.clock.Now(); now.Before(t0.Add(110*time.Second + grace)) {
		t.Fatalf("bob rejected at %v, before the deadline", now.Sub(t0))
	}
	log := h.actorsLog(number)
	if a := log[len(log)-1]; a.Seat != bobSeat || a.Actor != store.ActorTimeout {
		t.Fatalf("bob's timeout logged as %+v", a)
	}
	if h.n.lastState(t, ada).View.Players[bobSeat].AutoPlayed {
		t.Fatal("a timed-out responder must not be marked auto-played")
	}

	// From here ada keeps proposing whenever the turn clock runs; every deadline stays within the cap, which
	// cancels the open offer and ends the turn.
	resumed := false
	for h.state(number).CurrentSeat == adaSeat {
		gs := h.n.lastState(t, ada)
		tm := timerOf(t, gs)
		if tm.DeadlineAt.After(capAt) {
			t.Fatalf("deadline %v after the cap %v", tm.DeadlineAt, capAt)
		}
		if tm.Kind == wire.TimerTurn && !resumed {
			resumed = true // budget left: 60s + grace - 10s, restarted with a fresh grace at the resuming push
			if want := gs.ServerTime.Add(51500*time.Millisecond + grace); !tm.DeadlineAt.Equal(want) {
				t.Fatalf("resumed turn deadline %v, want %v", tm.DeadlineAt, want)
			}
		}
		if tm.Kind == wire.TimerTurn {
			if _, err := h.act(number, "ada", propose); err != nil {
				t.Fatal(err)
			}
			if tm := timerOf(t, h.n.lastState(t, ada)); tm.DeadlineAt.After(capAt) {
				t.Fatalf("trade deadline %v not clipped to the cap %v", tm.DeadlineAt, capAt)
			}
		}
		h.run(time.Second)
		if h.clock.Now().After(capAt.Add(10 * time.Second)) {
			t.Fatal("the turn outlived its cap")
		}
	}
	if !resumed {
		t.Fatal("the turn clock never resumed after the first offer")
	}
	log = h.actorsLog(number)
	var tail []game.ActionType
	for _, row := range log[len(log)-2:] {
		var a game.Action
		mustUnmarshal(t, row.Action, &a)
		if row.Actor != store.ActorTimeout || a.Seat != adaSeat {
			t.Fatalf("cap move %+v", row)
		}
		tail = append(tail, a.Type)
	}
	if !slices.Equal(tail, []game.ActionType{game.ActCancelTrade, game.ActEndTurn}) {
		t.Fatalf("the cap ended the turn with %v", tail)
	}
}

// TestDiscardAndRobberClocks: on a seven each human owing a discard has 20s + grace from the push, then
// bot.Decide discards for them; the robber clock follows; the turn clock was not running meanwhile.
func TestDiscardAndRobberClocks(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3, "bob")
	h.start("ada", number)
	adaSeat, bobSeat := h.seatOf(number, "ada"), h.seatOf(number, "bob")
	ada := h.user("ada").ID
	t0 := h.clock.Now()
	h.craft(number, func(s game.State) game.State {
		s = turnTo(t, throughSetup(t, s), adaSeat)
		for p := range s.Players {
			s = give(s, p, game.Hand{})
		}
		s = give(s, adaSeat, game.Hand{2, 2, 2, 2, 1})
		s = give(s, bobSeat, game.Hand{3, 3, 3, 0, 0})
		return mustApply(t, s, game.Action{Type: game.ActRoll, Seat: adaSeat, Dice: [2]int{3, 4}})
	})
	tm := timerOf(t, h.n.lastState(t, ada))
	if tm.Kind != wire.TimerDiscard || !slices.Equal(tm.Seats, []int{min(adaSeat, bobSeat), max(adaSeat, bobSeat)}) ||
		!tm.DeadlineAt.Equal(t0.Add(20*time.Second+grace)) {
		t.Fatalf("discard timer %+v", tm)
	}
	h.run(20*time.Second + grace)
	if s := h.state(number); s.Phase != game.PhaseMoveRobber {
		t.Fatalf("phase %s after the discard deadline", s.Phase)
	}
	gs := h.n.lastState(t, ada)
	tm = timerOf(t, gs)
	if tm.Kind != wire.TimerRobber || !tm.DeadlineAt.Equal(gs.ServerTime.Add(20*time.Second+grace)) {
		t.Fatalf("robber timer %+v", tm)
	}
	h.run(20*time.Second + grace)
	gs = h.n.lastState(t, ada)
	tm = timerOf(t, gs)
	if h.state(number).Phase != game.PhaseMain || tm.Kind != wire.TimerTurn ||
		!tm.DeadlineAt.Equal(gs.ServerTime.Add(60*time.Second+grace)) {
		t.Fatalf("after the robber: %s %+v", h.state(number).Phase, tm)
	}
	for _, a := range h.actorsLog(number) {
		if a.Actor != store.ActorTimeout && (a.Seat == adaSeat || a.Seat == bobSeat) {
			t.Fatalf("human seat move logged as %+v", a)
		}
	}
}

// TestTurnTimeoutAutoPlays: after the turn clock the seat is auto_played (event and view flag) and bot.Decide
// plays the rest of the turn; the flag clears with the next turn. ARCHITECTURE §6.0; GAME-RULES §3.
func TestTurnTimeoutAutoPlays(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3)
	h.start("ada", number)
	seat := h.seatOf(number, "ada")
	ada := h.user("ada").ID
	h.craft(number, func(s game.State) game.State { return turnTo(t, throughSetup(t, s), seat) })
	h.run(60*time.Second + grace - time.Millisecond)
	if s := h.state(number); s.Phase != game.PhasePreRoll || s.CurrentSeat != seat {
		t.Fatal("auto-played before the turn deadline")
	}
	h.run(2 * time.Millisecond)
	gs := h.n.lastState(t, ada)
	if len(gs.Events) == 0 || gs.Events[0].Type != EvAutoPlayed || *gs.Events[0].Seat != seat ||
		!gs.View.Players[seat].AutoPlayed {
		t.Fatalf("auto-play push: events %+v, auto %v", gs.Events, gs.View.Players[seat].AutoPlayed)
	}
	h.runUntil(time.Minute, func() bool { return h.state(number).CurrentSeat != seat })
	if h.n.lastState(t, ada).View.Players[seat].AutoPlayed {
		t.Fatal("auto_played survived the turn")
	}
}

// TestHumanTakesBackControl: an auto-played human who acts again controls the rest of their turn.
func TestHumanTakesBackControl(t *testing.T) {
	h := newHarness(t, func(o *Options) { o.Timers.BotDelay = 10 * time.Second })
	number := h.create("ada", 3)
	h.start("ada", number)
	seat := h.seatOf(number, "ada")
	h.craft(number, func(s game.State) game.State {
		return give(turnTo(t, throughSetup(t, s), seat), seat, game.Hand{4, 0, 0, 0, 0})
	})
	h.run(60*time.Second + grace) // turn clock out: the auto roll happens at once, the next move after 10s
	gs := h.n.lastState(t, h.user("ada").ID)
	if !gs.View.Players[seat].AutoPlayed || gs.View.Phase != game.PhaseMain {
		t.Skipf("auto-played %v in phase %s", gs.View.Players[seat].AutoPlayed, gs.View.Phase)
	}
	gs, err := h.act(number, "ada", game.Action{Type: game.ActBankTrade, GiveOne: game.Brick, GetOne: game.Ore})
	if err != nil {
		t.Fatal(err)
	}
	if gs.View.Players[seat].AutoPlayed || gs.View.CurrentSeat != seat {
		t.Fatal("still auto-played after acting")
	}
	v := gs.Version
	h.run(30 * time.Second)
	if s := h.state(number); s.Version != v {
		t.Fatalf("the server moved for a human back in control (version %d -> %d)", v, s.Version)
	}
}

// TestWatchdog: a policy that hangs, panics or answers illegally never stalls the game: the fallback is applied
// (actor fallback) and setup completes. ARCHITECTURE §6.1.
func TestWatchdog(t *testing.T) {
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	faults := map[string]func(game.View, int) game.Action{
		"hang":    func(game.View, int) game.Action { <-block; return game.Action{} },
		"panic":   func(game.View, int) game.Action { panic("injected") },
		"illegal": func(_ game.View, s int) game.Action { return game.Action{Type: game.ActBuildCity, Seat: s} },
		"empty":   func(game.View, int) game.Action { return game.Action{} },
	}
	for name, f := range faults {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, func(o *Options) { o.Decide = f })
			start := h.clock.Now()
			number := h.create("ada", 3)
			h.start("ada", number)
			for h.state(number).Phase != game.PhasePreRoll {
				if h.clock.Now().Sub(start) > 10*time.Minute {
					t.Fatal("setup stalled")
				}
				h.run(5 * time.Second)
			}
			for _, a := range h.actorsLog(number) {
				if a.Actor != store.ActorFallback {
					t.Fatalf("%s: move logged as %s", name, a.Actor)
				}
			}
			if n := len(h.actorsLog(number)); n < 12 {
				t.Fatalf("%d moves, want the 12 setup placements at least", n)
			}
		})
	}
}

// TestHangingBotWaitsForItsDeadline: a hung Decide is replaced exactly at CATAN_BOT_DEADLINE.
func TestHangingBotWaitsForItsDeadline(t *testing.T) {
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	h := newHarness(t, func(o *Options) {
		o.Decide = func(game.View, int) game.Action { <-block; return game.Action{} }
	})
	number := h.create("ada", 3)
	h.start("ada", number)
	// While ada places, she acts herself, so the next bot's window starts at a known instant: now.
	for s := h.state(number); s.CurrentSeat == h.seatOf(number, "ada"); s = h.state(number) {
		la := game.LegalActions(s, s.CurrentSeat)[0]
		a := game.Action{Type: la.Type}
		if len(la.Vertices) > 0 {
			a.Vertex = la.Vertices[0]
		} else {
			a.Edge = la.Edges[0]
		}
		if _, err := h.act(number, "ada", a); err != nil {
			t.Fatal(err)
		}
	}
	v := h.state(number).Version
	h.run(800*time.Millisecond + 3*time.Second - time.Millisecond)
	if h.state(number).Version != v {
		t.Fatal("fallback before the bot deadline")
	}
	h.run(2 * time.Millisecond)
	if h.state(number).Version != v+1 || lastAction(h, number).Actor != store.ActorFallback {
		t.Fatal("no fallback at the bot deadline")
	}
}
