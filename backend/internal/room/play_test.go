package room

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/store/storetest"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

// TestActionCheckOrder: 404 (no game), 400 (body), 409 (version), then the engine's not_your_turn and rule codes;
// every rejection leaves the game unchanged. ARCHITECTURE §5.
func TestActionCheckOrder(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3, "bob")
	if _, err := h.act(number, "ada", game.Action{Type: game.ActRoll}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no game yet: %v", err)
	}
	h.start("ada", number)
	adaSeat, bobSeat := h.seatOf(number, "ada"), h.seatOf(number, "bob")
	h.craft(number, func(s game.State) game.State { return turnTo(t, throughSetup(t, s), adaSeat) })
	v := h.state(number).Version
	bad := errors.New("malformed")
	if _, err := h.m.Act(bg, h.user("ada").ID, number, func(int) (int, game.Action, error) {
		return 0, game.Action{}, bad
	}); !errors.Is(err, bad) {
		t.Fatalf("decode error: %v", err)
	}
	if _, err := h.m.Act(bg, h.user("ada").ID, number, func(int) (int, game.Action, error) {
		return v - 1, game.Action{Type: game.ActRoll}, nil
	}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale version: %v", err)
	}
	if _, err := h.act(number, "bob", game.Action{Type: game.ActRoll}); game.ErrorCode(err) != game.CodeNotYourTurn {
		t.Fatalf("bob out of turn: %v", err)
	}
	if _, err := h.act(number, "ada", game.Action{Type: game.ActEndTurn}); game.ErrorCode(err) !=
		game.CodeIllegalAction {
		t.Fatalf("end turn before rolling: %v", err)
	}
	if h.state(number).Version != v {
		t.Fatal("a rejected action changed the game")
	}
	// The seat comes from the session: a decoder naming another seat cannot act for it.
	gs, err := h.m.Act(bg, h.user("ada").ID, number, func(int) (int, game.Action, error) {
		return v, game.Action{Type: game.ActRoll, Seat: bobSeat, Dice: [2]int{6, 6}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var logged game.Action
	mustUnmarshal(t, lastAction(h, number).Action, &logged)
	if logged.Seat != adaSeat || lastAction(h, number).Actor != store.ActorHuman || gs.Version != v+1 {
		t.Fatalf("logged %+v", logged)
	}
}

// TestViewsNeverLeak: every push to a seat hides the other hands and development cards and never carries the
// deck order; stolen and bought-card events are redacted for bystanders. GAME-RULES §11, SECURITY.md §1.
func TestViewsNeverLeak(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 4, "bob")
	h.start("ada", number)
	h.run(20 * time.Minute)
	for _, name := range []string{"ada", "bob"} {
		u := h.user(name)
		seat := h.seatOf(number, name)
		pushes := 0
		for _, msg := range h.n.all(u.ID) {
			gs, ok := msg.data.(wire.GameState)
			if !ok {
				continue
			}
			pushes++
			raw := asJSON(t, gs)
			if bytes.Contains([]byte(raw), []byte("dev_deck\"")) {
				t.Fatalf("deck order in a push: %s", raw)
			}
			for _, p := range gs.View.Players {
				if p.Seat != seat && gs.View.Phase != game.PhaseGameOver && (p.Resources != nil || p.DevCards != nil ||
					p.VP != nil) {
					t.Fatalf("%s sees seat %d's hidden hand", name, p.Seat)
				}
			}
			for _, ev := range gs.Events {
				if ev.Type == game.EvStolen && *ev.Seat != seat && *ev.ToSeat != seat && ev.Resource != "" {
					t.Fatalf("%s sees a stolen resource", name)
				}
				if ev.Type == game.EvDevCardBought && *ev.Seat != seat && ev.Card != "" {
					t.Fatalf("%s sees a bought card", name)
				}
			}
		}
		if pushes < 20 {
			t.Fatalf("%s got only %d game.state pushes", name, pushes)
		}
	}
}

// TestLeaveRunningGame: a human who leaves is replaced by a bot for good and freed; when nobody human is left the
// game is abandoned with no records. GAME-RULES §10, ARCHITECTURE §7.
func TestLeaveRunningGame(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3, "bob")
	h.start("ada", number)
	ada, bob := h.user("ada").ID, h.user("bob").ID
	bobSeat := h.seatOf(number, "bob")
	if err := h.m.Leave(bg, bob, number); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if _, err := h.m.Game(bg, bob, number); !errors.Is(err, ErrNotFound) {
		t.Fatalf("leaver still a member: %v", err)
	}
	gs := h.n.lastState(t, ada)
	if p := gs.View.Players[bobSeat]; p.Kind != wire.Bot || p.Name != "bob" {
		t.Fatalf("leaver's seat %+v", p)
	}
	if r := h.n.last(t, ada, MsgRoomState).(Room); r.Seats[bobSeat].Kind != store.SeatBot {
		t.Fatalf("room seat %+v", r.Seats[bobSeat])
	}
	other, err := h.m.Create(bg, h.user("bob"), CreateParams{MaxPlayers: 4, MaxRounds: 60})
	if err != nil {
		t.Fatalf("leaver not freed: %v", err)
	}
	if _, err := h.m.Join(bg, h.user("bob"), number, ""); !errors.Is(err, ErrAlreadyInRoom) {
		t.Fatalf("rejoin: %v", err)
	}
	if err := h.m.Leave(bg, bob, other.Number); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.Join(bg, h.user("bob"), number, ""); !errors.Is(err, ErrRoomNotOpen) {
		t.Fatalf("a leaver can never take the seat back: %v", err)
	}
	h.run(5 * time.Minute) // the game goes on with bob's seat bot-played
	if err := h.m.Leave(bg, ada, number); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.room(number); !errors.Is(err, ErrNotFound) {
		t.Fatal("room still active after the last human left")
	}
	for _, name := range []string{"ada", "bob"} {
		if u, _ := h.st.GetUser(bg, h.user(name).ID); u.GamesPlayed != 0 {
			t.Fatalf("abandoned game recorded for %s", name)
		}
	}
}

