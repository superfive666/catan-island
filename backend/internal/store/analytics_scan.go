package store

import (
	"context"
	"database/sql"
	"fmt"
)

// Scans stream rows newest first into a callback and stop at the cap, so a truncated answer covers the most recent
// data and no scan holds its whole result in memory (docs/ADMIN-DESIGN.md §5.3).

// ScanResult says how many rows a scan read and whether it stopped at its cap.
type ScanResult struct {
	Scanned   int
	Truncated bool
}

// GameRow is one game with its room settings. State is games.state_json (decoded into narrow public structs by the
// caller); games.init_json is never read.
type GameRow struct {
	ID         int64
	RoomID     int64
	RoomNumber string
	Status     string
	WinnerSeat *int
	StartedAt  int64
	FinishedAt *int64
	Version    int64
	MaxPlayers int
	MaxRounds  int
	State      string
}

const gameRowCols = `g.id, g.room_id, r.number, g.status, g.winner_seat, g.started_at, g.finished_at, g.version,
	r.max_players, r.max_rounds, g.state_json`

func scanGameRow(rows interface{ Scan(...any) error }) (GameRow, error) {
	var g GameRow
	var winner, finished sql.NullInt64
	err := rows.Scan(&g.ID, &g.RoomID, &g.RoomNumber, &g.Status, &winner, &g.StartedAt, &finished, &g.Version,
		&g.MaxPlayers, &g.MaxRounds, &g.State)
	if winner.Valid {
		w := int(winner.Int64)
		g.WinnerSeat = &w
	}
	if finished.Valid {
		g.FinishedAt = &finished.Int64
	}
	return g, err
}

// ScanGames streams the games started in [from, to), newest first, at most GameCap; finishedOnly keeps finished
// games with a winner.
func (a *Analytics) ScanGames(ctx context.Context, from, to int64, finishedOnly bool,
	fn func(GameRow)) (ScanResult, error) {
	var res ScanResult
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, `SELECT `+gameRowCols+` FROM games g JOIN rooms r ON r.id = g.room_id
			WHERE g.started_at >= ? AND g.started_at < ?
			AND (? = 0 OR (g.status = 'finished' AND g.winner_seat IS NOT NULL))
			ORDER BY g.started_at DESC, g.id DESC`, from, to, boolInt(finishedOnly))
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			if res.Scanned >= a.GameCap {
				res.Truncated = true
				return nil
			}
			g, err := scanGameRow(rows)
			if err != nil {
				return err
			}
			res.Scanned++
			fn(g)
		}
		return rows.Err()
	})
	if err != nil {
		return ScanResult{}, fmt.Errorf("scan games: %w", err)
	}
	return res, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// SeatRow is one seat of a game.
type SeatRow struct {
	GameID   int64
	Seat     int
	Kind     string
	UserID   *int64
	Nickname *string
	BotName  *string
	LeftGame bool
}

func scanSeatRow(rows interface{ Scan(...any) error }) (SeatRow, error) {
	var s SeatRow
	var user sql.NullInt64
	var nick, bot sql.NullString
	var left int
	err := rows.Scan(&s.GameID, &s.Seat, &s.Kind, &user, &nick, &bot, &left)
	if user.Valid {
		s.UserID = &user.Int64
	}
	if nick.Valid {
		s.Nickname = &nick.String
	}
	if bot.Valid {
		s.BotName = &bot.String
	}
	s.LeftGame = left != 0
	return s, err
}

const seatRowCols = `g.id, rs.seat, rs.kind, rs.user_id, u.nickname, rs.bot_name, rs.left_game`

func (a *Analytics) seatRows(ctx context.Context, q string, args ...any) ([]SeatRow, error) {
	out := []SeatRow{}
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, q, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			s, err := scanSeatRow(rows)
			if err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("seats: %w", err)
	}
	return out, nil
}

// SeatsInRange lists the seats of every game started in [from, to) (finished games only when finishedOnly).
func (a *Analytics) SeatsInRange(ctx context.Context, from, to int64, finishedOnly bool) ([]SeatRow, error) {
	return a.seatRows(ctx, `SELECT `+seatRowCols+` FROM room_seats rs JOIN games g ON g.room_id = rs.room_id
		LEFT JOIN users u ON u.id = rs.user_id WHERE g.started_at >= ? AND g.started_at < ?
		AND (? = 0 OR g.status = 'finished') ORDER BY g.id, rs.seat`, from, to, boolInt(finishedOnly))
}

