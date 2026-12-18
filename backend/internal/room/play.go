package room

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

// gameInit is stored as games.init_json: NewGame's inputs plus the user in each human seat at start, which decides
// the records at game end even after players leave (GAME-RULES §10), and the turn clock the owner picked. It holds
// the deck order, so it is read only here and never leaves the server (SECURITY.md §1).
type gameInit struct {
	game.Init
	Users map[int]int64 `json:"users"`
	// TurnClock is the owner's turn clock in nanoseconds, locked for the game. It is absent when the owner kept
	// the default (and in games stored before it existed): such a game runs on CATAN_TURN_TIMEOUT, as it did
	// before owners could pick, including after a restart with another configuration.
	TurnClock time.Duration `json:"turn_clock,omitempty"`
}

// liveGame is a running game: its engine state plus the clocks the actor runs around it (clocks.go).
type liveGame struct {
	id    int64
	init  gameInit
	state game.State
	turn  time.Duration // the game's turn clock: the owner's pick, else the configured default
	clocks
}

func newLiveGame(id int64, in gameInit, s game.State, def time.Duration) *liveGame {
	turn := in.TurnClock
	if turn <= 0 {
		turn = def
	}
	return &liveGame{id: id, init: in, state: s, turn: turn, clocks: clocks{autoSeat: -1}}
}

// startGame seats bots in every empty seat, draws the game's randomness with crypto/rand and starts setup
// (ARCHITECTURE §7 start). One human is enough: the rest are bots.
func (a *actor) startGame(p StartParams) error {
	if a.room.Status != store.RoomOpen {
		return ErrRoomNotOpen
	}
	var locked time.Duration // zero when the owner keeps the default: the game follows CATAN_TURN_TIMEOUT
	if p.TurnSeconds != 0 {
		var err error
		if locked, err = TurnClock(a.m.opt.Timers, p.TurnSeconds); err != nil {
			return err
		}
	}
	in, err := newInit(a.room.MaxPlayers, a.room.MaxRounds)
	if err != nil {
		return err
	}
	state, err := game.NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
	if err != nil {
		return fmt.Errorf("new game: %w", err)
	}
	gi := gameInit{Init: in, Users: map[int]int64{}, TurnClock: locked}
	var bots []store.Seat
	for seat := range a.room.MaxPlayers {
		i := a.seatIndex(seat)
		switch {
		case i < 0:
			bots = append(bots, store.Seat{Seat: seat, Kind: store.SeatBot, BotName: botName(seat)})
		case a.room.Seats[i].Kind == store.SeatHuman:
			gi.Users[seat] = a.room.Seats[i].UserID
		}
	}
	initJSON, err := json.Marshal(gi)
	if err != nil {
		return err
	}
	stateJSON, err := json.Marshal(state)
	if err != nil {
		return err
	}
	ctx, cancel := dbCtx()
	defer cancel()
	id, err := a.m.st.StartGame(ctx, a.room.ID, bots, initJSON, stateJSON)
	if err != nil {
		return err
	}
	a.room.Seats = append(a.room.Seats, bots...)
	slices.SortFunc(a.room.Seats, func(x, y store.Seat) int { return x.Seat - y.Seat })
	a.room.Status = store.RoomPlaying
	a.g = newLiveGame(id, gi, state, a.m.opt.Timers.Turn)
	a.touch()
	a.broadcastRoom()
	a.schedule()
	a.pushGame([]game.Event{{Type: EvGameStarted}})
	return nil
}

// loadGame restores a running game from its snapshot (ARCHITECTURE §7 startup). Anything that would make the
// actor misbehave later is errCorrupt, which quarantines the room.
func (a *actor) loadGame(ctx context.Context) error {
	g, err := a.m.st.GameByRoom(ctx, a.room.ID)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("%w: playing room has no game", errCorrupt)
	}
	if err != nil {
		return err
	}
	var in gameInit
	var s game.State
	if err := json.Unmarshal(g.Init, &in); err != nil {
		return fmt.Errorf("%w: init: %w", errCorrupt, err)
	}
	if err := json.Unmarshal(g.State, &s); err != nil {
		return fmt.Errorf("%w: state: %w", errCorrupt, err)
	}
	if err := a.checkSnapshot(s, g.Version); err != nil {
		return fmt.Errorf("%w: %w", errCorrupt, err)
	}
	a.g = newLiveGame(g.ID, in, s, a.m.opt.Timers.Turn)
	return nil
}

// checkSnapshot rejects a snapshot the engine or the actor would index out of range on.
func (a *actor) checkSnapshot(s game.State, version int) error {
	n := len(s.Players)
	switch {
	case s.Version != version:
		return fmt.Errorf("snapshot version %d, row version %d", s.Version, version)
	case n != a.room.MaxPlayers || len(s.TurnOrder) != n:
		return fmt.Errorf("%d players in a %d-seat room", n, a.room.MaxPlayers)
	case s.CurrentSeat < 0 || s.CurrentSeat >= n:
		return fmt.Errorf("current seat %d", s.CurrentSeat)
	}
	for seat := range n {
		if a.seatIndex(seat) < 0 {
			return fmt.Errorf("seat %d has no row", seat)
		}
	}
	return nil
}

