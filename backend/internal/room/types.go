package room

import (
	"errors"
	"time"
)

// Errors returned to the HTTP layer; each maps to one contract ErrorCode. Action errors additionally pass through
// wire.ErrInvalidAction (400) and engine rule errors (game.Error, mapped by wire.ActionError).
var (
	ErrNotFound        = errors.New("not_found")
	ErrAlreadyInRoom   = errors.New("already_in_room")
	ErrRoomFull        = errors.New("room_full")
	ErrRoomNotOpen     = errors.New("room_not_open")
	ErrForbidden       = errors.New("forbidden")
	ErrWrongPassword   = errors.New("wrong_password")
	ErrVersionConflict = errors.New("version_conflict")
	ErrRateLimited     = errors.New("rate_limited")
	ErrInvalidArgument = errors.New("invalid_argument")
	ErrTurnClock       = errors.New("turn clock outside the server's bounds") // also a 400 invalid_argument
	ErrUnavailable     = errors.New("unavailable")

	errCorrupt  = errors.New("stored game cannot be resumed")
	errPanicked = errors.New("room actor panicked")
)

// WebSocket message types (ARCHITECTURE §8).
const (
	MsgRoomState  = "room.state"
	MsgGameState  = "game.state"
	MsgRoomClosed = "room.closed"
)

// room.closed reasons (contracts WsRoomClosed.reason).
const (
	ReasonOwnerLeft   = "owner_left"
	ReasonIdle        = "idle"
	ReasonFinished    = "finished"
	ReasonAbandoned   = "abandoned"
	ReasonQuarantined = "quarantined"
)

// Room events added to the engine's (contracts GameEvent).
const (
	EvGameStarted = "game_started"
	EvAutoPlayed  = "auto_played"
)

// Room is the client view of a room (contracts Room).
type Room struct {
	Number      string `json:"number"`
	Status      string `json:"status"`
	OwnerID     int64  `json:"owner_id"`
	HasPassword bool   `json:"has_password"`
	MaxPlayers  int    `json:"max_players"`
	MaxRounds   int    `json:"max_rounds"`
	// TurnSeconds is the running game's turn clock, absent while the room is open (contracts Room).
	TurnSeconds int    `json:"turn_seconds,omitempty"`
	Seats       []Seat `json:"seats"`
}

// Seat is one seat of a Room (contracts Seat): kind empty, human or bot. A human who left a running game shows as
// a bot under their nickname (GAME-RULES §10).
type Seat struct {
	Seat      int    `json:"seat"`
	Kind      string `json:"kind"`
	UserID    int64  `json:"user_id,omitempty"`
	Nickname  string `json:"nickname,omitempty"`
	Connected *bool  `json:"connected,omitempty"`
}

// CreateParams are the inputs of room creation, validated again here (fail-closed) after the HTTP layer.
type CreateParams struct {
	Password   string
	MaxPlayers int
	MaxRounds  int
}

// StartParams are the owner's choices at start (contracts StartGameRequest). TurnSeconds 0 means the server
// default; anything else must lie within TurnClockBounds.
type StartParams struct {
	TurnSeconds int
}

// Clock is the time source of every server clock (ARCHITECTURE §6); tests substitute a fake one.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, f func()) Stopper
}

// Stopper cancels a pending AfterFunc.
type Stopper interface {
	Stop() bool
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) AfterFunc(d time.Duration, f func()) Stopper { return time.AfterFunc(d, f) }
