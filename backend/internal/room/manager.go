package room

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/superfive666/catan-island/backend/internal/bot"
	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

// Notifier pushes WebSocket messages to users (realtime.Hub). Send must not block.
type Notifier interface {
	Send(userID int64, msgType string, data any)
	Connected(userID int64) bool
}

// Store is the persistence the room layer needs; *store.Store implements it on both dialects.
type Store interface {
	CreateRoom(ctx context.Context, r store.Room) (int64, error)
	AddSeat(ctx context.Context, roomID int64, st store.Seat) error
	RemoveSeat(ctx context.Context, roomID int64, seat int) error
	LeaveGame(ctx context.Context, roomID int64, seat int) (int64, error)
	CloseRoom(ctx context.Context, roomID int64) error
	QuarantineRoom(ctx context.Context, roomID int64) error
	ActiveRooms(ctx context.Context) ([]store.Room, error)
	StartGame(ctx context.Context, roomID int64, bots []store.Seat, init, state []byte) (int64, error)
	AppendAction(ctx context.Context, a store.ActionRecord) error
	FinishGame(ctx context.Context, g store.Game, status string, winnerSeat *int, rec store.Records) error
	GameByRoom(ctx context.Context, roomID int64) (store.Game, error)
	GameActions(ctx context.Context, gameID int64) ([]store.StoredAction, error)
}

// Options configure the manager. Timers are the clocks of ARCHITECTURE §6.0 (config.Load fills and validates
// them); zero values of the other fields take the documented defaults.
type Options struct {
	Timers      config.Timers
	IdleTimeout time.Duration // open rooms idle longer than this are closed (30m)
	JoinWindow  time.Duration // window counting failed password attempts (10m)
	JoinFails   int           // failed attempts per user per room per window before 429 (5)
	Clock       Clock         // nil: the wall clock
	// Decide is the bot policy (bot.Decide); tests inject faults here to exercise the watchdog.
	Decide func(game.View, int) game.Action
}

func (o Options) withDefaults() Options {
	if o.IdleTimeout <= 0 {
		o.IdleTimeout = 30 * time.Minute
	}
	if o.JoinWindow <= 0 {
		o.JoinWindow = 10 * time.Minute
	}
	if o.JoinFails <= 0 {
		o.JoinFails = 5
	}
	if o.Clock == nil {
		o.Clock = realClock{}
	}
	if o.Decide == nil {
		o.Decide = bot.Decide
	}
	return o
}

const (
	dbTimeout      = 5 * time.Second
	numberAttempts = 20
	retryDelay     = time.Second
)

// Manager owns every active room. Each room has one actor goroutine that serializes all of its inputs (ARCHITECTURE
// §7); the manager only routes callers to it after deriving membership from the verified user id.
type Manager struct {
	st     Store
	notify Notifier
	opt    Options
	log    *slog.Logger

	mu     sync.Mutex
	rooms  map[string]*actor // active rooms by number
	byUser map[int64]string  // user id → number of the room where they hold an active seat
	fails  map[failKey][]time.Time

	deciding atomic.Int64 // bot.Decide calls whose outcome has not reached the actor yet
	posting  atomic.Int64 // posted commands not yet taken by their actor
}

type failKey struct {
	user int64
	room int64
}

// NewManager returns an empty manager; call Load to resume rooms persisted by a previous run.
func NewManager(st Store, notify Notifier, opt Options, log *slog.Logger) *Manager {
	return &Manager{st: st, notify: notify, opt: opt.withDefaults(), log: log, rooms: map[string]*actor{},
		byUser: map[int64]string{}, fails: map[failKey][]time.Time{}}
}

