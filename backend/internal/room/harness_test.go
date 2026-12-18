package room

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/store/storetest"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

var bg = context.Background()

// defaultTimers are the production clocks of ARCHITECTURE §6.0.
var defaultTimers = config.Timers{Turn: 60 * time.Second, Setup: 30 * time.Second, Discard: 20 * time.Second,
	Robber: 20 * time.Second, Trade: 20 * time.Second, TurnHardCap: 180 * time.Second,
	AnimGrace: 1500 * time.Millisecond, BotDelay: 800 * time.Millisecond, BotDeadline: 3 * time.Second}

// fakeClock is a manual clock: time only moves when the harness runs it, firing due timers in order.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	c       *fakeClock
	at      time.Time
	seq     int
	f       func()
	stopped bool
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) AfterFunc(d time.Duration, f func()) Stopper {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{c: c, at: c.now.Add(d), seq: len(c.timers), f: f}
	c.timers = append(c.timers, t)
	return t
}

func (t *fakeTimer) Stop() bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	was := !t.stopped
	t.stopped = true
	return was
}

// next pops the earliest live timer due at or before limit.
func (c *fakeClock) next(limit time.Time) *fakeTimer {
	c.mu.Lock()
	defer c.mu.Unlock()
	var best *fakeTimer
	for _, t := range c.timers {
		if !t.stopped && !t.at.After(limit) && (best == nil || t.at.Before(best.at) ||
			t.at.Equal(best.at) && t.seq < best.seq) {
			best = t
		}
	}
	if best != nil {
		best.stopped = true
		if best.at.After(c.now) {
			c.now = best.at
		}
	}
	c.timers = slices.DeleteFunc(c.timers, func(t *fakeTimer) bool { return t.stopped })
	return best
}

func (c *fakeClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// notifier records every push per user.
type notifier struct {
	mu        sync.Mutex
	msgs      map[int64][]sent
	connected map[int64]bool
}

type sent struct {
	typ  string
	data any
}

func newNotifier() *notifier {
	return &notifier{msgs: map[int64][]sent{}, connected: map[int64]bool{}}
}

func (n *notifier) Send(user int64, typ string, data any) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.msgs[user] = append(n.msgs[user], sent{typ, data})
}

func (n *notifier) Connected(user int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.connected[user]
}

func (n *notifier) all(user int64) []sent {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.msgs[user])
}

// last returns the user's last message of type typ.
func (n *notifier) last(t *testing.T, user int64, typ string) any {
	t.Helper()
	msgs := n.all(user)
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].typ == typ {
			return msgs[i].data
		}
	}
	t.Fatalf("user %d got no %s", user, typ)
	return nil
}

func (n *notifier) lastState(t *testing.T, user int64) wire.GameState {
	t.Helper()
	return n.last(t, user, MsgGameState).(wire.GameState)
}

// harness is a manager on a fresh database with a fake clock.
type harness struct {
	t     *testing.T
	st    *store.Store
	opts  store.Options
	clock *fakeClock
	n     *notifier
	m     *Manager
	users map[string]store.User
}

func newHarness(t *testing.T, mutate func(*Options)) *harness {
	t.Helper()
	opts := storetest.Options(t)
	h := &harness{t: t, opts: opts, st: storetest.OpenWith(t, opts), n: newNotifier(), users: map[string]store.User{},
		clock: &fakeClock{now: time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)}}
	o := Options{Timers: defaultTimers, Clock: h.clock}
	if mutate != nil {
		mutate(&o)
	}
	h.m = NewManager(h.st, h.n, o, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(h.m.Shutdown)
	return h
}

func (h *harness) user(name string) store.User {
	h.t.Helper()
	if u, ok := h.users[name]; ok {
		return u
	}
	u, err := h.st.UpsertDevUser(bg, name)
	if err != nil {
		h.t.Fatal(err)
	}
	h.users[name] = u
	return u
}

// settle waits until every actor is idle and no posted command or watchdog outcome is in flight. A policy that is
// still computing after hungAfter is taken to hang on purpose (watchdog tests): its outcome comes from the fake
// clock.
func (h *harness) settle() {
	h.t.Helper()
	const hungAfter = 200 * time.Millisecond
	barrier := func() {
		for _, a := range h.m.actors() {
			_ = a.call(bg, func() error { return nil })
		}
	}
	quiet := func() bool { return h.m.deciding.Load() == 0 && h.m.posting.Load() == 0 }
	for start := time.Now(); time.Since(start) < hungAfter; time.Sleep(100 * time.Microsecond) {
		barrier()
		if quiet() {
			barrier()
			if quiet() {
				return
			}
		}
	}
	barrier()
}

// run advances the clock by d, firing every timer due on the way in order and settling after each.
func (h *harness) run(d time.Duration) {
	h.t.Helper()
	h.settle()
	limit := h.clock.Now().Add(d)
	for {
		tm := h.clock.next(limit)
		if tm == nil {
			break
		}
		tm.f()
		h.settle()
	}
	h.clock.set(limit)
	h.settle()
}

