// Package store persists users, sessions, rooms and games in SQLite or PostgreSQL (docs/ARCHITECTURE.md §3).
//
// Both dialects share one set of queries through database/sql: queries are written once with portable SQL and `?`
// placeholders, which are rebound to `$n` for PostgreSQL, and new ids come from `INSERT … RETURNING id`. Only DDL
// differs, so each dialect has its own migration directory with identically named files. Every other difference
// (placeholders, unique-violation mapping, migration lock) lives in the dialect value. All SQL is static and
// parameterized; the one-active-room invariants are partial unique indexes in both dialects.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
var migrations embed.FS

// Drivers selectable by configuration.
const (
	DriverSQLite   = "sqlite"
	DriverPostgres = "postgres"
)

// Store errors. Unique violations are mapped to these so callers never parse driver errors.
var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyInRoom = errors.New("user already holds an active seat or owns an active room")
	ErrNumberTaken   = errors.New("room number in use")
	ErrSeatTaken     = errors.New("seat taken")
)

// Options selects and tunes the database.
type Options struct {
	Driver string // DriverSQLite (default) or DriverPostgres
	// DSN is the SQLite file path, or a PostgreSQL URL / keyword string (never logged: it may hold a password).
	DSN string
	// MaxOpenConns caps the PostgreSQL pool (default 10). SQLite always uses one connection.
	MaxOpenConns int
	// ConnectTimeout bounds how long Open waits for PostgreSQL to become reachable (default 30s).
	ConnectTimeout time.Duration
}

// Store is the SQL repository.
type Store struct {
	conn
	db *sql.DB
}

// Open connects to the configured database and applies pending migrations.
func Open(ctx context.Context, o Options) (*Store, error) {
	var (
		db  *sql.DB
		d   dialect
		err error
	)
	switch o.Driver {
	case DriverSQLite, "":
		db, err = openSQLite(o.DSN)
		d = sqliteDialect
	case DriverPostgres:
		db, err = openPostgres(ctx, o)
		d = postgresDialect
	default:
		return nil, fmt.Errorf("unknown database driver %q", o.Driver)
	}
	if err != nil {
		return nil, err
	}
	s := &Store{conn: conn{q: db, d: d}, db: db}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func openSQLite(file string) (*sql.DB, error) {
	if file == "" {
		return nil, errors.New("sqlite: empty database path")
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	// busy_timeout first so later pragmas wait instead of failing; immediate transactions take the write lock at
	// BEGIN so concurrent writers queue instead of failing a lock upgrade.
	q := url.Values{"_txlock": {"immediate"}}
	for _, p := range []string{"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)"} {
		q.Add("_pragma", p)
	}
	db, err := sql.Open("sqlite", "file:"+file+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite has one writer anyway; one connection avoids SQLITE_BUSY under load
	return db, nil
}

const (
	defaultMaxOpenConns   = 10
	defaultConnectTimeout = 30 * time.Second
	connectRetryInterval  = time.Second
)

func openPostgres(ctx context.Context, o Options) (*sql.DB, error) {
	if o.DSN == "" {
		return nil, errors.New("postgres: empty DSN")
	}
	db, err := sql.Open("pgx", o.DSN)
	if err != nil {
		// The parse error can quote the DSN, password included: never wrap it.
		return nil, errors.New("postgres: invalid DSN")
	}
	maxConns := o.MaxOpenConns
	if maxConns <= 0 {
		maxConns = defaultMaxOpenConns
	}
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxConns)
	db.SetConnMaxLifetime(30 * time.Minute) // rotate through failovers / DNS changes
	db.SetConnMaxIdleTime(5 * time.Minute)
	timeout := o.ConnectTimeout
	if timeout <= 0 {
		timeout = defaultConnectTimeout
	}
	if err := waitReachable(ctx, db, timeout); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// waitReachable retries Ping so the server may start before its database (compose, Kubernetes).
func waitReachable(ctx context.Context, db *sql.DB, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		err := db.PingContext(ctx)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("postgres not reachable within %s: %w", timeout, err)
		case <-time.After(connectRetryInterval):
		}
	}
}

// Driver names the database in use.
func (s *Store) Driver() string { return s.d.name }

// Ping checks the database is reachable (readiness probe).
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// Close releases the database.
func (s *Store) Close() error { return s.db.Close() }

// dialect holds every difference between the databases; shared queries never branch on the driver.
type dialect struct {
	name        string
	dollarBinds bool // rebind `?` to `$1, $2, …`
	// lockSQL serializes concurrent migrators (empty for SQLite, whose immediate transactions already do).
	lockSQL string
	// constraint names the violated unique constraint of a driver error, or "" if err is not one.
	constraint func(error) string
	// sizeSQL reports the database size in bytes (empty for SQLite, whose size is the file's); it is the only
	// dialect-specific read the admin adds (docs/ADMIN-DESIGN.md §7.6).
	sizeSQL string
}

// pgMigrationLockKey is an arbitrary app-wide key for pg_advisory_xact_lock.
const pgMigrationLockKey = 7240001

var (
	sqliteDialect = dialect{
		name: DriverSQLite,
		constraint: func(err error) string {
			var se *sqlite.Error
			if !errors.As(err, &se) || se.Code() != sqlite3.SQLITE_CONSTRAINT_UNIQUE &&
				se.Code() != sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY {
				return ""
			}
			return se.Error() // "UNIQUE constraint failed: rooms.number"
		},
	}
	postgresDialect = dialect{
		name:        DriverPostgres,
		dollarBinds: true,
		lockSQL:     "SELECT pg_advisory_xact_lock(" + strconv.Itoa(pgMigrationLockKey) + ")",
		sizeSQL:     "SELECT pg_database_size(current_database())",
		constraint: func(err error) string {
			var pe *pgconn.PgError
			if !errors.As(err, &pe) || pe.Code != "23505" { // unique_violation
				return ""
			}
			return pe.ConstraintName
		},
	}
)

// rebind turns portable `?` placeholders into the dialect's form. Queries are static, so no `?` ever appears inside
// a string literal.
func (d dialect) rebind(q string) string {
	if !d.dollarBinds || !strings.Contains(q, "?") {
		return q
	}
	var b strings.Builder
	b.Grow(len(q) + 8)
	n := 0
	for _, r := range q {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// uniqueViolations maps constraint identifiers to domain errors: SQLite reports "table.column", PostgreSQL the
// constraint or index name (both fixed by the migrations).
var uniqueViolations = []struct {
	match []string
	err   error
}{
	{[]string{"rooms.number", "rooms_active_number"}, ErrNumberTaken},
	{[]string{"rooms.owner_id", "rooms_active_owner", "room_seats.user_id", "room_seats_active_user"},
		ErrAlreadyInRoom},
	{[]string{"room_seats.room_id", "room_seats_pkey"}, ErrSeatTaken},
}

// uniqueViolation maps a unique constraint failure to a domain error, or returns err unchanged.
func (d dialect) uniqueViolation(err error) error {
	c := d.constraint(err)
	if c == "" {
		return err
	}
	names := constraintNames(c)
	for _, v := range uniqueViolations {
		for _, m := range v.match {
			if slices.Contains(names, m) {
				return v.err
			}
		}
	}
	return err
}

// constraintNames splits a constraint identifier into names: a PostgreSQL constraint name as is, or the columns of
// a SQLite message "… UNIQUE constraint failed: t.a, t.b (2067)".
func constraintNames(c string) []string {
	const marker = "constraint failed: "
	i := strings.LastIndex(c, marker)
	if i < 0 {
		return []string{c}
	}
	cols, _, _ := strings.Cut(c[i+len(marker):], " (")
	return strings.Split(cols, ", ")
}

// querier is satisfied by *sql.DB and *sql.Tx.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// conn runs portable queries on a database or transaction, rebinding placeholders for the dialect.
type conn struct {
	q querier
	d dialect
}

func (c conn) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return c.q.ExecContext(ctx, c.d.rebind(query), args...)
}

func (c conn) query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return c.q.QueryContext(ctx, c.d.rebind(query), args...)
}

func (c conn) queryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return c.q.QueryRowContext(ctx, c.d.rebind(query), args...)
}

