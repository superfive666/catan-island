package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// UserRow is a user as the admin lists it. google_sub is read only as "is it set" (Kind), never its value.
type UserRow struct {
	ID          int64
	Nickname    string
	Gender      string
	Kind        string // "google" or "dev"
	GamesPlayed int64
	Wins        int64
	Losses      int64
	CreatedAt   int64
	UpdatedAt   int64
	LastLoginAt *int64
	BannedAt    *int64
	BanReason   *string
}

const userRowCols = `u.id, u.nickname, u.gender, CASE WHEN u.google_sub IS NOT NULL THEN 'google' ELSE 'dev' END,
	u.games_played, u.wins, u.losses, u.created_at, u.updated_at, u.last_login_at, u.banned_at, u.ban_reason`

func scanUserRow(row interface{ Scan(...any) error }) (UserRow, error) {
	var u UserRow
	var last, banned sql.NullInt64
	var reason sql.NullString
	err := row.Scan(&u.ID, &u.Nickname, &u.Gender, &u.Kind, &u.GamesPlayed, &u.Wins, &u.Losses, &u.CreatedAt,
		&u.UpdatedAt, &last, &banned, &reason)
	if last.Valid {
		u.LastLoginAt = &last.Int64
	}
	if banned.Valid {
		u.BannedAt = &banned.Int64
	}
	if reason.Valid {
		u.BanReason = &reason.String
	}
	return u, err
}

// UserQuery is a validated user search. Sort and Order are keys of UserSorts and "asc"/"desc"; anything else is
// rejected before any SQL is built.
type UserQuery struct {
	Q      string // lowercased search text; matched as a literal substring of the nickname
	ID     int64  // exact id match, or -1
	Status string // all, active, banned
	Kind   string // all, google, dev
	Sort   string
	Order  string
	Limit  int
	Offset int
}

// UserSorts whitelists the user list's sort keys; each maps to a constant SQL fragment.
var UserSorts = map[string]string{
	"id":            "u.id",
	"created_at":    "u.created_at",
	"last_login_at": "CASE WHEN u.last_login_at IS NULL THEN 1 ELSE 0 END, u.last_login_at",
	"nickname":      "u.nickname",
	"games":         "u.games_played",
	"wins":          "u.wins",
	"win_rate":      "CASE WHEN u.games_played = 0 THEN 0 ELSE u.wins * 1.0 / u.games_played END",
}

// sortDirs whitelists the order direction.
var sortDirs = map[string]string{"asc": "ASC", "desc": "DESC"}

// ErrBadSort is returned for a sort key or order outside the whitelist.
var ErrBadSort = errors.New("sort not allowed")

// orderBy builds "<fragment> <DIR>, <tiebreak> <DIR>" from whitelisted constants only.
func orderBy(sorts map[string]string, sort, order, tiebreak string) (string, error) {
	col, ok := sorts[sort]
	dir, ok2 := sortDirs[order]
	if !ok || !ok2 {
		return "", ErrBadSort
	}
	return " ORDER BY " + col + " " + dir + ", " + tiebreak + " " + dir, nil
}