// playToEnd runs the room's clocks until the game is over and the room closed.
func playToEnd(t *testing.T, h *harness, number string) wire.RoomClosed {
	t.Helper()
	for range 20 {
		if _, err := h.m.room(number); errors.Is(err, ErrNotFound) {
			break
		}
		h.run(2 * time.Hour)
	}
	if _, err := h.m.room(number); !errors.Is(err, ErrNotFound) {
		t.Fatalf("room %s never finished", number)
	}
	return h.n.last(t, h.user("ada").ID, MsgRoomClosed).(wire.RoomClosed)
}

// TestFullGameRecords: a human (never acting, so played by the clocks) and bots finish a game; the final
// game.state precedes room.closed with the result, the replay check passes and the records are written.
// GAME-RULES §10, ARCHITECTURE §7.
func TestFullGameRecords(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 4, "bob")
	h.start("ada", number)
	adaSeat := h.seatOf(number, "ada")
	closed := playToEnd(t, h, number)
	if closed.Reason != ReasonFinished || closed.Result == nil {
		t.Fatalf("room.closed %+v", closed)
	}
	final := h.n.lastState(t, h.user("ada").ID)
	if final.View.Phase != game.PhaseGameOver || final.View.Timer != nil || final.View.WinnerSeat == nil ||
		*final.View.WinnerSeat != closed.Result.WinnerSeat {
		t.Fatalf("final view phase %s timer %v", final.View.Phase, final.View.Timer)
	}
	for _, p := range final.View.Players {
		if p.Resources == nil || p.VP == nil {
			t.Fatal("hands are revealed at game_over")
		}
	}
	ada, _ := h.st.GetUser(bg, h.user("ada").ID)
	bob, _ := h.st.GetUser(bg, h.user("bob").ID)
	if ada.GamesPlayed != 1 || bob.GamesPlayed != 1 || ada.Wins+bob.Wins > 1 ||
		(closed.Result.WinnerSeat == adaSeat) != (ada.Wins == 1) || ada.Wins+ada.Losses != 1 {
		t.Fatalf("records ada %+v bob %+v (winner seat %d)", ada, bob, closed.Result.WinnerSeat)
	}
	if _, err := h.m.Create(bg, h.user("ada"), CreateParams{MaxPlayers: 4, MaxRounds: 60}); err != nil {
		t.Fatalf("seat not freed: %v", err)
	}
}

