package store

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// openTest opens a temp SQLite store, or the PostgreSQL in CATAN_TEST_POSTGRES_DSN (make test-pg).
func openTest(t *testing.T) *Store {
	t.Helper()
	o := Options{Driver: DriverSQLite, DSN: filepath.Join(t.TempDir(), "test.db")}
	if dsn := os.Getenv("CATAN_TEST_POSTGRES_DSN"); dsn != "" {
		o = Options{Driver: DriverPostgres, DSN: dsn}
	}
	s, err := Open(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpenMigratesIdempotently(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	names, _ := migrationNames(s.Driver())
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != len(names) {
		t.Fatalf("%d migrations recorded, want %d", n, len(names))
	}
}

// TestOneActiveSeatPerUser checks the partial unique index behind the one-active-room invariant.
func TestOneActiveSeatPerUser(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	exec := func(q string, args ...any) error {
		_, err := s.db.ExecContext(ctx, s.dialect.rebind(q), args...)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(exec(`INSERT INTO users (id, dev_username, nickname, created_at, updated_at) VALUES (1, 'ada', 'Ada', 0, 0)`))
	for _, id := range []int{1, 2} {
		must(exec(`INSERT INTO rooms (id, number, owner_id, status, max_players, max_rounds, created_at, updated_at)
			VALUES (?, ?, 1, 'closed', 4, 60, 0, 0)`, id, strconv.Itoa(100000+id)))
	}
	must(exec(`INSERT INTO room_seats (room_id, seat, kind, user_id, joined_at) VALUES (1, 0, 'human', 1, 0)`))
	err := exec(`INSERT INTO room_seats (room_id, seat, kind, user_id, joined_at) VALUES (2, 0, 'human', 1, 0)`)
	if err == nil {
		t.Fatal("a second active seat for the same user was accepted")
	}
}

func TestRebind(t *testing.T) {
	q := `SELECT a FROM t WHERE b = ? AND c = ?`
	if got := postgresDialect.rebind(q); got != `SELECT a FROM t WHERE b = $1 AND c = $2` {
		t.Errorf("postgres: %s", got)
	}
	if got := sqliteDialect.rebind(q); got != q {
		t.Errorf("sqlite: %s", got)
	}
}

var createdObject = regexp.MustCompile(`(?i)CREATE (?:UNIQUE )?(?:TABLE|INDEX) (\w+)`)

// TestMigrationParity requires every migration in both dialects, creating the same objects.
func TestMigrationParity(t *testing.T) {
	lite, err := migrationNames(DriverSQLite)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := migrationNames(DriverPostgres)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(lite, pg) || len(lite) == 0 {
		t.Fatalf("migration files differ: sqlite %v, postgres %v", lite, pg)
	}
	for _, name := range lite {
		objects := func(d string) []string {
			body, err := migrations.ReadFile("migrations/" + d + "/" + name)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, m := range createdObject.FindAllStringSubmatch(string(body), -1) {
				out = append(out, m[1])
			}
			return out
		}
		if a, b := objects(DriverSQLite), objects(DriverPostgres); !slices.Equal(a, b) {
			t.Errorf("%s: sqlite creates %v, postgres %v", name, a, b)
		}
	}
}
