package wire

import (
	"time"

	"github.com/superfive666/catan-island/backend/internal/game"
)

// SeatKind is who plays a seat (contracts PlayerView.kind).
type SeatKind string

// Seat kinds.
const (
	Human SeatKind = "human"
	Bot   SeatKind = "bot"
)

// TimerKind names the clock the room is running (docs/ARCHITECTURE.md §6.0, contracts Timer.kind).
type TimerKind string

// Timer kinds.
const (
	TimerSetup         TimerKind = "setup"
	TimerTurn          TimerKind = "turn"
	TimerDiscard       TimerKind = "discard"
	TimerRobber        TimerKind = "robber"
	TimerTradeResponse TimerKind = "trade_response"
	TimerTradeConfirm  TimerKind = "trade_confirm"
)

// Timer is the running clock (contracts Timer). DeadlineAt already includes the animation grace; TurnCapAt is
// absent during setup, which has no turn cap (ARCHITECTURE §6.2, §6.4).
type Timer struct {
	Kind       TimerKind  `json:"kind"`
	Seats      []int      `json:"seats"`
	DeadlineAt time.Time  `json:"deadline_at"`
	TurnCapAt  *time.Time `json:"turn_cap_at,omitempty"`
}

// SeatInfo is what the room knows about a seat and the engine does not (GAME-RULES §11).
type SeatInfo struct {
	Name       string
	Kind       SeatKind
	AutoPlayed bool
}

// PlayerView is the engine's player view plus the room's seat fields (contracts PlayerView).
type PlayerView struct {
	game.PlayerView
	Name       string   `json:"name"`
	Kind       SeatKind `json:"kind"`
	AutoPlayed bool     `json:"auto_played"`
}

// GameView is game.ViewFor decorated by the room (contracts GameView): its Players shadow the engine's, the
// timer is always present, null once no clock runs, and TurnSeconds is the game's turn clock.
type GameView struct {
	game.View
	Players     []PlayerView `json:"players"`
	Timer       *Timer       `json:"timer"`
	TurnSeconds int          `json:"turn_seconds,omitempty"`
}

// NewGameView decorates v with seats (indexed by seat), the running timer, or nil, and the game's turn clock.
func NewGameView(v game.View, seats []SeatInfo, timer *Timer, turn time.Duration) GameView {
	gv := GameView{View: v, Timer: timer, TurnSeconds: Seconds(turn), Players: make([]PlayerView, len(v.Players))}
	for i, p := range v.Players {
		gv.Players[i] = PlayerView{PlayerView: p}
		if p.Seat < len(seats) {
			s := seats[p.Seat]
			gv.Players[i].Name, gv.Players[i].Kind, gv.Players[i].AutoPlayed = s.Name, s.Kind, s.AutoPlayed
		}
	}
	return gv
}

// Seconds is d in whole seconds, rounded up (contracts TurnSeconds), so a positive clock is never reported as 0.
func Seconds(d time.Duration) int {
	return int((d + time.Second - 1) / time.Second)
}

// GameState is the data of a game.state push and the body of GET …/game and of an applied action (contracts
// WsGameState). Events are already redacted for the recipient (game.EventsFor) and never null.
type GameState struct {
	Version    int          `json:"version"`
	ServerTime time.Time    `json:"server_time"`
	View       GameView     `json:"view"`
	Events     []game.Event `json:"events"`
}

// NewGameState builds a push for one recipient; events nil becomes [].
func NewGameState(view GameView, events []game.Event, now time.Time) GameState {
	if events == nil {
		events = []game.Event{}
	}
	return GameState{Version: view.Version, ServerTime: now, View: view, Events: events}
}

// GameResult is how a finished game ended (contracts GameResult), sent with room.closed reason finished. It
// mirrors the game_over event: the winner and why.
type GameResult struct {
	WinnerSeat int    `json:"winner_seat"`
	Reason     string `json:"reason"`
}

// RoomClosed is the data of a room.closed push (contracts WsRoomClosed).
type RoomClosed struct {
	Number string      `json:"number"`
	Reason string      `json:"reason"`
	Result *GameResult `json:"result,omitempty"`
}