// escapeLike escapes LIKE wildcards with '\' (every LIKE here uses ESCAPE '\').
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ListUsers returns one page of users and the number matching the filters.
func (a *Analytics) ListUsers(ctx context.Context, q UserQuery) ([]UserRow, int64, error) {
	order, err := orderBy(UserSorts, q.Sort, q.Order, "u.id")
	if err != nil {
		return nil, 0, err
	}
	const where = ` FROM users u
		WHERE (? = '' OR LOWER(u.nickname) LIKE ? ESCAPE '\' OR u.id = ?)
		AND (? = 'all' OR (? = 'banned' AND u.banned_at IS NOT NULL) OR (? = 'active' AND u.banned_at IS NULL))
		AND (? = 'all' OR (? = 'google' AND u.google_sub IS NOT NULL) OR (? = 'dev' AND u.google_sub IS NULL))`
	args := []any{q.Q, "%" + escapeLike(q.Q) + "%", q.ID, q.Status, q.Status, q.Status, q.Kind, q.Kind, q.Kind}
	var total int64
	out := []UserRow{}
	err = a.read(ctx, func(c conn) error {
		if err := c.queryRow(ctx, `SELECT COUNT(*)`+where, args...).Scan(&total); err != nil {
			return err
		}
		rows, err := c.query(ctx, `SELECT `+userRowCols+where+order+` LIMIT ? OFFSET ?`,
			append(args, q.Limit, q.Offset)...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			u, err := scanUserRow(rows)
			if err != nil {
				return err
			}
			out = append(out, u)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	return out, total, nil
}

// UserByID returns one user, or ErrNotFound.
func (a *Analytics) UserByID(ctx context.Context, id int64) (UserRow, error) {
	var u UserRow
	err := a.read(ctx, func(c conn) error {
		var err error
		u, err = scanUserRow(c.queryRow(ctx, `SELECT `+userRowCols+` FROM users u WHERE u.id = ?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return UserRow{}, fmt.Errorf("user %d: %w", id, err)
	}
	return u, nil
}

// ActiveSessions counts a user's unexpired sessions.
func (a *Analytics) ActiveSessions(ctx context.Context, id, now int64) (int64, error) {
	return a.count(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id = ? AND expires_at > ?`, id, now)
}

// UserGameRow is one game a user sat in as a human.
type UserGameRow struct {
	GameID     int64
	RoomNumber string
	Status     string
	WinnerSeat *int
	StartedAt  int64
	FinishedAt *int64
	Seat       int
	LeftGame   bool
}

// UserRecentGames lists the 20 most recent games the user sat in as a human.
func (a *Analytics) UserRecentGames(ctx context.Context, id int64) ([]UserGameRow, error) {
	out := []UserGameRow{}
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, `SELECT g.id, r.number, g.status, g.winner_seat, g.started_at, g.finished_at,
			rs.seat, rs.left_game FROM room_seats rs JOIN games g ON g.room_id = rs.room_id
			JOIN rooms r ON r.id = rs.room_id WHERE rs.user_id = ? AND rs.kind = 'human'
			ORDER BY g.started_at DESC, g.id DESC LIMIT 20`, id)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var g UserGameRow
			var winner, finished sql.NullInt64
			var left int
			if err := rows.Scan(&g.GameID, &g.RoomNumber, &g.Status, &winner, &g.StartedAt, &finished, &g.Seat,
				&left); err != nil {
				return err
			}
			if winner.Valid {
				w := int(winner.Int64)
				g.WinnerSeat = &w
			}
			if finished.Valid {
				g.FinishedAt = &finished.Int64
			}
			g.LeftGame = left != 0
			out = append(out, g)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("user games: %w", err)
	}
	return out, nil
}

// KeyCount is a count per key (actor, status, kind).
type KeyCount struct {
	Seat int
	Key  string
	N    int64
}

func (a *Analytics) keyCounts(ctx context.Context, q string, withSeat bool, args ...any) ([]KeyCount, error) {
	out := []KeyCount{}
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, q, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var k KeyCount
			dst := []any{&k.Key, &k.N}
			if withSeat {
				dst = []any{&k.Seat, &k.Key, &k.N}
			}
			if err := rows.Scan(dst...); err != nil {
				return err
			}
			out = append(out, k)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("key counts: %w", err)
	}
	return out, nil
}

// UserActionMix counts the actions taken for a user's human seats, by actor.
func (a *Analytics) UserActionMix(ctx context.Context, id int64) ([]KeyCount, error) {
	return a.keyCounts(ctx, `SELECT ga.actor, COUNT(*) FROM game_actions ga JOIN games g ON g.id = ga.game_id
		JOIN room_seats rs ON rs.room_id = g.room_id AND rs.seat = ga.seat
		WHERE rs.user_id = ? AND rs.kind = 'human' GROUP BY ga.actor`, false, id)
}

// GameActorCounts counts one game's actions by seat and actor.
func (a *Analytics) GameActorCounts(ctx context.Context, gameID int64) ([]KeyCount, error) {
	return a.keyCounts(ctx, `SELECT seat, actor, COUNT(*) FROM game_actions WHERE game_id = ?
		GROUP BY seat, actor`, true, gameID)
}

// GameQuery is a validated game history query; Sort is a key of GameSorts.
type GameQuery struct {
	From   int64
	To     int64
	Status string // all, playing, finished, abandoned
	Sort   string
	Order  string
	Now    int64 // duration of a running game ends here
	Limit  int
	Offset int
}

// GameSorts whitelists the game list's sort keys.
var GameSorts = map[string]string{
	"started_at": "g.started_at",
	"duration":   "COALESCE(g.finished_at, ?) - g.started_at",
	"actions":    "g.version",
}

// ListGames returns one page of games and the number matching the filters.
func (a *Analytics) ListGames(ctx context.Context, q GameQuery) ([]GameRow, int64, error) {
	order, err := orderBy(GameSorts, q.Sort, q.Order, "g.id")
	if err != nil {
		return nil, 0, err
	}
	const where = ` FROM games g JOIN rooms r ON r.id = g.room_id
		WHERE g.started_at >= ? AND g.started_at < ? AND (? = 'all' OR g.status = ?)`
	args := []any{q.From, q.To, q.Status, q.Status}
	pageArgs := append([]any{}, args...)
	if q.Sort == "duration" {
		pageArgs = append(pageArgs, q.Now)
	}
	pageArgs = append(pageArgs, q.Limit, q.Offset)
	var total int64
	out := []GameRow{}
	err = a.read(ctx, func(c conn) error {
		if err := c.queryRow(ctx, `SELECT COUNT(*)`+where, args...).Scan(&total); err != nil {
			return err
		}
		rows, err := c.query(ctx, `SELECT `+gameRowCols+where+order+` LIMIT ? OFFSET ?`, pageArgs...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			g, err := scanGameRow(rows)
			if err != nil {
				return err
			}
			out = append(out, g)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list games: %w", err)
	}
	return out, total, nil
}

// GameByID returns one game, or ErrNotFound.
func (a *Analytics) GameByID(ctx context.Context, id int64) (GameRow, error) {
	var g GameRow
	err := a.read(ctx, func(c conn) error {
		var err error
		g, err = scanGameRow(c.queryRow(ctx, `SELECT `+gameRowCols+` FROM games g JOIN rooms r ON r.id = g.room_id
			WHERE g.id = ?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return GameRow{}, fmt.Errorf("game %d: %w", id, err)
	}
	return g, nil
}

// RecentGames lists the newest games (overview), at most limit.
func (a *Analytics) RecentGames(ctx context.Context, limit int) ([]GameRow, error) {
	out := []GameRow{}
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, `SELECT `+gameRowCols+` FROM games g JOIN rooms r ON r.id = g.room_id
			ORDER BY g.started_at DESC, g.id DESC LIMIT ?`, limit)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			g, err := scanGameRow(rows)
			if err != nil {
				return err
			}
			out = append(out, g)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("recent games: %w", err)
	}
	return out, nil
}
