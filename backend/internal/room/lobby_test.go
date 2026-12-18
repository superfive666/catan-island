package room

import (
	"errors"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

func TestCreateValidatesAndOneActiveRoom(t *testing.T) {
	h := newHarness(t, nil)
	ada := h.user("ada")
	for _, p := range []CreateParams{{MaxPlayers: 2, MaxRounds: 60}, {MaxPlayers: 5, MaxRounds: 60},
		{MaxPlayers: 4, MaxRounds: 19}, {MaxPlayers: 4, MaxRounds: 101}, {MaxPlayers: 4, MaxRounds: 60,
			Password: "12345a"}} {
		if _, err := h.m.Create(bg, ada, p); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%+v: %v", p, err)
		}
	}
	r, err := h.m.Create(bg, ada, CreateParams{MaxPlayers: 3, MaxRounds: 20, Password: "042917"})
	if err != nil {
		t.Fatal(err)
	}
	if !ValidNumber(r.Number) || !r.HasPassword || r.Status != store.RoomOpen || len(r.Seats) != 3 ||
		r.Seats[0].Kind != store.SeatHuman || r.Seats[0].UserID != ada.ID || r.Seats[1].Kind != "empty" {
		t.Fatalf("room %+v", r)
	}
	if _, err := h.m.Create(bg, ada, CreateParams{MaxPlayers: 4, MaxRounds: 60}); !errors.Is(err,
		ErrAlreadyInRoom) {
		t.Fatalf("second room: %v", err)
	}
	if cur, err := h.m.Current(bg, ada.ID); err != nil || cur.Number != r.Number {
		t.Fatalf("current: %+v %v", cur, err)
	}
	if _, err := h.m.Current(bg, h.user("bob").ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("current without room: %v", err)
	}
}

// TestNonMembersSeeNothing: every room-scoped call answers a non-member exactly like a missing room.
func TestNonMembersSeeNothing(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 4)
	eve := h.user("eve").ID
	calls := map[string]func(n string) error{
		"get":    func(n string) error { _, err := h.m.Get(bg, eve, n); return err },
		"leave":  func(n string) error { return h.m.Leave(bg, eve, n) },
		"bots":   func(n string) error { _, err := h.m.AddBot(bg, eve, n); return err },
		"remove": func(n string) error { _, err := h.m.RemoveBot(bg, eve, n, 1); return err },
		"start":  func(n string) error { _, err := h.m.Start(bg, eve, n, StartParams{}); return err },
		"game":   func(n string) error { _, err := h.m.Game(bg, eve, n); return err },
		"act": func(n string) error {
			_, err := h.m.Act(bg, eve, n, func(int) (int, game.Action, error) {
				t.Fatal("decoded a non-member's body")
				return 0, game.Action{}, nil
			})
			return err
		},
	}
	for name, call := range calls {
		for _, n := range []string{number, "999999", "abc"} {
			if err := call(n); !errors.Is(err, ErrNotFound) {
				t.Errorf("%s %s: %v", name, n, err)
			}
		}
	}
}

func TestJoinPasswordAndLimits(t *testing.T) {
	h := newHarness(t, nil)
	r, err := h.m.Create(bg, h.user("ada"), CreateParams{MaxPlayers: 3, MaxRounds: 60, Password: "042917"})
	if err != nil {
		t.Fatal(err)
	}
	bob := h.user("bob")
	for range 5 {
		if _, err := h.m.Join(bg, bob, r.Number, "000000"); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("wrong password: %v", err)
		}
	}
	if _, err := h.m.Join(bg, bob, r.Number, "042917"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("sixth attempt: %v", err)
	}
	h.run(11 * time.Minute) // the window slides
	got, err := h.m.Join(bg, bob, r.Number, "042917")
	if err != nil || got.Seats[1].UserID != bob.ID {
		t.Fatalf("join: %+v %v", got, err)
	}
	if _, err := h.m.Join(bg, bob, r.Number, ""); err != nil {
		t.Fatalf("join is idempotent for members: %v", err)
	}
	if _, err := h.m.Join(bg, h.user("cyd"), r.Number, "042917"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.Join(bg, h.user("dee"), r.Number, "042917"); !errors.Is(err, ErrRoomFull) {
		t.Fatalf("full: %v", err)
	}
	other := h.create("eve", 4)
	if _, err := h.m.Join(bg, bob, other, ""); !errors.Is(err, ErrAlreadyInRoom) {
		t.Fatalf("second room: %v", err)
	}
	room := h.n.last(t, h.user("ada").ID, MsgRoomState).(Room)
	if len(room.Seats) != 3 || room.Seats[2].Nickname != "cyd" {
		t.Fatalf("room.state %+v", room)
	}
}

func TestOwnerRoutesAndLeave(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 4, "bob")
	ada, bob := h.user("ada").ID, h.user("bob").ID
	if _, err := h.m.AddBot(bg, bob, number); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-owner add bot: %v", err)
	}
	if _, err := h.m.Start(bg, bob, number, StartParams{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-owner start: %v", err)
	}
	r, err := h.m.AddBot(bg, ada, number)
	if err != nil || r.Seats[2].Kind != store.SeatBot || r.Seats[2].Nickname != "Bot 2" {
		t.Fatalf("add bot: %+v %v", r, err)
	}
	if _, err := h.m.RemoveBot(bg, ada, number, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("remove a human: %v", err)
	}
	if r, err = h.m.RemoveBot(bg, ada, number, 2); err != nil || r.Seats[2].Kind != "empty" {
		t.Fatalf("remove bot: %+v %v", r, err)
	}
	if err := h.m.Leave(bg, bob, number); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.Get(bg, bob, number); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after leaving: %v", err)
	}
	if err := h.m.Leave(bg, ada, number); err != nil {
		t.Fatal(err)
	}
	closed := h.n.last(t, ada, MsgRoomClosed).(wire.RoomClosed)
	if closed.Reason != ReasonOwnerLeft || closed.Result != nil {
		t.Fatalf("room.closed %+v", closed)
	}
	if _, err := h.m.Create(bg, h.user("ada"), CreateParams{MaxPlayers: 4, MaxRounds: 60}); err != nil {
		t.Fatalf("owner freed: %v", err)
	}
}

func TestIdleRoomsAreReaped(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 4)
	h.run(29 * time.Minute)
	h.m.ReapIdle()
	h.settle()
	if _, err := h.m.Get(bg, h.user("ada").ID, number); err != nil {
		t.Fatalf("reaped early: %v", err)
	}
	h.run(2 * time.Minute)
	h.m.ReapIdle()
	h.settle()
	if _, err := h.m.Get(bg, h.user("ada").ID, number); !errors.Is(err, ErrNotFound) {
		t.Fatalf("idle room kept: %v", err)
	}
	if c := h.n.last(t, h.user("ada").ID, MsgRoomClosed).(wire.RoomClosed); c.Reason != ReasonIdle {
		t.Fatalf("reason %s", c.Reason)
	}
}
