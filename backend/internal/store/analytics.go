package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"
)

// Analytics is the admin's read-only database handle (docs/ADMIN-DESIGN.md §5.3). It never shares the game's
// connection: SQLite readers use their own read-only connections (WAL lets them run beside the single writer) and
// PostgreSQL a separate pool of two; every call runs in a read-only transaction with a timeout, and scans stop at a
// row cap, newest first. It never runs migrations and never reads games.init_json.
type Analytics struct {
	conn
	db   *sql.DB
	path string // SQLite file, for the size report

	// Timeout bounds each call; ActionCap and GameCap bound each scan (tests lower them).
	Timeout   time.Duration
	ActionCap int
	GameCap   int
}

// Analytics defaults (§5.3).
const (
	analyticsConns      = 2
	analyticsTimeout    = 5 * time.Second
	defaultActionCap    = 1_000_000
	defaultGameCap      = 20_000
	analyticsPingWindow = 30 * time.Second
)

// ErrReadOnlyTx is returned when the analytics handle cannot open a read-only transaction.
var ErrReadOnlyTx = errors.New("analytics: read-only transaction")

// OpenAnalytics opens the read-only handle on the database of o. Call it after Open, which migrates.
func OpenAnalytics(ctx context.Context, o Options) (*Analytics, error) {
	var (
		db   *sql.DB
		d    dialect
		path string
		err  error
	)
	switch o.Driver {
	case DriverSQLite, "":
		db, err = openSQLiteReadOnly(o.DSN)
		d, path = sqliteDialect, o.DSN
	case DriverPostgres:
		o.MaxOpenConns = analyticsConns
		o.ConnectTimeout = analyticsPingWindow
		db, err = openPostgres(ctx, o)
		d = postgresDialect
	default:
		return nil, fmt.Errorf("unknown database driver %q", o.Driver)
	}
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(analyticsConns)
	db.SetMaxIdleConns(analyticsConns)
	return &Analytics{conn: conn{q: db, d: d}, db: db, path: path, Timeout: analyticsTimeout,
		ActionCap: defaultActionCap, GameCap: defaultGameCap}, nil
}

func openSQLiteReadOnly(file string) (*sql.DB, error) {
	if file == "" {
		return nil, errors.New("sqlite: empty database path")
	}
	q := url.Values{"mode": {"ro"}}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "query_only(1)")
	db, err := sql.Open("sqlite", "file:"+file+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("open sqlite read-only: %w", err)
	}
	return db, nil
}

// Close releases the handle.
func (a *Analytics) Close() error { return a.db.Close() }

// Driver names the database in use.
func (a *Analytics) Driver() string { return a.d.name }

// read runs fn in a read-only transaction bounded by Timeout. A timeout surfaces as context.DeadlineExceeded.
func (a *Analytics) read(ctx context.Context, fn func(conn) error) error {
	ctx, cancel := context.WithTimeout(ctx, a.Timeout)
	defer cancel()
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %w", ErrReadOnlyTx, err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(conn{q: tx, d: a.d}); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%w: %w", ctx.Err(), err)
		}
		return err
	}
	return nil
}

// count runs a single-value COUNT/SUM query.
func (a *Analytics) count(ctx context.Context, q string, args ...any) (int64, error) {
	var n int64
	err := a.read(ctx, func(c conn) error { return c.queryRow(ctx, q, args...).Scan(&n) })
	return n, err
}

// Span is a half-open time range [From, To) in unix seconds; Offset (seconds) shifts day buckets to local days.
type Span struct {
	From   int64
	To     int64
	Offset int64
}

// DayCount is a count in a local day bucket: Day = (t + Offset) / 86400.
type DayCount struct {
	Day int64
	Key string // the second grouping column (game status, actor), empty when there is none
	N   int64
}

func (a *Analytics) dayCounts(ctx context.Context, q string, keyed bool, args ...any) ([]DayCount, error) {
	out := []DayCount{}
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, q, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var d DayCount
			dst := []any{&d.Day, &d.N}
			if keyed {
				dst = []any{&d.Day, &d.Key, &d.N}
			}
			if err := rows.Scan(dst...); err != nil {
				return err
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("day counts: %w", err)
	}
	return out, nil
}

// NewUsersByDay counts accounts created per local day.
func (a *Analytics) NewUsersByDay(ctx context.Context, s Span) ([]DayCount, error) {
	return a.dayCounts(ctx, `SELECT (created_at + ?) / 86400, COUNT(*) FROM users
		WHERE created_at >= ? AND created_at < ? GROUP BY 1`, false, s.Offset, s.From, s.To)
}

