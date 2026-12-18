package room

import (
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

// TestTurnClockBounds: an owner may pick 30 s (or a shorter configured default) up to the turn hard cap; 0 is the
// default, and no value overflows into the bounds. contracts StartGameRequest.
func TestTurnClockBounds(t *testing.T) {
	fast := config.Timers{Turn: 3 * time.Second, TurnHardCap: 10 * time.Second}
	cases := []struct {
		name    string
		timers  config.Timers
		seconds int
		want    time.Duration // 0: rejected
	}{
		{"default", defaultTimers, 0, 60 * time.Second},
		{"floor", defaultTimers, 30, 30 * time.Second},
		{"below the floor", defaultTimers, 29, 0},
		{"hard cap", defaultTimers, 180, 180 * time.Second},
		{"above the hard cap", defaultTimers, 181, 0},
		{"negative", defaultTimers, -60, 0},
		{"overflow", defaultTimers, 1 << 62, 0},
		{"floor follows a shorter default", fast, 3, 3 * time.Second},
		{"below a shorter default", fast, 2, 0},
		{"shorter hard cap", fast, 11, 0},
	}
	for _, c := range cases {
		got, err := TurnClock(c.timers, c.seconds)
		if c.want == 0 {
			if !errors.Is(err, ErrTurnClock) {
				t.Errorf("%s: %d s accepted as %v", c.name, c.seconds, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: %d s -> %v %v, want %v", c.name, c.seconds, got, err, c.want)
		}
	}
}

// TestStartTurnClock: ownership is checked before the value, a rejected value leaves the room open for another try,
// and the accepted clock is reported to every member in the room and the view, then locked: a second start is 409.
func TestStartTurnClock(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3, "bob")
	ada, bob, eve := h.user("ada").ID, h.user("bob").ID, h.user("eve").ID
	bad := StartParams{TurnSeconds: 29}
	for who, want := range map[int64]error{eve: ErrNotFound, bob: ErrForbidden, ada: ErrTurnClock} {
		if _, err := h.m.Start(bg, who, number, bad); !errors.Is(err, want) {
			t.Fatalf("start by %d with %d s: %v, want %v", who, bad.TurnSeconds, err, want)
		}
	}
	if _, err := h.m.Start(bg, ada, number, StartParams{TurnSeconds: 181}); !errors.Is(err, ErrTurnClock) {
		t.Fatalf("above the hard cap: %v", err)
	}
	if r, _ := h.m.Get(bg, bob, number); r.Status != store.RoomOpen || r.TurnSeconds != 0 {
		t.Fatalf("after rejected starts: %+v", r)
	}
	r, err := h.m.Start(bg, ada, number, StartParams{TurnSeconds: 90})
	if err != nil || r.TurnSeconds != 90 {
		t.Fatalf("start: %+v %v", r, err)
	}
	h.settle()
	for _, u := range []int64{ada, bob} {
		if r := h.n.last(t, u, MsgRoomState).(Room); r.TurnSeconds != 90 {
			t.Fatalf("room.state for %d: turn_seconds %d", u, r.TurnSeconds)
		}
		if gs := h.n.lastState(t, u); gs.View.TurnSeconds != 90 {
			t.Fatalf("game.state for %d: turn_seconds %d", u, gs.View.TurnSeconds)
		}
	}
	if _, err := h.m.Start(bg, ada, number, StartParams{TurnSeconds: 30}); !errors.Is(err, ErrRoomNotOpen) {
		t.Fatalf("second start: %v", err)
	}
	if gs, _ := h.m.Game(bg, bob, number); gs.View.TurnSeconds != 90 {
		t.Fatalf("clock changed after a second start: %d", gs.View.TurnSeconds)
	}
}

// startWithClock opens a 3-seat room for ada (plus the named humans) and starts it with a turn clock.
func startWithClock(t *testing.T, h *harness, seconds int, others ...string) string {
	t.Helper()
	number := h.create("ada", 3, others...)
	if _, err := h.m.Start(bg, h.user("ada").ID, number, StartParams{TurnSeconds: seconds}); err != nil {
		t.Fatal(err)
	}
	h.settle()
	return number
}

// TestOwnerTurnClockAutoPlays: the picked clock replaces CATAN_TURN_TIMEOUT for the turn deadline (plus the grace),
// and its expiry auto-plays the seat exactly as the default does. ARCHITECTURE §6.0.
func TestOwnerTurnClockAutoPlays(t *testing.T) {
	h := newHarness(t, nil)
	number := startWithClock(t, h, 45)
	seat := h.seatOf(number, "ada")
	ada := h.user("ada").ID
	h.craft(number, func(s game.State) game.State { return turnTo(t, throughSetup(t, s), seat) })
	gs := h.n.lastState(t, ada)
	if tm := timerOf(t, gs); tm.Kind != wire.TimerTurn || !tm.DeadlineAt.Equal(gs.ServerTime.Add(45*time.Second+grace)) {
		t.Fatalf("turn timer %+v at %v", tm, gs.ServerTime)
	}
	h.run(45*time.Second + grace - time.Millisecond)
	if s := h.state(number); s.Phase != game.PhasePreRoll || s.CurrentSeat != seat {
		t.Fatal("auto-played before the picked deadline")
	}
	h.run(2 * time.Millisecond)
	gs = h.n.lastState(t, ada)
	if len(gs.Events) == 0 || gs.Events[0].Type != EvAutoPlayed || !gs.View.Players[seat].AutoPlayed {
		t.Fatalf("auto-play push: events %+v", gs.Events)
	}
}

// TestOwnerTurnClockOnTakeBack: an auto-played human who acts again gets a fresh clock of the game's own length.
// The turn starts in main after a fixed non-seven roll, so the one server move before ada acts never needs a robber.
func TestOwnerTurnClockOnTakeBack(t *testing.T) {
	h := newHarness(t, func(o *Options) { o.Timers.BotDelay = 10 * time.Second })
	number := startWithClock(t, h, 40)
	seat := h.seatOf(number, "ada")
	h.craft(number, func(s game.State) game.State {
		s = mustApply(t, turnTo(t, throughSetup(t, s), seat), game.Action{Type: game.ActRoll, Seat: seat,
			Dice: [2]int{2, 2}})
		return give(s, seat, game.Hand{8, 8, 8, 8, 8})
	})
	h.run(40*time.Second + grace) // clock out: one server move at once, the next one only after 10s
	gs := h.n.lastState(t, h.user("ada").ID)
	if !gs.View.Players[seat].AutoPlayed || gs.View.CurrentSeat != seat {
		t.Fatalf("not auto-played at the picked deadline: %+v", gs.View.Players[seat])
	}
	gs, err := h.act(number, "ada", game.Action{Type: game.ActBankTrade, GiveOne: game.Brick, GetOne: game.Ore})
	if err != nil {
		t.Fatal(err)
	}
	if tm := timerOf(t, gs); tm.Kind != wire.TimerTurn || !tm.DeadlineAt.Equal(gs.ServerTime.Add(40*time.Second+grace)) {
		t.Fatalf("taken-back timer %+v at %v", tm, gs.ServerTime)
	}
}

// TestOwnerTurnClockAtHardCap: a clock as long as the hard cap still pauses for a trade, yet the cap ends the turn
// (end_turn by timeout) before the paused budget could run out, without an auto_played mark. ARCHITECTURE §6.2.
func TestOwnerTurnClockAtHardCap(t *testing.T) {
	h := newHarness(t, func(o *Options) { o.Timers.Trade = 100 * time.Second })
	number := startWithClock(t, h, 180)
	seat := h.seatOf(number, "ada")
	ada := h.user("ada").ID
	t0 := h.clock.Now()
	craftMain(t, h, number, seat, game.Hand{5, 5, 5, 5, 5})
	capAt := t0.Add(180*time.Second + grace)
	if tm := timerOf(t, h.n.lastState(t, ada)); !tm.DeadlineAt.Equal(capAt) || !tm.TurnCapAt.Equal(capAt) {
		t.Fatalf("a full-cap turn clock %+v, cap %v", tm, capAt)
	}
	h.run(10 * time.Second)
	propose := game.Action{Type: game.ActProposeTrade, Give: game.Counts{game.Brick: 1}, Get: game.Counts{game.Wool: 1}}
	if _, err := h.act(number, "ada", propose); err != nil {
		t.Fatal(err)
	}
	h.runUntil(200*time.Second, func() bool { return h.state(number).CurrentSeat != seat })
	if now := h.clock.Now(); now.Before(capAt) || now.After(capAt.Add(time.Second)) {
		t.Fatalf("turn ended at %v, cap %v", now.Sub(t0), capAt.Sub(t0))
	}
	last := lastAction(h, number)
	var a game.Action
	mustUnmarshal(t, last.Action, &a)
	if last.Actor != store.ActorTimeout || last.Seat != seat || a.Type != game.ActEndTurn {
		t.Fatalf("cap move %+v %s", last, a.Type)
	}
	for _, m := range h.n.all(ada) {
		if gs, ok := m.data.(wire.GameState); ok && slices.ContainsFunc(gs.Events,
			func(e game.Event) bool { return e.Type == EvAutoPlayed }) {
			t.Fatal("the cap, not the turn clock, ended the turn: no auto_played expected")
		}
	}
}

// TestTurnClockSurvivesRestart: a picked clock is stored with the game and resumes unchanged under a server whose
// default differs; a game started without a pick follows the restarted server's default, as before 1.1.0.
func TestTurnClockSurvivesRestart(t *testing.T) {
	h := newHarness(t, nil)
	picked := startWithClock(t, h, 45)
	plain := h.create("bob", 3)
	h.start("bob", plain)
	h.m.Shutdown()

	restarted := defaultTimers
	restarted.Turn = 75 * time.Second
	h.n = newNotifier()
	h.m = NewManager(h.st, h.n, Options{Timers: restarted, Clock: h.clock},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(h.m.Shutdown)
	if err := h.m.Load(bg); err != nil {
		t.Fatal(err)
	}
	h.settle()
	for number, want := range map[string]int{picked: 45, plain: 75} {
		owner := map[string]string{picked: "ada", plain: "bob"}[number]
		if r, err := h.m.Get(bg, h.user(owner).ID, number); err != nil || r.TurnSeconds != want {
			t.Fatalf("room %s after restart: turn_seconds %d %v, want %d", number, r.TurnSeconds, err, want)
		}
		seat := h.seatOf(number, owner)
		h.craft(number, func(s game.State) game.State { return turnTo(t, throughSetup(t, s), seat) })
		gs := h.n.lastState(t, h.user(owner).ID)
		d := time.Duration(want) * time.Second
		if tm := timerOf(t, gs); gs.View.TurnSeconds != want || !tm.DeadlineAt.Equal(gs.ServerTime.Add(d+grace)) {
			t.Fatalf("room %s after restart: view %d s, timer %+v", number, gs.View.TurnSeconds, tm)
		}
	}
}
