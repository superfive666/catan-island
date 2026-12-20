package room

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/superfive666/catan-island/backend/internal/store"
)

// Operator entry points (docs/ADMIN-DESIGN.md §7.3, §7.4): thin wrappers over the actor that read public fields
// only and reuse the player lifecycle (leave) and the quarantine path. Hands, development cards and the deck are
// never copied out.

// Room effects of removing a user (AdminModerationResult.effects.room_effect).
const (
	EffectNone        = "none"
	EffectSeatRemoved = "seat_removed"
	EffectRoomClosed  = "room_closed"
	EffectSeatToBot   = "seat_to_bot"
	EffectError       = "error"
)

// adminCallTimeout bounds each actor visit of a snapshot.
const adminCallTimeout = 5 * time.Second

// AdminRoom is the operator's view of a live room: public fields only.
type AdminRoom struct {
	Number        string
	Status        string
	HasPassword   bool
	MaxPlayers    int
	MaxRounds     int
	OwnerID       int64
	OwnerNickname string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Seats         []AdminSeat
	Game          *AdminGame // nil for an open room
}

// AdminSeat is one occupied seat. Online is meaningful for humans who still hold the seat.
type AdminSeat struct {
	Seat     int
	Kind     string
	UserID   int64
	Nickname string
	BotName  string
	LeftGame bool
	Online   bool
}

// AdminGame is the public progress of a running game; PublicVP has one entry per seat (VP cards excluded).
type AdminGame struct {
	ID          int64
	Phase       string
	Round       int
	CurrentSeat int
	Version     int
	PublicVP    []int
}

// AdminCounts are the live totals the overview and the ops sampler show.
type AdminCounts struct {
	Open         int
	Playing      int
	HumansSeated int
	BotsSeated   int
}

// AdminSnapshot visits every live room and copies its public fields, newest activity first. Rooms that stop while
// being visited are skipped.
func (m *Manager) AdminSnapshot(ctx context.Context) []AdminRoom {
	out := []AdminRoom{}
	for _, a := range m.actors() {
		var r AdminRoom
		cctx, cancel := context.WithTimeout(ctx, adminCallTimeout)
		err := a.call(cctx, func() error {
			r = a.adminView()
			return nil
		})
		cancel()
		if err == nil {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].Number < out[j].Number
	})
	return out
}

// AdminCounts totals the snapshot: rooms open and playing, humans holding a seat and bot-played seats.
func (m *Manager) AdminCounts(ctx context.Context) AdminCounts {
	var c AdminCounts
	for _, r := range m.AdminSnapshot(ctx) {
		if r.Status == store.RoomPlaying {
			c.Playing++
		} else {
			c.Open++
		}
		for _, s := range r.Seats {
			if s.Kind == store.SeatHuman && !s.LeftGame {
				c.HumansSeated++
			} else {
				c.BotsSeated++
			}
		}
	}
	return c
}

func (a *actor) adminView() AdminRoom {
	r := AdminRoom{Number: a.room.Number, Status: a.room.Status, HasPassword: a.room.PasswordHash != "",
		MaxPlayers: a.room.MaxPlayers, MaxRounds: a.room.MaxRounds, OwnerID: a.room.OwnerID,
		CreatedAt: a.room.CreatedAt, UpdatedAt: a.room.UpdatedAt, Seats: []AdminSeat{}}
	for _, s := range a.room.Seats {
		seat := AdminSeat{Seat: s.Seat, Kind: s.Kind, UserID: s.UserID, Nickname: s.Nickname, BotName: s.BotName,
			LeftGame: s.LeftGame}
		if s.Kind == store.SeatHuman && !s.LeftGame {
			seat.Online = a.m.notify.Connected(s.UserID)
		}
		if s.Kind == store.SeatHuman && s.UserID == a.room.OwnerID {
			r.OwnerNickname = s.Nickname
		}
		r.Seats = append(r.Seats, seat)
	}
	sort.Slice(r.Seats, func(i, j int) bool { return r.Seats[i].Seat < r.Seats[j].Seat })
	if a.g != nil {
		st := a.g.state
		g := &AdminGame{ID: a.g.id, Phase: string(st.Phase), Round: st.Round, CurrentSeat: st.CurrentSeat,
			Version: st.Version, PublicVP: make([]int, len(st.Players))}
		for i := range st.Players {
			g.PublicVP[i] = st.PublicVP(i)
		}
		r.Game = g
	}
	return r
}

// AdminQuarantine force-closes a live room through the quarantine path: an open room is closed, a running game
// abandoned without records, members get room.closed with reason quarantined. It returns the game id (0 for an open
// room). An unknown or malformed number is ErrNotFound.
func (m *Manager) AdminQuarantine(ctx context.Context, number string, cause error) (int64, error) {
	a, err := m.room(number)
	if err != nil {
		return 0, err
	}
	var gameID int64
	err = a.call(ctx, func() error {
		if a.g != nil {
			gameID = a.g.id
		}
		a.quarantine(cause)
		return nil
	})
	return gameID, err
}

// UserRoomNumber returns the room where the user holds an active seat.
func (m *Manager) UserRoomNumber(userID int64) (string, bool) {
	return m.userRoom(userID)
}

// AdminLeave removes a user from their room with exactly the player's leave semantics and reports what it did to
// the room. A user in no room is a no-op (EffectNone).
func (m *Manager) AdminLeave(ctx context.Context, userID int64) (string, string, error) {
	number, ok := m.userRoom(userID)
	if !ok {
		return "", EffectNone, nil
	}
	effect := EffectNone
	err := m.withMember(ctx, userID, number, func(a *actor, seat int) error {
		effect = a.leaveEffect(userID)
		return a.leave(userID, seat)
	})
	if errors.Is(err, ErrNotFound) { // left (or the room ended) in the meantime
		return "", EffectNone, nil
	}
	if err != nil {
		return number, EffectError, err
	}
	return number, effect, nil
}

// AdminLeaveEffect predicts what removing the user would do to their room, without changing anything.
func (m *Manager) AdminLeaveEffect(ctx context.Context, userID int64) (string, string) {
	number, ok := m.userRoom(userID)
	if !ok {
		return "", EffectNone
	}
	effect := EffectNone
	err := m.withMember(ctx, userID, number, func(a *actor, _ int) error {
		effect = a.leaveEffect(userID)
		return nil
	})
	if err != nil {
		return "", EffectNone
	}
	return number, effect
}

// leaveEffect mirrors leave: a running game turns the seat into a bot unless no other human is left (abandoned);
// in the lobby the owner closes the room and anyone else just frees the seat.
func (a *actor) leaveEffect(userID int64) string {
	if a.room.Status == store.RoomPlaying {
		for _, s := range a.members() {
			if s.UserID != userID {
				return EffectSeatToBot
			}
		}
		return EffectRoomClosed
	}
	if userID == a.room.OwnerID {
		return EffectRoomClosed
	}
	return EffectSeatRemoved
}
