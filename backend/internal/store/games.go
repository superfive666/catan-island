package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Game statuses.
const (
	GamePlaying   = "playing"
	GameFinished  = "finished"
	GameAbandoned = "abandoned"
)

// Action actors (ARCHITECTURE §3): the human's own request, a bot seat, a clock expiring on a human's behalf, or
// the watchdog's fallback.
const (
	ActorHuman    = "human"
	ActorBot      = "bot"
	ActorTimeout  = "timeout"
	ActorFallback = "fallback"
)

// Game is a persisted game: init params (secret: deck order), latest snapshot and its version.
type Game struct {
	ID      int64
	RoomID  int64
	Init    []byte
	State   []byte
	Version int
	Status  string
}

// ActionRecord is one applied action with the snapshot it produced.
type ActionRecord struct {
	GameID  int64
	Version int
	Seat    int
	Actor   string
	Action  []byte
	State   []byte
}

// StoredAction is one row of a game's action log.
type StoredAction struct {
	Version int
	Seat    int
	Actor   string
	Action  []byte
}

// Records are the stats of a finished game (GAME-RULES §10): every user in Players gets games_played +1; Winner
// (0 when a bot won) a win; everyone else in Players a loss.
type Records struct {
	Winner  int64
	Players []int64
}

// StartGame atomically seats bots in the given empty seats, creates the game row and marks the room playing.
func (s *Store) StartGame(ctx context.Context, roomID int64, bots []Seat, init, state []byte) (int64, error) {
	now := time.Now().Unix()
	var id int64
	err := s.tx(ctx, func(tx conn) error {
		for _, b := range bots {
			if err := insertSeat(ctx, tx, roomID, b, now); err != nil {
				return err
			}
		}
		if err := tx.queryRow(ctx, `INSERT INTO games (room_id, init_json, state_json, version, status, started_at)
			VALUES (?, ?, ?, 0, 'playing', ?) RETURNING id`, roomID, string(init), string(state), now).
			Scan(&id); err != nil {
			return err
		}
		_, err := tx.exec(ctx, `UPDATE rooms SET status = 'playing', updated_at = ? WHERE id = ?`, now, roomID)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("start game: %w", err)
	}
	return id, nil
}

// AppendAction stores one applied action and the snapshot it produced, and bumps the game's version, in a single
// transaction (ARCHITECTURE §7).
func (s *Store) AppendAction(ctx context.Context, a ActionRecord) error {
	now := time.Now().Unix()
	err := s.tx(ctx, func(tx conn) error {
		if _, err := tx.exec(ctx, `INSERT INTO game_actions (game_id, version, seat, actor, action_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?)`, a.GameID, a.Version, a.Seat, a.Actor, string(a.Action), now); err != nil {
			return err
		}
		_, err := tx.exec(ctx, `UPDATE games SET state_json = ?, version = ? WHERE id = ?`, string(a.State),
			a.Version, a.GameID)
		return err
	})
	if err != nil {
		return fmt.Errorf("append action %d: %w", a.Version, err)
	}
	return nil
}

// FinishGame ends a game (finished or abandoned), writes the records and finishes the room, freeing every seat.
func (s *Store) FinishGame(ctx context.Context, g Game, status string, winnerSeat *int, rec Records) error {
	if status != GameFinished && status != GameAbandoned {
		return fmt.Errorf("finish game: invalid status %q", status)
	}
	now := time.Now().Unix()
	players := slices.Clone(rec.Players)
	slices.Sort(players) // fixed lock order when finishes run concurrently
	err := s.tx(ctx, func(tx conn) error {
		if _, err := tx.exec(ctx, `UPDATE games SET status = ?, winner_seat = ?, finished_at = ? WHERE id = ?`,
			status, winnerSeat, now, g.ID); err != nil {
			return err
		}
		for _, uid := range players {
			win, loss := 0, 1
			if uid == rec.Winner {
				win, loss = 1, 0
			}
			if _, err := tx.exec(ctx, `UPDATE users SET games_played = games_played + 1, wins = wins + ?,
				losses = losses + ?, updated_at = ? WHERE id = ?`, win, loss, now, uid); err != nil {
				return err
			}
		}
		return endRoom(ctx, tx, g.RoomID, RoomFinished, now)
	})
	if err != nil {
		return fmt.Errorf("finish game %d: %w", g.ID, err)
	}
	return nil
}

// QuarantineRoom closes a room whose game cannot go on (ARCHITECTURE §6.1, §7): the game, if any, is marked
// abandoned without records and the room closed with every seat freed. All rows are kept for inspection.
func (s *Store) QuarantineRoom(ctx context.Context, roomID int64) error {
	now := time.Now().Unix()
	err := s.tx(ctx, func(tx conn) error {
		if _, err := tx.exec(ctx, `UPDATE games SET status = 'abandoned', finished_at = ? WHERE room_id = ?
			AND status = 'playing'`, now, roomID); err != nil {
			return err
		}
		return endRoom(ctx, tx, roomID, RoomClosed, now)
	})
	if err != nil {
		return fmt.Errorf("quarantine room %d: %w", roomID, err)
	}
	return nil
}

// GameByRoom loads the game of a room.
func (s *Store) GameByRoom(ctx context.Context, roomID int64) (Game, error) {
	var g Game
	var init, state string
	err := s.queryRow(ctx, `SELECT id, room_id, init_json, state_json, version, status FROM games
		WHERE room_id = ?`, roomID).Scan(&g.ID, &g.RoomID, &init, &state, &g.Version, &g.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return Game{}, fmt.Errorf("game of room %d: %w", roomID, ErrNotFound)
	}
	if err != nil {
		return Game{}, fmt.Errorf("game of room %d: %w", roomID, err)
	}
	g.Init, g.State = []byte(init), []byte(state)
	return g, nil
}

// GameActions returns a game's action log in version order.
func (s *Store) GameActions(ctx context.Context, gameID int64) ([]StoredAction, error) {
	rows, err := s.query(ctx, `SELECT version, seat, actor, action_json FROM game_actions WHERE game_id = ?
		ORDER BY version`, gameID)
	if err != nil {
		return nil, fmt.Errorf("list actions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []StoredAction
	for rows.Next() {
		var a StoredAction
		var raw string
		if err := rows.Scan(&a.Version, &a.Seat, &a.Actor, &raw); err != nil {
			return nil, fmt.Errorf("scan action: %w", err)
		}
		a.Action = []byte(raw)
		out = append(out, a)
	}
	return out, rows.Err()
}