// SeatedByDay counts distinct humans who took a seat per local day ("players seated").
func (a *Analytics) SeatedByDay(ctx context.Context, s Span) ([]DayCount, error) {
	return a.dayCounts(ctx, `SELECT (joined_at + ?) / 86400, COUNT(DISTINCT user_id) FROM room_seats
		WHERE kind = 'human' AND joined_at >= ? AND joined_at < ? GROUP BY 1`, false, s.Offset, s.From, s.To)
}

// RoomsByDay counts rooms created per local day.
func (a *Analytics) RoomsByDay(ctx context.Context, s Span) ([]DayCount, error) {
	return a.dayCounts(ctx, `SELECT (created_at + ?) / 86400, COUNT(*) FROM rooms
		WHERE created_at >= ? AND created_at < ? GROUP BY 1`, false, s.Offset, s.From, s.To)
}

// GamesByDay counts games by the local day they started and their status (Key).
func (a *Analytics) GamesByDay(ctx context.Context, s Span) ([]DayCount, error) {
	return a.dayCounts(ctx, `SELECT (started_at + ?) / 86400, status, COUNT(*) FROM games
		WHERE started_at >= ? AND started_at < ? GROUP BY 1, 2`, true, s.Offset, s.From, s.To)
}

// ActionsByDay counts actions by local day and actor (Key).
func (a *Analytics) ActionsByDay(ctx context.Context, s Span) ([]DayCount, error) {
	return a.dayCounts(ctx, `SELECT (created_at + ?) / 86400, actor, COUNT(*) FROM game_actions
		WHERE created_at >= ? AND created_at < ? GROUP BY 1, 2`, true, s.Offset, s.From, s.To)
}

// DistinctSeated counts distinct humans who took a seat in [from, to).
func (a *Analytics) DistinctSeated(ctx context.Context, from, to int64) (int64, error) {
	return a.count(ctx, `SELECT COUNT(DISTINCT user_id) FROM room_seats WHERE kind = 'human' AND joined_at >= ?
		AND joined_at < ?`, from, to)
}

// ReturningPlayers counts distinct humans seated in [from, to) whose account predates from.
func (a *Analytics) ReturningPlayers(ctx context.Context, from, to int64) (int64, error) {
	return a.count(ctx, `SELECT COUNT(DISTINCT rs.user_id) FROM room_seats rs JOIN users u ON u.id = rs.user_id
		WHERE rs.kind = 'human' AND rs.joined_at >= ? AND rs.joined_at < ? AND u.created_at < ?`, from, to, from)
}

// DayTotals are one window's headline counts (overview today / yesterday).
type DayTotals struct {
	NewUsers       int64
	PlayersSeated  int64
	GamesStarted   int64
	GamesFinished  int64
	GamesAbandoned int64
}