// runUntil runs the clock in small steps until cond holds, failing after max.
func (h *harness) runUntil(maxD time.Duration, cond func() bool) {
	h.t.Helper()
	for elapsed := time.Duration(0); !cond(); elapsed += 100 * time.Millisecond {
		if elapsed > maxD {
			h.t.Fatalf("condition not reached within %s", maxD)
		}
		h.run(100 * time.Millisecond)
	}
}

// create opens a room for owner, seats the named humans and fills the rest with bots on start.
func (h *harness) create(owner string, players int, others ...string) string {
	h.t.Helper()
	r, err := h.m.Create(bg, h.user(owner), CreateParams{MaxPlayers: players, MaxRounds: 60})
	if err != nil {
		h.t.Fatal(err)
	}
	for _, o := range others {
		if _, err := h.m.Join(bg, h.user(o), r.Number, ""); err != nil {
			h.t.Fatal(err)
		}
	}
	return r.Number
}

func (h *harness) start(owner, number string) {
	h.t.Helper()
	if _, err := h.m.Start(bg, h.user(owner).ID, number, StartParams{}); err != nil {
		h.t.Fatal(err)
	}
	h.settle()
}

// onActor runs fn on the room's actor.
func (h *harness) onActor(number string, fn func(a *actor)) {
	h.t.Helper()
	a, err := h.m.room(number)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := a.call(bg, func() error { fn(a); return nil }); err != nil {
		h.t.Fatal(err)
	}
}

// state returns the room's live engine state.
func (h *harness) state(number string) game.State {
	h.t.Helper()
	var s game.State
	h.onActor(number, func(a *actor) { s = a.g.state })
	return s
}

// seatOf returns the user's seat in the room.
func (h *harness) seatOf(number, name string) int {
	h.t.Helper()
	seat := -1
	h.onActor(number, func(a *actor) { seat = a.seatOf(h.user(name).ID) })
	return seat
}

// craft replaces the live state with one derived from it through the engine (tests only), as if pushed now: the
// clocks restart for it.
func (h *harness) craft(number string, fn func(game.State) game.State) {
	h.t.Helper()
	h.onActor(number, func(a *actor) {
		a.g.state = fn(a.g.state)
		a.g.turnKey, a.g.epKey = "craft", ""
		a.schedule()
		a.pushGame(nil)
	})
	h.settle()
}

// act submits a human action through the manager's decode path.
func (h *harness) act(number, name string, a game.Action) (wire.GameState, error) {
	h.t.Helper()
	gs, err := h.m.Game(bg, h.user(name).ID, number)
	if err != nil {
		return wire.GameState{}, err
	}
	out, err := h.m.Act(bg, h.user(name).ID, number, func(seat int) (int, game.Action, error) {
		a.Seat = seat
		return gs.Version, a, nil
	})
	h.settle()
	return out, err
}

// actors returns the actor column of the room's stored action log.
func (h *harness) actorsLog(number string) []store.StoredAction {
	h.t.Helper()
	var id int64
	h.onActor(number, func(a *actor) { id = a.g.id })
	log, err := h.st.GameActions(bg, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return log
}

// mustApply applies a through the engine directly (crafting states).
func mustApply(t *testing.T, s game.State, a game.Action) game.State {
	t.Helper()
	next, _, err := game.Apply(s, a)
	if err != nil {
		t.Fatalf("craft %s by %d: %v", a.Type, a.Seat, err)
	}
	return next
}

// throughSetup plays the snake draft with the engine's lowest legal targets.
func throughSetup(t *testing.T, s game.State) game.State {
	t.Helper()
	for s.Phase == game.PhaseSetupSettlement || s.Phase == game.PhaseSetupRoad {
		la := game.LegalActions(s, s.CurrentSeat)[0]
		a := game.Action{Type: la.Type, Seat: s.CurrentSeat}
		if len(la.Vertices) > 0 {
			a.Vertex = la.Vertices[0]
		} else {
			a.Edge = la.Edges[0]
		}
		s = mustApply(t, s, a)
	}
	return s
}

// turnTo ends turns (rolling a non-seven first) until seat is current in pre_roll.
func turnTo(t *testing.T, s game.State, seat int) game.State {
	t.Helper()
	for s.CurrentSeat != seat || s.Phase != game.PhasePreRoll {
		if s.Phase == game.PhasePreRoll {
			s = mustApply(t, s, game.Action{Type: game.ActRoll, Seat: s.CurrentSeat, Dice: [2]int{2, 2}})
		}
		s = mustApply(t, s, game.Action{Type: game.ActEndTurn, Seat: s.CurrentSeat})
	}
	return s
}

func give(s game.State, seat int, h game.Hand) game.State {
	s.Players = slices.Clone(s.Players)
	s.Players[seat].Hand = h
	return s
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustUnmarshal(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}