// resume continues a game restored at startup with fresh clocks. A game already over is finished now (its finish
// failed before the restart).
func (a *actor) resume() {
	if a.g.state.Phase == game.PhaseGameOver {
		a.finish(nil)
		return
	}
	a.schedule()
	a.pushGame(nil)
}

// act applies a member's action for their own seat (ARCHITECTURE §5 check order after membership).
func (a *actor) act(seat int, decode Decoder) (wire.GameState, error) {
	if a.g == nil || a.room.Status != store.RoomPlaying {
		return wire.GameState{}, ErrNotFound
	}
	version, act, err := decode(seat)
	if err != nil {
		return wire.GameState{}, err
	}
	if version != a.g.state.Version {
		return wire.GameState{}, ErrVersionConflict
	}
	act.Seat = seat
	events, err := a.apply(act, store.ActorHuman)
	if err != nil {
		return wire.GameState{}, err
	}
	return a.stateFor(seat, events), nil
}

// apply is the per-action pipeline (ARCHITECTURE §7): draw the dice or steal index from crypto/rand, run the
// engine, persist the action and the snapshot in one transaction (which bumps the version), re-arm the clocks and
// push every member their own view. On any error memory is left unchanged, matching the database.
func (a *actor) apply(act game.Action, actor string) ([]game.Event, error) {
	fillRandom(a.g.state, &act)
	next, events, err := game.Apply(a.g.state, act)
	if err != nil {
		return nil, err
	}
	actionJSON, err := json.Marshal(act)
	if err != nil {
		return nil, err
	}
	stateJSON, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	ctx, cancel := dbCtx()
	defer cancel()
	if err := a.m.st.AppendAction(ctx, store.ActionRecord{GameID: a.g.id, Version: next.Version, Seat: act.Seat,
		Actor: actor, Action: actionJSON, State: stateJSON}); err != nil {
		return nil, err
	}
	a.g.state = next
	if actor == store.ActorHuman && act.Seat == a.g.autoSeat {
		a.g.takeBack(a.g.turn) // the player is back: they control the rest of their turn
	}
	events = append(a.g.takeRoomEvents(), events...)
	a.touch()
	if next.Phase == game.PhaseGameOver {
		a.g.cancelTimer()
		a.g.timer = nil
		a.pushGame(events)
		a.finish(events)
		return events, nil
	}
	a.schedule()
	a.pushGame(events)
	return events, nil
}

// seatInfos are the room's per-seat fields of the view (GAME-RULES §11): name, kind and auto_played. A human who
// left plays on as a bot for good.
func (a *actor) seatInfos() []wire.SeatInfo {
	out := make([]wire.SeatInfo, len(a.g.state.Players))
	for seat := range out {
		i := a.seatIndex(seat)
		if i < 0 {
			continue
		}
		s := a.room.Seats[i]
		switch {
		case s.Kind == store.SeatHuman && !s.LeftGame:
			out[seat] = wire.SeatInfo{Name: s.Nickname, Kind: wire.Human, AutoPlayed: seat == a.g.autoSeat}
		case s.Kind == store.SeatHuman:
			out[seat] = wire.SeatInfo{Name: s.Nickname, Kind: wire.Bot}
		default:
			out[seat] = wire.SeatInfo{Name: s.BotName, Kind: wire.Bot}
		}
	}
	return out
}

// stateFor is seat's complete game.state (ARCHITECTURE §6.3): its own ViewFor, decorated with the seats and the
// running timer, and the events redacted for it.
func (a *actor) stateFor(seat int, events []game.Event) wire.GameState {
	view := wire.NewGameView(game.ViewFor(a.g.state, seat), a.seatInfos(), a.g.timer, a.g.turn)
	return wire.NewGameState(view, game.EventsFor(events, seat), a.m.opt.Clock.Now().UTC())
}

// pushGame sends every member their own game.state.
func (a *actor) pushGame(events []game.Event) {
	for _, s := range a.members() {
		a.m.notify.Send(s.UserID, MsgGameState, a.stateFor(s.Seat, events))
	}
}

// seatDriven reports whether the server plays seat's decisions now: bot seats, seats whose human left, and a human
// being auto-played after their turn clock ran out.
func (a *actor) seatDriven(seat int) bool {
	i := a.seatIndex(seat)
	if i < 0 {
		return true
	}
	s := a.room.Seats[i]
	return s.Kind == store.SeatBot || s.LeftGame || seat == a.g.autoSeat
}

// isBotSeat reports whether seat is played by the server for good (logged as actor bot).
func (a *actor) isBotSeat(seat int) bool {
	i := a.seatIndex(seat)
	return i < 0 || a.room.Seats[i].Kind == store.SeatBot || a.room.Seats[i].LeftGame
}