// Totals reads DayTotals for [from, to): finished and abandoned by finished_at, started by started_at.
func (a *Analytics) Totals(ctx context.Context, from, to int64) (DayTotals, error) {
	var t DayTotals
	err := a.read(ctx, func(c conn) error {
		for _, q := range []struct {
			dst *int64
			sql string
		}{
			{&t.NewUsers, `SELECT COUNT(*) FROM users WHERE created_at >= ? AND created_at < ?`},
			{&t.PlayersSeated, `SELECT COUNT(DISTINCT user_id) FROM room_seats WHERE kind = 'human'
				AND joined_at >= ? AND joined_at < ?`},
			{&t.GamesStarted, `SELECT COUNT(*) FROM games WHERE started_at >= ? AND started_at < ?`},
			{&t.GamesFinished, `SELECT COUNT(*) FROM games WHERE status = 'finished' AND finished_at >= ?
				AND finished_at < ?`},
			{&t.GamesAbandoned, `SELECT COUNT(*) FROM games WHERE status = 'abandoned' AND finished_at >= ?
				AND finished_at < ?`},
		} {
			if err := c.queryRow(ctx, q.sql, from, to).Scan(q.dst); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return DayTotals{}, fmt.Errorf("totals: %w", err)
	}
	return t, nil
}

// AllTime are the overview's lifetime totals.
type AllTime struct {
	Users          int64
	BannedUsers    int64
	GamesFinished  int64
	GamesAbandoned int64
	Actions        int64
}

// AllTimeTotals reads the lifetime totals.
func (a *Analytics) AllTimeTotals(ctx context.Context) (AllTime, error) {
	var t AllTime
	err := a.read(ctx, func(c conn) error {
		if err := c.queryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN banned_at IS NOT NULL THEN 1 ELSE 0
			END), 0) FROM users`).Scan(&t.Users, &t.BannedUsers); err != nil {
			return err
		}
		if err := c.queryRow(ctx, `SELECT COUNT(*) FROM game_actions`).Scan(&t.Actions); err != nil {
			return err
		}
		rows, err := c.query(ctx, `SELECT status, COUNT(*) FROM games GROUP BY status`)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var status string
			var n int64
			if err := rows.Scan(&status, &n); err != nil {
				return err
			}
			switch status {
			case GameFinished:
				t.GamesFinished = n
			case GameAbandoned:
				t.GamesAbandoned = n
			}
		}
		return rows.Err()
	})
	if err != nil {
		return AllTime{}, fmt.Errorf("all-time totals: %w", err)
	}
	return t, nil
}

// FallbacksSince counts watchdog fallback actions since t.
func (a *Analytics) FallbacksSince(ctx context.Context, t int64) (int64, error) {
	return a.count(ctx, `SELECT COUNT(*) FROM game_actions WHERE actor = 'fallback' AND created_at >= ?`, t)
}

// AbandonedSince counts games abandoned since t.
func (a *Analytics) AbandonedSince(ctx context.Context, t int64) (int64, error) {
	return a.count(ctx, `SELECT COUNT(*) FROM games WHERE status = 'abandoned' AND finished_at >= ?`, t)
}

// OpsSample is one concurrency sample.
type OpsSample struct {
	At           int64
	Online       int64
	RoomsOpen    int64
	RoomsPlaying int64
}

// OpsSamples lists the samples in [from, to), oldest first.
func (a *Analytics) OpsSamples(ctx context.Context, from, to int64) ([]OpsSample, error) {
	out := []OpsSample{}
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, `SELECT at, online, rooms_open, rooms_playing FROM ops_samples WHERE at >= ?
			AND at < ? ORDER BY at`, from, to)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var s OpsSample
			if err := rows.Scan(&s.At, &s.Online, &s.RoomsOpen, &s.RoomsPlaying); err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("ops samples: %w", err)
	}
	return out, nil
}

// FirstSample returns the oldest sample time, or nil when there is none.
func (a *Analytics) FirstSample(ctx context.Context) (*int64, error) {
	return a.optionalInt(ctx, `SELECT MIN(at) FROM ops_samples`)
}

// LastSample returns the newest sample time, or nil when there is none.
func (a *Analytics) LastSample(ctx context.Context) (*int64, error) {
	return a.optionalInt(ctx, `SELECT MAX(at) FROM ops_samples`)
}

func (a *Analytics) optionalInt(ctx context.Context, q string) (*int64, error) {
	var v sql.NullInt64
	if err := a.read(ctx, func(c conn) error { return c.queryRow(ctx, q).Scan(&v) }); err != nil {
		return nil, fmt.Errorf("optional value: %w", err)
	}
	if !v.Valid {
		return nil, nil
	}
	return &v.Int64, nil
}

// systemTables are the tables whose row counts the system page shows (fixed names, never input).
var systemTables = []string{"users", "sessions", "rooms", "games", "game_actions", "admin_audit", "ops_samples"}

// TableCounts counts the rows of every system table.
func (a *Analytics) TableCounts(ctx context.Context) (map[string]int64, error) {
	out := make(map[string]int64, len(systemTables))
	err := a.read(ctx, func(c conn) error {
		for _, t := range systemTables {
			var n int64
			if err := c.queryRow(ctx, `SELECT COUNT(*) FROM `+t).Scan(&n); err != nil {
				return err
			}
			out[t] = n
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("table counts: %w", err)
	}
	return out, nil
}

// Migrations lists the applied migrations in order.
func (a *Analytics) Migrations(ctx context.Context) ([]string, error) {
	out := []string{}
	err := a.read(ctx, func(c conn) error {
		rows, err := c.query(ctx, `SELECT name FROM schema_migrations ORDER BY name`)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				return err
			}
			out = append(out, n)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	return out, nil
}

// SizeBytes reports the database size: the SQLite file plus its WAL, or pg_database_size. Nil when unknown.
func (a *Analytics) SizeBytes(ctx context.Context) (*int64, error) {
	if a.d.sizeSQL == "" {
		st, err := os.Stat(a.path)
		if err != nil {
			return nil, nil // an unknown size is not an error for the system page
		}
		n := st.Size()
		if wal, err := os.Stat(a.path + "-wal"); err == nil {
			n += wal.Size()
		}
		return &n, nil
	}
	n, err := a.count(ctx, a.d.sizeSQL)
	if err != nil {
		return nil, fmt.Errorf("database size: %w", err)
	}
	return &n, nil
}