// tx runs fn in one transaction, committing on a nil error.
func (s *Store) tx(ctx context.Context, fn func(conn) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	if err := fn(conn{q: tx, d: s.d}); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// migrationNames lists a dialect's migration files in order.
func migrationNames(dialectName string) ([]string, error) {
	entries, err := fs.ReadDir(migrations, path.Join("migrations", dialectName))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names, nil
}

// migrate applies every pending migration, each in its own transaction, recording it in schema_migrations.
func (s *Store) migrate(ctx context.Context) error {
	names, err := migrationNames(s.d.name)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := s.applyMigration(ctx, name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

// applyMigration applies one migration in its own transaction. On PostgreSQL an advisory transaction lock is taken
// first, so servers starting at once wait for each other and then see the migration as applied.
func (s *Store) applyMigration(ctx context.Context, name string) error {
	return s.tx(ctx, func(c conn) error {
		if s.d.lockSQL != "" {
			if _, err := c.exec(ctx, s.d.lockSQL); err != nil {
				return err
			}
		}
		if _, err := c.exec(ctx,
			`CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY, applied_at BIGINT NOT NULL)`,
		); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int
		if err := c.queryRow(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE name = ?`, name).
			Scan(&applied); err != nil || applied > 0 {
			return err
		}
		body, err := migrations.ReadFile(path.Join("migrations", s.d.name, name))
		if err != nil {
			return err
		}
		if _, err := c.exec(ctx, string(body)); err != nil {
			return err
		}
		_, err = c.exec(ctx, `INSERT INTO schema_migrations (name, applied_at) VALUES (?, ?)`, name,
			time.Now().Unix())
		return err
	})
}
