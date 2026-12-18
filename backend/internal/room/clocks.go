package room

import (
	"fmt"
	"strconv"
	"time"

	"github.com/superfive666/catan-island/backend/internal/bot"
	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

// The room actor owns every clock of ARCHITECTURE §6; the engine knows none of them.
//
// Exactly one clock runs at a time, and it is the one pushed as the view's timer: setup (each placement), turn,
// discard, robber, trade_response or trade_confirm. Each clock is an episode that starts at the push that starts it
// and keeps its deadline while it lasts (another seat's discard does not restart yours). A human deadline is the
// clock's length plus the animation grace after that push (§6.4), and never later than the turn's hard cap (§6.2).
//
// The turn clock is a budget per turn (the game's own, picked by the owner at start; CATAN_TURN_TIMEOUT by default)
// that runs only while it is the running clock: it pauses while a trade offer is open (GAME-RULES §6.2) and, since
// those phases have their own clocks, during the turn's discard and robber phases; it resumes with what was left.
// The hard cap counts everything.
//
// When a clock runs out, the server acts for the seats it waits on: setup, discard and robber via bot.Decide; the
// turn clock marks the seat auto_played and bot.Decide plays the rest of that turn at bot pace; a pending trade
// responder is rejected (never accepted, never marked); an unconfirmed offer is cancelled. Bot seats, seats whose
// human left and auto-played seats act CATAN_BOT_DELAY after their turn to act begins, without grace. An
// auto-played human who acts again takes back the rest of their turn with a fresh turn clock, still bounded by the
// hard cap. Every Decide call runs under the watchdog (§6.1).

// clocks is the actor's clock state for one live game.
type clocks struct {
	turnKey      string        // the turn the clocks belong to; "" during setup
	capAt        time.Time     // the turn's hard cap; zero during setup
	budget       time.Duration // turn clock left
	turnRunning  bool          // the running episode is the turn clock
	turnDeadline time.Time

	epKey      string // the running episode
	epDeadline time.Time
	timer      *wire.Timer // pushed in every view; nil at game_over

	autoSeat   int  // the current human being auto-played after their turn clock ran out, or -1
	capped     bool // the hard cap passed: the server is ending the turn
	roomEvents []game.Event

	pending Stopper
	gen     int // bumped on every re-arm; stale callbacks and watchdog results compare it
}

// takeBack returns an auto-played seat to its human, with a fresh turn clock from the next push.
func (c *clocks) takeBack(turn time.Duration) {
	c.autoSeat, c.budget, c.turnRunning, c.epKey = -1, turn, false, ""
}

func (c *clocks) cancelTimer() {
	c.gen++
	if c.pending != nil {
		c.pending.Stop()
		c.pending = nil
	}
}

// takeRoomEvents returns the room events (auto_played) to put before the next action's events.
func (c *clocks) takeRoomEvents() []game.Event {
	ev := c.roomEvents
	c.roomEvents = nil
	return ev
}

func turnKeyOf(s game.State) string {
	if s.Phase == game.PhaseSetupSettlement || s.Phase == game.PhaseSetupRoad {
		return ""
	}
	return strconv.Itoa(s.Round) + "." + strconv.Itoa(s.Turn)
}

// clockFor names the clock state s waits on, and the seats it waits on.
func clockFor(s game.State) (wire.TimerKind, []int) {
	switch {
	case s.Trade != nil:
		var pending []int
		for _, r := range s.Trade.Responses {
			if r.Response == game.RespPending {
				pending = append(pending, r.Seat)
			}
		}
		if len(pending) > 0 {
			return wire.TimerTradeResponse, pending
		}
		return wire.TimerTradeConfirm, []int{s.Trade.From}
	case s.Phase == game.PhaseSetupSettlement || s.Phase == game.PhaseSetupRoad:
		return wire.TimerSetup, []int{s.CurrentSeat}
	case s.Phase == game.PhaseDiscard:
		return wire.TimerDiscard, s.DiscardPending()
	case s.Phase == game.PhaseMoveRobber:
		return wire.TimerRobber, []int{s.CurrentSeat}
	}
	return wire.TimerTurn, []int{s.CurrentSeat}
}

// schedule re-arms the clocks after every change of the game (an applied action, a seat turning bot, a restart):
// it updates the running clock for the view and arms the one timer for the next server move.
func (a *actor) schedule() {
	g := a.g
	g.cancelTimer()
	if g.state.Phase == game.PhaseGameOver || a.stopped() {
		g.timer = nil
		return
	}
	now := a.m.opt.Clock.Now()
	t := a.m.opt.Timers
	if key := turnKeyOf(g.state); key != g.turnKey {
		g.turnKey, g.budget, g.turnRunning, g.autoSeat, g.capped = key, g.turn, false, -1, false
		g.capAt = TurnCapAt(now, t) // a new turn starts at this push
	}
	kind, seats := clockFor(g.state)
	a.startEpisode(kind, now)
	g.timer = &wire.Timer{Kind: kind, Seats: seats, DeadlineAt: g.epDeadline.UTC()}
	if !g.capAt.IsZero() {
		capAt := g.capAt.UTC()
		g.timer.TurnCapAt = &capAt
	}
	if !g.capAt.IsZero() && !now.Before(g.capAt) {
		g.capped = true
	}
	if g.capped {
		a.arm(0, a.capStep)
		return
	}
	delay, step := a.nextStep(kind, seats, now)
	if !g.capAt.IsZero() && g.capAt.Sub(now) <= delay { // the cap wins a tie: it cancels the open offer
		delay, step = g.capAt.Sub(now), a.capStep
	}
	a.arm(delay, step)
}

// startEpisode keeps the running clock's deadline while the same episode lasts, and starts a new one otherwise,
// banking what is left of the turn clock when it pauses.
func (a *actor) startEpisode(kind wire.TimerKind, now time.Time) {
	g := a.g
	t := a.m.opt.Timers
	key := string(kind) + "|" + g.turnKey
	if kind == wire.TimerSetup {
		key += "|" + strconv.Itoa(g.state.SetupStep) + string(g.state.Phase)
	}
	if key == g.epKey {
		return
	}
	if g.turnRunning { // the turn clock pauses: keep what is left, never more than before
		g.budget = min(max(g.turnDeadline.Sub(now), 0), g.budget)
	}
	g.epKey, g.turnRunning = key, kind == wire.TimerTurn
	switch kind {
	case wire.TimerSetup:
		g.epDeadline = Deadline(now, t.Setup, t, time.Time{})
	case wire.TimerTurn:
		g.turnDeadline = Deadline(now, g.budget, t, g.capAt)
		g.epDeadline = g.turnDeadline
	case wire.TimerDiscard:
		g.epDeadline = Deadline(now, t.Discard, t, g.capAt)
	case wire.TimerRobber:
		g.epDeadline = Deadline(now, t.Robber, t, g.capAt)
	default: // trade_response, trade_confirm
		g.epDeadline = Deadline(now, t.Trade, t, g.capAt)
	}
}

// nextStep picks the next server move: a server-driven seat the clock waits on acts after the bot delay;
// otherwise the clock's expiry acts for the first human it waits on.
func (a *actor) nextStep(kind wire.TimerKind, seats []int, now time.Time) (time.Duration, func()) {
	for _, seat := range seats {
		if a.seatDriven(seat) {
			return a.m.opt.Timers.BotDelay, func() { a.decide(seat, a.actorOf(seat)) }
		}
	}
	seat := seats[0]
	return a.g.epDeadline.Sub(now), func() { a.expire(kind, seat) }
}

// actorOf is how a server move for seat is logged: bot for bot-played seats, timeout for a human's.
func (a *actor) actorOf(seat int) string {
	if a.isBotSeat(seat) {
		return store.ActorBot
	}
	return store.ActorTimeout
}

// expire acts for a human whose clock ran out (ARCHITECTURE §6.0).
func (a *actor) expire(kind wire.TimerKind, seat int) {
	switch kind {
	case wire.TimerTradeResponse:
		a.serverMove(game.Action{Type: game.ActRespondTrade, Seat: seat, Response: game.RespReject},
			store.ActorTimeout)
	case wire.TimerTradeConfirm:
		a.serverMove(game.Action{Type: game.ActCancelTrade, Seat: seat}, store.ActorTimeout)
	case wire.TimerTurn:
		a.g.autoSeat = seat
		a.g.roomEvents = append(a.g.roomEvents, game.Event{Type: EvAutoPlayed, Seat: &seat})
		a.decide(seat, store.ActorTimeout)
	default: // setup, discard, robber
		a.decide(seat, store.ActorTimeout)
	}
}

// capStep is one step of ending a turn at its hard cap (ARCHITECTURE §6.2): cancel the open offer, resolve
// discards and the robber with bot.Decide under the watchdog, then drive the current seat to end_turn with
// bot.Fallback. schedule calls it again after every step until the turn changes.
func (a *actor) capStep() {
	g := a.g
	g.capped = true
	s := g.state
	switch {
	case s.Trade != nil:
		a.serverMove(game.Action{Type: game.ActCancelTrade, Seat: s.Trade.From}, store.ActorTimeout)
	case s.Phase == game.PhaseDiscard:
		seat := s.DiscardPending()[0]
		a.decide(seat, a.actorOf(seat))
	case s.Phase == game.PhaseMoveRobber:
		a.decide(s.CurrentSeat, a.actorOf(s.CurrentSeat))
	default:
		fa := bot.Fallback(game.ViewFor(s, s.CurrentSeat), s.CurrentSeat)
		if fa.Type == "" {
			a.quarantine(fmt.Errorf("no fallback for seat %d in %s", s.CurrentSeat, s.Phase))
			return
		}
		a.serverMove(fa, a.actorOf(s.CurrentSeat))
	}
}

// serverMove applies a move the server chose. The engine rejecting it is a server bug: the room is quarantined
// rather than retried forever. Any other failure (persistence) re-runs the scheduler after a pause.
func (a *actor) serverMove(act game.Action, actor string) {
	_, err := a.apply(act, actor)
	switch {
	case err == nil:
	case game.ErrorCode(err) != "":
		a.quarantine(fmt.Errorf("server move %s for seat %d rejected: %w", act.Type, act.Seat, err))
	default:
		a.m.log.Error("server move, will retry", "room", a.room.Number, "seat", act.Seat, "action", act.Type,
			"err", err)
		a.retry(a.schedule)
	}
}

// arm runs fn on the actor after d, unless the clocks are re-armed or the actor stops first.
func (a *actor) arm(d time.Duration, fn func()) {
	g := a.g
	g.cancelTimer()
	gen := g.gen
	g.pending = a.m.opt.Clock.AfterFunc(max(d, 0), func() {
		a.send(func() {
			if a.g == g && g.gen == gen && !a.stopped() {
				fn()
			}
		})
	})
}

// retry runs fn after a short pause (persistence failures), unless something newer re-arms the clocks first.
func (a *actor) retry(fn func()) {
	a.arm(retryDelay, fn)
}

// decision is what the watchdog got from one bot.Decide call: an action, or why there is none.
type decision struct {
	act   game.Action
	fault string
}

// decide runs bot.Decide for seat under the watchdog (ARCHITECTURE §6.1): off the actor goroutine, with panic
// recovery and its own CATAN_BOT_DEADLINE. The policy sees only the seat's own view. The outcome comes back to the
// actor as a command and is dropped if the game moved on meanwhile.
func (a *actor) decide(seat int, actor string) {
	g := a.g
	view := game.ViewFor(g.state, seat)
	version, gen := g.state.Version, g.gen
	policy := a.m.opt.Decide
	a.m.deciding.Add(1)
	out := make(chan decision, 1)
	put := func(d decision) {
		select {
		case out <- d:
		default: // the other side already answered
		}
	}
	go func() {
		defer func() {
			if p := recover(); p != nil {
				put(decision{fault: fmt.Sprintf("panic: %v", p)})
			}
		}()
		put(decision{act: policy(view, seat)})
	}()
	deadline := a.m.opt.Clock.AfterFunc(a.m.opt.Timers.BotDeadline, func() {
		put(decision{fault: "deadline exceeded"})
	})
	go func() {
		defer a.m.deciding.Add(-1)
		d := <-out
		deadline.Stop()
		a.send(func() {
			if a.g == g && g.gen == gen && g.state.Version == version && !a.stopped() {
				a.decided(seat, actor, view, d)
			}
		})
	}()
}

// decided applies the policy's action, or the fallback when the policy timed out, panicked or chose something the
// engine rejects. A rejected fallback is an engine bug (it is drawn from LegalActions): the room is quarantined.
func (a *actor) decided(seat int, actor string, view game.View, d decision) {
	if d.fault == "" && d.act.Type != "" {
		act := d.act
		act.Seat = seat
		_, err := a.apply(act, actor)
		if err == nil {
			return
		}
		if game.ErrorCode(err) == "" {
			a.m.log.Error("bot move, will retry", "room", a.room.Number, "seat", seat, "err", err)
			a.retry(a.schedule)
			return
		}
		d.fault = "engine rejected " + string(act.Type) + ": " + string(game.ErrorCode(err))
	} else if d.fault == "" {
		d.fault = "no action"
	}
	a.m.log.Warn("bot watchdog fallback", "room", a.room.Number, "seat", seat, "reason", d.fault)
	fa := bot.Fallback(view, seat)
	if fa.Type == "" {
		a.quarantine(fmt.Errorf("no fallback for seat %d in %s", seat, view.Phase))
		return
	}
	a.serverMove(fa, store.ActorFallback)
}