// Load resumes every open and playing room from the database (ARCHITECTURE §7 startup). Playing games restart
// from their snapshot with fresh clocks; a room whose game cannot be resumed is quarantined (closed, rows kept) so
// one bad row cannot keep the server down. Database errors fail startup.
func (m *Manager) Load(ctx context.Context) error {
	rooms, err := m.st.ActiveRooms(ctx)
	if err != nil {
		return err
	}
	loaded := 0
	for _, r := range rooms {
		a := newActor(m, r)
		if r.Status == store.RoomPlaying {
			err := a.loadGame(ctx)
			if errors.Is(err, errCorrupt) {
				m.log.Error("room quarantined: stored game cannot be resumed", "room", r.Number, "err", err)
				if err := m.st.QuarantineRoom(ctx, r.ID); err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return fmt.Errorf("resume room %s: %w", r.Number, err)
			}
		}
		m.register(a)
		a.start()
		if a.g != nil {
			a.post(a.resume)
		}
		loaded++
	}
	m.log.Info("rooms loaded", "count", loaded, "quarantined", len(rooms)-loaded)
	return nil
}

func (m *Manager) register(a *actor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rooms[a.room.Number] = a
	for _, s := range a.room.Seats {
		if s.Kind == store.SeatHuman && !s.LeftGame {
			m.byUser[s.UserID] = a.room.Number
		}
	}
}

func (m *Manager) unregister(a *actor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rooms[a.room.Number] != a {
		return // the number was already reused by a newer room
	}
	delete(m.rooms, a.room.Number)
	for u, n := range m.byUser {
		if n == a.room.Number {
			delete(m.byUser, u)
		}
	}
	for k := range m.fails {
		if k.room == a.room.ID {
			delete(m.fails, k)
		}
	}
}

func (m *Manager) setUserRoom(user int64, number string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if number == "" {
		delete(m.byUser, user)
	} else {
		m.byUser[user] = number
	}
}

func (m *Manager) userRoom(user int64) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.byUser[user]
	return n, ok
}

// room returns an active room's actor; unknown and malformed numbers are ErrNotFound.
func (m *Manager) room(number string) (*actor, error) {
	if !ValidNumber(number) {
		return nil, ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.rooms[number]
	if !ok {
		return nil, ErrNotFound
	}
	return a, nil
}

// Create opens a room owned by u in seat 0 (ARCHITECTURE §5). The number is drawn from crypto/rand; a collision
// with another active room is retried.
func (m *Manager) Create(ctx context.Context, u store.User, p CreateParams) (Room, error) {
	if p.MaxPlayers < 3 || p.MaxPlayers > 4 || p.MaxRounds < 20 || p.MaxRounds > 100 {
		return Room{}, ErrInvalidArgument
	}
	if _, ok := m.userRoom(u.ID); ok {
		return Room{}, ErrAlreadyInRoom
	}
	now := m.opt.Clock.Now()
	r := store.Room{OwnerID: u.ID, Status: store.RoomOpen, MaxPlayers: p.MaxPlayers, MaxRounds: p.MaxRounds,
		CreatedAt: now, UpdatedAt: now, Seats: []store.Seat{{Seat: 0, Kind: store.SeatHuman, UserID: u.ID,
			Nickname: u.Nickname}}}
	if p.Password != "" {
		hash, err := HashPassword(p.Password)
		if err != nil {
			return Room{}, ErrInvalidArgument
		}
		r.PasswordHash = hash
	}
	for range numberAttempts {
		number, err := NewNumber()
		if err != nil {
			return Room{}, err
		}
		r.Number = number
		id, err := m.st.CreateRoom(ctx, r)
		switch {
		case errors.Is(err, store.ErrNumberTaken):
			continue
		case errors.Is(err, store.ErrAlreadyInRoom):
			return Room{}, ErrAlreadyInRoom
		case err != nil:
			return Room{}, err
		}
		r.ID = id
		a := newActor(m, r)
		view := a.view() // before start: afterwards only the actor goroutine touches a.room
		m.register(a)
		a.start()
		return view, nil
	}
	return Room{}, fmt.Errorf("allocate room number: %w", ErrUnavailable)
}

// Current returns the room where the user holds an active seat, or ErrNotFound.
func (m *Manager) Current(ctx context.Context, userID int64) (Room, error) {
	number, ok := m.userRoom(userID)
	if !ok {
		return Room{}, ErrNotFound
	}
	return m.Get(ctx, userID, number)
}

// Get returns a room the user is a member of; non-members get ErrNotFound, exactly as for a missing room.
func (m *Manager) Get(ctx context.Context, userID int64, number string) (Room, error) {
	var out Room
	err := m.withMember(ctx, userID, number, func(a *actor, _ int) error {
		out = a.view()
		return nil
	})
	return out, err
}

// withMember runs fn on the room's actor after checking userID holds an active seat there.
func (m *Manager) withMember(ctx context.Context, userID int64, number string, fn func(*actor, int) error) error {
	a, err := m.room(number)
	if err != nil {
		return err
	}
	return a.call(ctx, func() error {
		seat := a.seatOf(userID)
		if seat < 0 {
			return ErrNotFound
		}
		return fn(a, seat)
	})
}

// withOwner is withMember plus the owner check (403 for members who are not the owner).
func (m *Manager) withOwner(ctx context.Context, userID int64, number string, fn func(*actor) error) error {
	return m.withMember(ctx, userID, number, func(a *actor, _ int) error {
		if a.room.OwnerID != userID {
			return ErrForbidden
		}
		return fn(a)
	})
}

// Join seats u in the lowest empty seat of an open room. It is idempotent for members (no password check).
func (m *Manager) Join(ctx context.Context, u store.User, number, password string) (Room, error) {
	a, err := m.room(number)
	if err != nil {
		return Room{}, err
	}
	var out Room
	err = a.call(ctx, func() error {
		if a.seatOf(u.ID) < 0 {
			if err := a.join(u, password); err != nil {
				return err
			}
		}
		out = a.view()
		return nil
	})
	return out, err
}

// tooManyFails reports whether the user used up their failed password attempts for the room (SECURITY.md §3).
func (m *Manager) tooManyFails(user, room int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := failKey{user, room}
	cutoff := m.opt.Clock.Now().Add(-m.opt.JoinWindow)
	recent := m.fails[k][:0]
	for _, t := range m.fails[k] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(m.fails, k)
	} else {
		m.fails[k] = recent
	}
	return len(recent) >= m.opt.JoinFails
}