// TestRestartResumes: a manager stopped mid-game (as on a crash: every applied action is already persisted) is
// replaced by a new one on the same database; Load restores the identical state with fresh clocks and the game
// finishes with a passing replay check. ARCHITECTURE §7.
func TestRestartResumes(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3)
	h.start("ada", number)
	h.run(10 * time.Minute)
	before := asJSON(t, h.state(number))
	h.m.Shutdown()

	st2 := storetest.OpenWith(t, h.opts) // a new process on the same database
	h.st = st2
	h.n = newNotifier()
	h.m = NewManager(st2, h.n, Options{Timers: defaultTimers, Clock: h.clock},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(h.m.Shutdown)
	if err := h.m.Load(bg); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if after := asJSON(t, h.state(number)); after != before {
		t.Fatal("restored state differs from the state before the restart")
	}
	if gs := h.n.lastState(t, h.user("ada").ID); gs.View.Timer == nil {
		t.Fatal("no clock after resume")
	}
	if closed := playToEnd(t, h, number); closed.Reason != ReasonFinished {
		t.Fatalf("room.closed %+v", closed)
	}
	if u, _ := st2.GetUser(bg, h.user("ada").ID); u.GamesPlayed != 1 {
		t.Fatal("no records after a resumed game: the replay check failed")
	}
}

// TestCorruptGameIsQuarantined: a playing room whose snapshot cannot be decoded is closed at startup, its game
// abandoned and its rows kept; the server still starts.
func TestCorruptGameIsQuarantined(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3)
	h.start("ada", number)
	var gameID, roomID int64
	var version int
	h.onActor(number, func(a *actor) { gameID, roomID, version = a.g.id, a.room.ID, a.g.state.Version })
	h.m.Shutdown()
	if err := h.st.AppendAction(bg, store.ActionRecord{GameID: gameID, Version: version + 1, Seat: 0,
		Actor: store.ActorHuman, Action: []byte(`{}`), State: []byte(`{"broken`)}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(h.st, newNotifier(), Options{Timers: defaultTimers, Clock: h.clock},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(m.Shutdown)
	if err := m.Load(bg); err != nil {
		t.Fatal(err)
	}
	if m.ActiveRooms() != 0 {
		t.Fatal("corrupt room loaded")
	}
	g, err := h.st.GameByRoom(bg, roomID)
	if err != nil || g.Status != store.GameAbandoned || string(g.State) != `{"broken` {
		t.Fatalf("quarantined game %+v %v", g.Status, err)
	}
}

// TestActorPanicQuarantines: a panic inside a room's actor closes that room as quarantined (game abandoned, no
// records, rows kept) instead of freezing its players or taking the server down. ARCHITECTURE §6.1, §7.
func TestActorPanicQuarantines(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3)
	h.start("ada", number)
	a, err := h.m.room(number)
	if err != nil {
		t.Fatal(err)
	}
	roomID := a.room.ID
	if err := a.call(bg, func() error { panic("injected") }); !errors.Is(err, errPanicked) {
		t.Fatalf("call after a panic: %v", err)
	}
	h.settle()
	for range 1000 {
		if _, err := h.m.room(number); errors.Is(err, ErrNotFound) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := h.m.room(number); !errors.Is(err, ErrNotFound) {
		t.Fatal("room still active after an actor panic")
	}
	if c := h.n.last(t, h.user("ada").ID, MsgRoomClosed).(wire.RoomClosed); c.Reason != ReasonQuarantined ||
		c.Result != nil {
		t.Fatalf("room.closed %+v", c)
	}
	if g, err := h.st.GameByRoom(bg, roomID); err != nil || g.Status != store.GameAbandoned {
		t.Fatalf("game %+v %v", g.Status, err)
	}
	if _, err := h.m.Create(bg, h.user("ada"), CreateParams{MaxPlayers: 4, MaxRounds: 60}); err != nil {
		t.Fatalf("ada not freed: %v", err)
	}
}

// TestOwnerLeavesRunningGame: the owner leaving a running game does not end it while another human plays; the
// owner is freed at once (the regression: 409 already_in_room on create) and the role passes to that human. The
// owner's loss is still recorded at the end, even if their bot-played seat wins (that win is a bot's). ARCHITECTURE
// §7, GAME-RULES §10.
func TestOwnerLeavesRunningGame(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3, "bob")
	h.start("ada", number)
	ada, bob := h.user("ada").ID, h.user("bob").ID
	if err := h.m.Leave(bg, ada, number); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.Game(bg, bob, number); err != nil {
		t.Fatalf("the game ended with the owner: %v", err)
	}
	if r := h.n.last(t, bob, MsgRoomState).(Room); r.OwnerID != bob {
		t.Fatalf("owner after leave %d, want bob %d", r.OwnerID, bob)
	}
	if _, err := h.m.Current(bg, ada); !errors.Is(err, ErrNotFound) {
		t.Fatalf("leaver still has a current room: %v", err)
	}
	other, err := h.m.Create(bg, h.user("ada"), CreateParams{MaxPlayers: 4, MaxRounds: 60})
	if err != nil {
		t.Fatalf("owner not freed: %v", err)
	}
	if cur, err := h.m.Current(bg, ada); err != nil || cur.Number != other.Number || cur.OwnerID != ada {
		t.Fatalf("current room %+v %v", cur, err)
	}
	if err := h.m.Leave(bg, ada, other.Number); err != nil {
		t.Fatal(err)
	}
	h.users["ada"] = h.user("bob") // playToEnd reads the closing message of the remaining member
	if closed := playToEnd(t, h, number); closed.Reason != ReasonFinished {
		t.Fatalf("room.closed %+v", closed)
	}
	delete(h.users, "ada")
	ua, _ := h.st.GetUser(bg, ada)
	ub, _ := h.st.GetUser(bg, bob)
	if ua.GamesPlayed != 1 || ua.Wins != 0 || ua.Losses != 1 || ub.GamesPlayed != 1 || ub.Wins+ub.Losses != 1 {
		t.Fatalf("records ada %+v bob %+v", ua, ub)
	}
}

