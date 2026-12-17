// Package store persists users, sessions, rooms and games in SQLite or PostgreSQL (docs/ARCHITECTURE.md §3).
//
// Both dialects share one set of queries through database/sql: queries are written once with portable SQL and `?`
// placeholders, which are rebound to `$n` for PostgreSQL. Only DDL differs, so each dialect has its own migration
// directory with identically named files. All SQL is static and parameterized. This skeleton opens the database and
// applies migrations; the repositories are added by wp/backend.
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
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	_ "modernc.org/sqlite"             // registers the "sqlite" database/sql driver
)

//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
var migrations embed.FS

// Drivers selectable by configuration.
const (
	DriverSQLite   = "sqlite"
	DriverPostgres = "postgres"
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
	db      *sql.DB
	dialect dialect
}

// dialect holds every difference between the databases; shared queries never branch on the driver.
type dialect struct {
	name string
	// lockSQL serializes concurrent migrators (empty for SQLite, whose immediate transactions already do).
	lockSQL string
}

var (
	sqliteDialect   = dialect{name: DriverSQLite}
	postgresDialect = dialect{name: DriverPostgres, lockSQL: "SELECT pg_advisory_xact_lock(7240001)"}
)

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
	s := &Store{db: db, dialect: d}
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
func (s *Store) Driver() string { return s.dialect.name }

// Ping checks the database is reachable (readiness probe).
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// Close releases the database.
func (s *Store) Close() error { return s.db.Close() }

// rebind turns portable `?` placeholders into the dialect's form. Queries are static, so no `?` ever appears inside
// a string literal.
func (d dialect) rebind(q string) string {
	if d.name != DriverPostgres {
		return q
	}
	var b strings.Builder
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
	const create = `CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY, applied_at BIGINT NOT NULL)`
	if _, err := s.db.ExecContext(ctx, create); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	names, err := migrationNames(s.dialect.name)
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

func (s *Store) applyMigration(ctx context.Context, name string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if s.dialect.lockSQL != "" {
		if _, err := tx.ExecContext(ctx, s.dialect.lockSQL); err != nil {
			return err
		}
	}
	var applied int
	q := s.dialect.rebind(`SELECT COUNT(*) FROM schema_migrations WHERE name = ?`)
	if err := tx.QueryRowContext(ctx, q, name).Scan(&applied); err != nil {
		return err
	}
	if applied > 0 {
		return nil
	}
	body, err := migrations.ReadFile(path.Join("migrations", s.dialect.name, name))
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return err
	}
	ins := s.dialect.rebind(`INSERT INTO schema_migrations (name, applied_at) VALUES (?, ?)`)
	if _, err := tx.ExecContext(ctx, ins, name, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}