func (m *Manager) recordFail(user, room int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := failKey{user, room}
	m.fails[k] = append(m.fails[k], m.opt.Clock.Now())
}

// Leave removes the user from the room. In a running game their seat becomes a bot for good (GAME-RULES §10) and an
// owner's role passes to the remaining human seated earliest; either way the user is free at once.
func (m *Manager) Leave(ctx context.Context, userID int64, number string) error {
	return m.withMember(ctx, userID, number, func(a *actor, seat int) error { return a.leave(userID, seat) })
}

// AddBot fills the lowest empty seat with a bot (owner only, open room).
func (m *Manager) AddBot(ctx context.Context, userID int64, number string) (Room, error) {
	var out Room
	err := m.withOwner(ctx, userID, number, func(a *actor) error {
		if err := a.addBot(); err != nil {
			return err
		}
		out = a.view()
		return nil
	})
	return out, err
}

// RemoveBot empties a bot seat (owner only, open room).
func (m *Manager) RemoveBot(ctx context.Context, userID int64, number string, seat int) (Room, error) {
	var out Room
	err := m.withOwner(ctx, userID, number, func(a *actor) error {
		if err := a.removeBot(seat); err != nil {
			return err
		}
		out = a.view()
		return nil
	})
	return out, err
}

// TurnClockBounds are the turn clocks an owner may pick at start with this manager's timers.
func (m *Manager) TurnClockBounds() (lo, hi time.Duration) {
	return TurnClockBounds(m.opt.Timers)
}

// Start fills empty seats with bots, draws the game's randomness and begins setup with the owner's turn clock
// (owner only, open room). The clock is locked for the game: it is stored with it and survives a restart.
func (m *Manager) Start(ctx context.Context, userID int64, number string, p StartParams) (Room, error) {
	var out Room
	err := m.withOwner(ctx, userID, number, func(a *actor) error {
		if err := a.startGame(p); err != nil {
			return err
		}
		out = a.view()
		return nil
	})
	return out, err
}

