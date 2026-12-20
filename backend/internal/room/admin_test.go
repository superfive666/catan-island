package room

import (
	"errors"
	"testing"

	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

var errOperator = errors.New("operator quarantine")

// TestAdminSnapshot (A-40): live rooms list public fields only, newest first, with counts per kind.
func TestAdminSnapshot(t *testing.T) {
	h := newHarness(t, nil)
	if got := h.m.AdminSnapshot(bg); len(got) != 0 {
		t.Fatalf("empty server: %+v", got)
	}
	open := h.create("ada", 3, "bob")
	playing := h.create("cyd", 3, "dan")
	h.start("cyd", playing)
	bob := h.user("bob").ID
	h.n.mu.Lock()
	h.n.connected[bob] = true
	h.n.mu.Unlock()

	rooms := h.m.AdminSnapshot(bg)
	if len(rooms) != 2 {
		t.Fatalf("rooms: %+v", rooms)
	}
	byNumber := map[string]AdminRoom{rooms[0].Number: rooms[0], rooms[1].Number: rooms[1]}
	o, p := byNumber[open], byNumber[playing]
	if o.Status != store.RoomOpen || o.Game != nil || o.OwnerNickname != "ada" || len(o.Seats) != 2 ||
		!o.Seats[1].Online || o.Seats[0].Online || o.CreatedAt.IsZero() {
		t.Fatalf("open room: %+v", o)
	}
	if p.Status != store.RoomPlaying || p.Game == nil || p.Game.ID == 0 || len(p.Game.PublicVP) != 3 ||
		len(p.Seats) != 3 || p.Seats[2].Kind != store.SeatBot {
		t.Fatalf("playing room: %+v %+v", p, p.Game)
	}
	c := h.m.AdminCounts(bg)
	if c != (AdminCounts{Open: 1, Playing: 1, HumansSeated: 4, BotsSeated: 1}) {
		t.Fatalf("counts: %+v", c)
	}
}

// TestAdminQuarantine (A-41/43): an operator quarantine abandons the game and tells members; an unknown or
// malformed number is not found.
func TestAdminQuarantine(t *testing.T) {
	h := newHarness(t, nil)
	number := h.create("ada", 3, "bob")
	h.start("ada", number)
	gameID, err := h.m.AdminQuarantine(bg, number, errOperator)
	if err != nil || gameID == 0 {
		t.Fatalf("quarantine: %d %v", gameID, err)
	}
	h.settle()
	if c := h.n.last(t, h.user("bob").ID, MsgRoomClosed).(wire.RoomClosed); c.Reason != ReasonQuarantined {
		t.Fatalf("closed: %+v", c)
	}
	if len(h.m.AdminSnapshot(bg)) != 0 {
		t.Fatal("quarantined room still live")
	}
	for _, bad := range []string{number, "999999", "abc", ""} {
		if _, err := h.m.AdminQuarantine(bg, bad, errOperator); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	open := h.create("cyd", 3)
	if id, err := h.m.AdminQuarantine(bg, open, errOperator); err != nil || id != 0 {
		t.Fatalf("open room quarantine: %d %v", id, err)
	}
}

// TestAdminLeave (A-42): removing a user follows the player's leave semantics; the prediction matches.
func TestAdminLeave(t *testing.T) {
	cases := []struct {
		name    string
		players []string
		start   bool
		target  string
		effect  string
		live    int
	}{
		{"guest in lobby", []string{"ada", "bob"}, false, "bob", EffectSeatRemoved, 1},
		{"owner in lobby", []string{"ada", "bob"}, false, "ada", EffectRoomClosed, 0},
		{"one of two humans in game", []string{"ada", "bob"}, true, "bob", EffectSeatToBot, 1},
		{"last human in game", []string{"ada"}, true, "ada", EffectRoomClosed, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, nil)
			number := h.create(tc.players[0], 3, tc.players[1:]...)
			if tc.start {
				h.start(tc.players[0], number)
			}
			id := h.user(tc.target).ID
			if n, e := h.m.AdminLeaveEffect(bg, id); n != number || e != tc.effect {
				t.Fatalf("prediction %q %q", n, e)
			}
			n, e, err := h.m.AdminLeave(bg, id)
			if err != nil || n != number || e != tc.effect {
				t.Fatalf("leave %q %q %v", n, e, err)
			}
			h.settle()
			if got := len(h.m.AdminSnapshot(bg)); got != tc.live {
				t.Fatalf("live rooms %d", got)
			}
			if _, ok := h.m.UserRoomNumber(id); ok {
				t.Fatal("user still seated")
			}
			if n, e, err := h.m.AdminLeave(bg, id); err != nil || n != "" || e != EffectNone {
				t.Fatalf("second leave %q %q %v", n, e, err)
			}
		})
	}
}