// GameSeats lists one game's seats in seat order.
func (a *Analytics) GameSeats(ctx context.Context, gameID int64) ([]SeatRow, error) {
	return a.seatRows(ctx, `SELECT `+seatRowCols+` FROM room_seats rs JOIN games g ON g.room_id = rs.room_id
		LEFT JOIN users u ON u.id = rs.user_id WHERE g.id = ? ORDER BY rs.seat`, gameID)
}

// ActionRow is one stored action: who produced it and the engine JSON.
type ActionRow struct {
	Seat   int
	Actor  string
	Action string
}

// ScanActions streams the actions created in [from, to), newest first, at most ActionCap. A non-empty prefix keeps
// only rows whose action_json starts with it (the engine writes "type" first, so the prefix selects one type).
func (a *Analytics) ScanActions(ctx context.Context, from, to int64, prefix string,
	fn func(ActionRow)) (ScanResult, error) {
	like := escapeLike(prefix) + "%"
	var res ScanResult
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, `SELECT seat, actor, action_json FROM game_actions
			WHERE created_at >= ? AND created_at < ? AND action_json LIKE ? ESCAPE '\'
			ORDER BY created_at DESC, game_id DESC, version DESC`, from, to, like)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			if res.Scanned >= a.ActionCap {
				res.Truncated = true
				return nil
			}
			var r ActionRow
			if err := rows.Scan(&r.Seat, &r.Actor, &r.Action); err != nil {
				return err
			}
			res.Scanned++
			fn(r)
		}
		return rows.Err()
	})
	if err != nil {
		return ScanResult{}, fmt.Errorf("scan actions: %w", err)
	}
	return res, nil
}

// GameActionLog streams one game's actions in version order, at most limit rows.
func (a *Analytics) GameActionLog(ctx context.Context, gameID int64, limit int, fn func(ActionRow)) error {
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, `SELECT seat, actor, action_json FROM game_actions WHERE game_id = ?
			ORDER BY version LIMIT ?`, gameID, limit)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var r ActionRow
			if err := rows.Scan(&r.Seat, &r.Actor, &r.Action); err != nil {
				return err
			}
			fn(r)
		}
		return rows.Err()
	})
	if err != nil {
		return fmt.Errorf("game action log: %w", err)
	}
	return nil
}

// FallbackGame is a game with watchdog fallbacks in a range.
type FallbackGame struct {
	GameID     int64
	RoomNumber string
	StartedAt  int64
	Fallbacks  int64
}

// FallbackGames lists the ten games with the most fallback actions created in [from, to).
func (a *Analytics) FallbackGames(ctx context.Context, from, to int64) ([]FallbackGame, error) {
	out := []FallbackGame{}
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, `SELECT ga.game_id, r.number, g.started_at, COUNT(*) FROM game_actions ga
			JOIN games g ON g.id = ga.game_id JOIN rooms r ON r.id = g.room_id
			WHERE ga.actor = 'fallback' AND ga.created_at >= ? AND ga.created_at < ?
			GROUP BY ga.game_id, r.number, g.started_at ORDER BY 4 DESC, 1 DESC LIMIT 10`, from, to)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var f FallbackGame
			if err := rows.Scan(&f.GameID, &f.RoomNumber, &f.StartedAt, &f.Fallbacks); err != nil {
				return err
			}
			out = append(out, f)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("fallback games: %w", err)
	}
	return out, nil
}

// GamesAndActions counts the games started in [from, to) and the actions they hold (sum of versions).
func (a *Analytics) GamesAndActions(ctx context.Context, from, to int64) (games, actions int64, err error) {
	err = a.read(ctx, func(c conn) error {
		return c.queryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(version), 0) FROM games WHERE started_at >= ?
			AND started_at < ?`, from, to).Scan(&games, &actions)
	})
	if err != nil {
		return 0, 0, fmt.Errorf("games and actions: %w", err)
	}
	return games, actions, nil
}
