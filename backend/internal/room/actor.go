package room

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"sync"

	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

// actor serializes everything that happens to one room: lobby changes, human actions, bot moves, clock expiries,
// connects and disconnects (ARCHITECTURE §7). All fields below stopOnce are owned by the actor goroutine.
type actor struct {
	m        *Manager
	cmds     chan func()
	quit     chan struct{}
	done     chan struct{} // closed when the goroutine has exited
	stopOnce sync.Once

	room store.Room
	g    *liveGame
}

func newActor(m *Manager, r store.Room) *actor {
	return &actor{m: m, cmds: make(chan func()), quit: make(chan struct{}), done: make(chan struct{}), room: r}
}

func (a *actor) start() {
	go func() {
		defer close(a.done)
		for {
			select {
			case fn := <-a.cmds:
				a.run(fn)
			case <-a.quit:
				if a.g != nil {
					a.g.cancelTimer()
				}
				return
			}
		}
	}()
}

// run executes one command, turning a panic into a quarantine so a bug in one room cannot take the server down or
// leave its players in a frozen game. In-memory state is only committed after it is persisted.
func (a *actor) run(fn func()) {
	defer func() {
		if v := recover(); v != nil {
			a.m.log.Error("room actor panic", "room", a.room.Number, "panic", v, "stack", string(debug.Stack()))
			a.post(func() { a.quarantine(fmt.Errorf("%w: %v", errPanicked, v)) })
		}
	}()
	fn()
}

// stop ends the actor; pending and future calls fail with ErrNotFound. Safe from any goroutine.
func (a *actor) stop() {
	a.stopOnce.Do(func() { close(a.quit) })
}

func (a *actor) stopped() bool {
	select {
	case <-a.quit:
		return true
	default:
		return false
	}
}

// call runs fn on the actor goroutine and returns its error. Once the actor has taken fn, fn always completes and
// delivers its result, even if it panics.
func (a *actor) call(ctx context.Context, fn func() error) error {
	res := make(chan error, 1)
	select {
	case a.cmds <- func() {
		err := errPanicked
		defer func() { res <- err }()
		err = fn()
	}:
	case <-a.quit:
		return ErrNotFound
	case <-ctx.Done():
		return ctx.Err()
	}
	return <-res
}

// send hands fn to the actor and returns once it is taken (or the actor stopped). Clock callbacks and the
// watchdog use it from their own goroutines; never call it from the actor itself.
func (a *actor) send(fn func()) {
	select {
	case a.cmds <- fn:
	case <-a.quit:
	}
}

// post is send without waiting, safe from the actor goroutine itself.
func (a *actor) post(fn func()) {
	a.m.posting.Add(1)
	go func() {
		defer a.m.posting.Add(-1)
		a.send(fn)
	}()
}

// seatOf returns the active seat of a human user, or -1 when they are not a member. A human who left a running
// game is not a member any more and can never act for that seat again (SECURITY.md §3).
func (a *actor) seatOf(userID int64) int {
	for _, s := range a.room.Seats {
		if s.Kind == store.SeatHuman && !s.LeftGame && s.UserID == userID {
			return s.Seat
		}
	}
	return -1
}

func (a *actor) seatIndex(seat int) int {
	return slices.IndexFunc(a.room.Seats, func(s store.Seat) bool { return s.Seat == seat })
}

// members are the users holding an active seat: the recipients of every push.
func (a *actor) members() []store.Seat {
	var out []store.Seat
	for _, s := range a.room.Seats {
		if s.Kind == store.SeatHuman && !s.LeftGame {
			out = append(out, s)
		}
	}
	return out
}

func (a *actor) touch() {
	a.room.UpdatedAt = a.m.opt.Clock.Now()
}

// view is the room as clients see it (contracts Room).
func (a *actor) view() Room {
	r := Room{Number: a.room.Number, Status: a.room.Status, OwnerID: a.room.OwnerID,
		HasPassword: a.room.PasswordHash != "", MaxPlayers: a.room.MaxPlayers, MaxRounds: a.room.MaxRounds,
		Seats: []Seat{}}
	if a.g != nil {
		r.TurnSeconds = wire.Seconds(a.g.turn)
	}
	for i := range a.room.MaxPlayers {
		seat := Seat{Seat: i, Kind: "empty"}
		if j := a.seatIndex(i); j >= 0 {
			s := a.room.Seats[j]
			switch {
			case s.Kind == store.SeatHuman && !s.LeftGame:
				connected := a.m.notify.Connected(s.UserID)
				seat.Kind, seat.UserID, seat.Nickname, seat.Connected = store.SeatHuman, s.UserID, s.Nickname,
					&connected
			case s.Kind == store.SeatHuman:
				seat.Kind, seat.Nickname = store.SeatBot, s.Nickname // left the game: a bot for good
			default:
				seat.Kind, seat.Nickname = store.SeatBot, s.BotName
			}
		}
		r.Seats = append(r.Seats, seat)
	}
	return r
}

func (a *actor) broadcast(msgType string, data any) {
	for _, s := range a.members() {
		a.m.notify.Send(s.UserID, msgType, data)
	}
}

func (a *actor) broadcastRoom() {
	a.broadcast(MsgRoomState, a.view())
}

// connect attaches the user's new socket and queues its snapshot in one actor step, so the socket's first
// room.state and game.state are current and every later push is strictly newer (ARCHITECTURE §8). Broadcasting the
// room delivers the user's room.state and refreshes everyone's presence.
func (a *actor) connect(userID int64, attach func()) {
	attach()
	a.broadcastRoom()
	if seat := a.seatOf(userID); a.g != nil && seat >= 0 {
		a.m.notify.Send(userID, MsgGameState, a.stateFor(seat, nil))
	}
}