// TestOwnerRoleAfterLeave: the role passes to the remaining human seated earliest, survives a restart, and the new
// owner has exactly an owner's rights: owner routes answer 409 room_not_open in a running game, not 403, while
// other members still get 403 and the leaver 404. The last human out abandons the game and is freed too.
func TestOwnerRoleAfterLeave(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 4, "bob", "cyd")
	h.start("ada", number)
	ada, bob, cyd := h.user("ada").ID, h.user("bob").ID, h.user("cyd").ID
	var roomID int64
	h.onActor(number, func(a *actor) { roomID = a.room.ID })
	if err := h.m.Leave(bg, ada, number); err != nil {
		t.Fatal(err)
	}
	h.settle()

	h.m.Shutdown() // the transfer is persisted: a new process sees bob as owner
	h.n = newNotifier()
	h.m = NewManager(h.st, h.n, Options{Timers: defaultTimers, Clock: h.clock},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(h.m.Shutdown)
	if err := h.m.Load(bg); err != nil {
		t.Fatal(err)
	}
	if r, err := h.m.Get(bg, cyd, number); err != nil || r.OwnerID != bob {
		t.Fatalf("owner after restart %+v %v", r.OwnerID, err)
	}
	for who, want := range map[int64]error{bob: ErrRoomNotOpen, cyd: ErrForbidden, ada: ErrNotFound} {
		if _, err := h.m.AddBot(bg, who, number); !errors.Is(err, want) {
			t.Fatalf("add bot by %d: %v, want %v", who, err, want)
		}
		if _, err := h.m.Start(bg, who, number, StartParams{}); !errors.Is(err, want) {
			t.Fatalf("start by %d: %v, want %v", who, err, want)
		}
	}

	if err := h.m.Leave(bg, bob, number); err != nil {
		t.Fatal(err)
	}
	if r := h.n.last(t, cyd, MsgRoomState).(Room); r.OwnerID != cyd {
		t.Fatalf("second transfer: owner %d, want cyd %d", r.OwnerID, cyd)
	}
	if err := h.m.Leave(bg, cyd, number); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.room(number); !errors.Is(err, ErrNotFound) {
		t.Fatal("room still active after the last human left")
	}
	if g, err := h.st.GameByRoom(bg, roomID); err != nil || g.Status != store.GameAbandoned {
		t.Fatalf("game %+v %v", g.Status, err)
	}
	for _, name := range []string{"ada", "bob", "cyd"} {
		if u, _ := h.st.GetUser(bg, h.user(name).ID); u.GamesPlayed != 0 {
			t.Fatalf("abandoned game recorded for %s", name)
		}
		if _, err := h.m.Create(bg, h.user(name), CreateParams{MaxPlayers: 4, MaxRounds: 60}); err != nil {
			t.Fatalf("%s not freed: %v", name, err)
		}
	}
}