// leaveGame turns the leaver's seat into a bot for good (GAME-RULES §10) and frees the leaver: an owner's role
// passes to the remaining human seated earliest (ARCHITECTURE §7). If no human remains, the game is abandoned with
// no records.
func (a *actor) leaveGame(userID int64, seat int) error {
	ctx, cancel := dbCtx()
	defer cancel()
	owner, err := a.m.st.LeaveGame(ctx, a.room.ID, seat)
	if err != nil {
		return err
	}
	a.room.Seats[a.seatIndex(seat)].LeftGame = true
	a.room.OwnerID = owner
	a.m.setUserRoom(userID, "")
	a.touch()
	if len(a.members()) == 0 {
		a.abandon()
		return nil
	}
	if a.g.autoSeat == seat {
		a.g.autoSeat = -1
	}
	a.broadcastRoom()
	a.schedule()
	a.pushGame(nil)
	return nil
}

// abandon ends a game nobody human is left in: no records (ARCHITECTURE §7).
func (a *actor) abandon() {
	a.g.cancelTimer()
	ctx, cancel := dbCtx()
	defer cancel()
	if err := a.m.st.FinishGame(ctx, store.Game{ID: a.g.id, RoomID: a.room.ID}, store.GameAbandoned, nil,
		store.Records{}); err != nil {
		a.m.log.Error("abandon game, will retry", "room", a.room.Number, "err", err)
		a.retry(a.abandon)
		return
	}
	a.end(store.RoomFinished, ReasonAbandoned, nil)
}

// finish records a game that reached game_over and ends the room (ARCHITECTURE §7). The stored log is replayed
// from init_json first; only a replay equal to the live state byte for byte earns records, a mismatch is logged
// and the game recorded without stats. events are the final action's (nil after a restart).
func (a *actor) finish(events []game.Event) {
	s := a.g.state
	result := &wire.GameResult{WinnerSeat: s.Winner, Reason: endReason(s, events)}
	ctx, cancel := dbCtx()
	defer cancel()
	rec := store.Records{}
	switch err := a.verifyReplay(ctx); {
	case err == nil:
		for _, uid := range a.g.init.Users {
			rec.Players = append(rec.Players, uid)
		}
		if !a.isBotSeat(s.Winner) {
			// A seat whose human left is a bot for good (GAME-RULES §10): its win is a bot's, and the leaver,
			// like every other human seated at start, takes a loss.
			rec.Winner = a.g.init.Users[s.Winner]
		}
	case errors.Is(err, errReplayMismatch):
		a.m.log.Error("replay does not reproduce the live state; recording without stats", "room", a.room.Number,
			"game", a.g.id, "err", err)
	default:
		a.m.log.Error("replay check failed, will retry", "room", a.room.Number, "err", err)
		a.retry(func() { a.finish(events) })
		return
	}
	winner := s.Winner
	if err := a.m.st.FinishGame(ctx, store.Game{ID: a.g.id, RoomID: a.room.ID}, store.GameFinished, &winner,
		rec); err != nil {
		// Keep the room registered so memory matches the database (seats still active) and retry.
		a.m.log.Error("finish game, will retry", "room", a.room.Number, "err", err)
		a.retry(func() { a.finish(events) })
		return
	}
	a.end(store.RoomFinished, ReasonFinished, result)
}

var errReplayMismatch = errors.New("replay mismatch")

// verifyReplay folds the stored action log over the stored init (GAME-RULES §13) and compares the result with the
// live state as JSON, byte for byte.
func (a *actor) verifyReplay(ctx context.Context) error {
	log, err := a.m.st.GameActions(ctx, a.g.id)
	if err != nil {
		return err
	}
	actions := make([]game.Action, len(log))
	for i, row := range log {
		if row.Version != i+1 {
			return fmt.Errorf("%w: action %d has version %d", errReplayMismatch, i+1, row.Version)
		}
		if err := json.Unmarshal(row.Action, &actions[i]); err != nil {
			return fmt.Errorf("%w: decode action %d: %w", errReplayMismatch, i+1, err)
		}
	}
	replayed, err := game.Replay(a.g.init.Init, actions)
	if err != nil {
		return fmt.Errorf("%w: %w", errReplayMismatch, err)
	}
	want, err := json.Marshal(a.g.state)
	if err != nil {
		return err
	}
	got, err := json.Marshal(replayed)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("%w: %d bytes replayed, %d live", errReplayMismatch, len(got), len(want))
	}
	return nil
}

// endReason is the game_over event's reason, or after a restart the one the state implies: a winner below 10 VP
// can only come from the round cap (GAME-RULES §10).
func endReason(s game.State, events []game.Event) string {
	for _, ev := range events {
		if ev.Type == game.EvGameOver && ev.Reason != "" {
			return ev.Reason
		}
	}
	if s.VP(s.Winner) >= 10 {
		return game.ReasonVictory
	}
	return game.ReasonRoundLimit
}