func (a *actor) lowestEmptySeat() int {
	for i := range a.room.MaxPlayers {
		if a.seatIndex(i) < 0 {
			return i
		}
	}
	return -1
}

// join seats u. The password and its attempt limit come first, so a caller without the password learns nothing
// else about the room.
func (a *actor) join(u store.User, password string) error {
	if _, ok := a.m.userRoom(u.ID); ok {
		return ErrAlreadyInRoom
	}
	if a.room.PasswordHash != "" {
		if a.m.tooManyFails(u.ID, a.room.ID) {
			return ErrRateLimited
		}
		if !CheckPassword(a.room.PasswordHash, password) {
			a.m.recordFail(u.ID, a.room.ID)
			return ErrWrongPassword
		}
	}
	if a.room.Status != store.RoomOpen {
		return ErrRoomNotOpen
	}
	seat := a.lowestEmptySeat()
	if seat < 0 {
		return ErrRoomFull
	}
	st := store.Seat{Seat: seat, Kind: store.SeatHuman, UserID: u.ID, Nickname: u.Nickname}
	ctx, cancel := dbCtx()
	defer cancel()
	if err := a.m.st.AddSeat(ctx, a.room.ID, st); err != nil {
		return seatError(err)
	}
	a.room.Seats = append(a.room.Seats, st)
	a.m.setUserRoom(u.ID, a.room.Number)
	a.touch()
	a.broadcastRoom()
	return nil
}

// seatError maps seat-insert constraint failures to API errors.
func seatError(err error) error {
	switch {
	case errors.Is(err, store.ErrAlreadyInRoom):
		return ErrAlreadyInRoom
	case errors.Is(err, store.ErrSeatTaken):
		return ErrRoomFull
	}
	return err
}

func (a *actor) leave(userID int64, seat int) error {
	if a.room.Status == store.RoomPlaying {
		return a.leaveGame(userID, seat)
	}
	if userID == a.room.OwnerID {
		return a.closeRoom(ReasonOwnerLeft)
	}
	if err := a.removeSeat(seat); err != nil {
		return err
	}
	a.m.setUserRoom(userID, "")
	a.broadcastRoom()
	return nil
}

func (a *actor) removeSeat(seat int) error {
	ctx, cancel := dbCtx()
	defer cancel()
	if err := a.m.st.RemoveSeat(ctx, a.room.ID, seat); err != nil {
		return err
	}
	a.room.Seats = slices.Delete(a.room.Seats, a.seatIndex(seat), a.seatIndex(seat)+1)
	a.touch()
	return nil
}

func botName(seat int) string { return fmt.Sprintf("Bot %d", seat) }

func (a *actor) addBot() error {
	if a.room.Status != store.RoomOpen {
		return ErrRoomNotOpen
	}
	seat := a.lowestEmptySeat()
	if seat < 0 {
		return ErrRoomFull
	}
	st := store.Seat{Seat: seat, Kind: store.SeatBot, BotName: botName(seat)}
	ctx, cancel := dbCtx()
	defer cancel()
	if err := a.m.st.AddSeat(ctx, a.room.ID, st); err != nil {
		return seatError(err)
	}
	a.room.Seats = append(a.room.Seats, st)
	a.touch()
	a.broadcastRoom()
	return nil
}

func (a *actor) removeBot(seat int) error {
	if a.room.Status != store.RoomOpen {
		return ErrRoomNotOpen
	}
	i := a.seatIndex(seat)
	if i < 0 || a.room.Seats[i].Kind != store.SeatBot {
		return ErrNotFound
	}
	if err := a.removeSeat(seat); err != nil {
		return err
	}
	a.broadcastRoom()
	return nil
}

// closeRoom ends an open room (owner left, or idle): members are freed and told why.
func (a *actor) closeRoom(reason string) error {
	ctx, cancel := dbCtx()
	defer cancel()
	if err := a.m.st.CloseRoom(ctx, a.room.ID); err != nil {
		return err
	}
	a.end(store.RoomClosed, reason, nil)
	return nil
}

// quarantine closes a room whose game cannot go on safely (ARCHITECTURE §6.1, §7): the game is abandoned without
// records, the room closed with reason quarantined, and every row kept for inspection. If even that cannot be
// written, the actor stops anyway and the next start retries from the database.
func (a *actor) quarantine(cause error) {
	if a.stopped() {
		return
	}
	a.m.log.Error("room quarantined", "room", a.room.Number, "err", cause)
	ctx, cancel := dbCtx()
	defer cancel()
	if err := a.m.st.QuarantineRoom(ctx, a.room.ID); err != nil {
		a.m.log.Error("quarantine room", "room", a.room.Number, "err", err)
	}
	a.end(store.RoomClosed, ReasonQuarantined, nil)
}

// end notifies members, drops the room from the manager and stops the actor. result is set only for a finished
// game (contracts WsRoomClosed).
func (a *actor) end(status, reason string, result *wire.GameResult) {
	a.room.Status = status
	if a.g != nil {
		a.g.cancelTimer()
	}
	a.broadcast(MsgRoomClosed, wire.RoomClosed{Number: a.room.Number, Reason: reason, Result: result})
	a.m.unregister(a)
	a.stop()
	a.m.log.Info("room ended", "room", a.room.Number, "reason", reason)
}