// Game returns the caller's current game.state (events empty). ErrNotFound when no game runs.
func (m *Manager) Game(ctx context.Context, userID int64, number string) (wire.GameState, error) {
	var out wire.GameState
	err := m.withMember(ctx, userID, number, func(a *actor, seat int) error {
		if a.g == nil {
			return ErrNotFound
		}
		out = a.stateFor(seat, nil)
		return nil
	})
	return out, err
}

// Decoder turns the request body into (expected_version, action) for the caller's seat; it runs only after the
// membership check, so a non-member learns nothing from a malformed body (ARCHITECTURE §5 check order).
type Decoder func(seat int) (expectedVersion int, a game.Action, err error)

// Act applies an action for the caller's own seat, derived from the session. Checks, in contract order: 404
// non-member or no running game, 400 body, 409 stale version, then the engine (403 not_your_turn, 422 rules).
func (m *Manager) Act(ctx context.Context, userID int64, number string, decode Decoder) (wire.GameState, error) {
	var out wire.GameState
	err := m.withMember(ctx, userID, number, func(a *actor, seat int) error {
		var err error
		out, err = a.act(seat, decode)
		return err
	})
	return out, err
}

// UserConnected is the realtime.Hub OnConnect hook: on the user's room actor it attaches the new socket and queues
// the room and game snapshot in one step (ARCHITECTURE §8 connect order). Without a room it returns and the hub
// attaches the socket itself.
func (m *Manager) UserConnected(userID int64, attach func()) {
	number, ok := m.userRoom(userID)
	if !ok {
		return
	}
	a, err := m.room(number)
	if err != nil {
		return
	}
	ctx, cancel := dbCtx()
	defer cancel()
	if err := a.call(ctx, func() error {
		a.connect(userID, attach)
		return nil
	}); err != nil && !errors.Is(err, ErrNotFound) {
		m.log.Warn("ws connect snapshot", "user", userID, "room", number, "err", err)
	}
}

// UserDisconnected refreshes presence in the user's room.
func (m *Manager) UserDisconnected(userID int64) {
	m.withUserRoom(userID, func(a *actor) { a.broadcastRoom() })
}

// ProfileChanged refreshes the nickname shown for the user's seat.
func (m *Manager) ProfileChanged(userID int64, nickname string) {
	m.withUserRoom(userID, func(a *actor) {
		for i := range a.room.Seats {
			if a.room.Seats[i].Kind == store.SeatHuman && a.room.Seats[i].UserID == userID {
				a.room.Seats[i].Nickname = nickname
			}
		}
		a.broadcastRoom()
		if a.g != nil {
			a.pushGame(nil)
		}
	})
}

func (m *Manager) withUserRoom(userID int64, fn func(*actor)) {
	number, ok := m.userRoom(userID)
	if !ok {
		return
	}
	if a, err := m.room(number); err == nil {
		a.post(func() { fn(a) })
	}
}

func (m *Manager) actors() []*actor {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*actor, 0, len(m.rooms))
	for _, a := range m.rooms {
		out = append(out, a)
	}
	return out
}

// ReapIdle closes open rooms idle for longer than the idle timeout (SECURITY.md §3); the server calls it
// periodically.
func (m *Manager) ReapIdle() {
	cutoff := m.opt.Clock.Now().Add(-m.opt.IdleTimeout)
	for _, a := range m.actors() {
		a.post(func() {
			if a.room.Status == store.RoomOpen && a.room.UpdatedAt.Before(cutoff) {
				if err := a.closeRoom(ReasonIdle); err != nil {
					m.log.Error("reap idle room", "room", a.room.Number, "err", err)
				}
			}
		})
	}
}

// ActiveRooms reports how many rooms are loaded.
func (m *Manager) ActiveRooms() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rooms)
}

// Shutdown stops every actor (and its clocks) and waits for in-flight commands, so the store can close afterwards.
// Every applied action is already persisted; games resume from their snapshot on the next start.
func (m *Manager) Shutdown() {
	actors := m.actors()
	for _, a := range actors {
		a.stop()
	}
	for _, a := range actors {
		<-a.done
	}
}

func dbCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), dbTimeout)
}
