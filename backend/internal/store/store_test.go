package store

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Internal tests: dialect helpers and migrations. Repository behavior is tested in repo_test.go (package
// store_test) through storetest, so it runs on both dialects.

func TestOpenMigratesIdempotently(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, Options{Driver: DriverSQLite, DSN: filepath.Join(t.TempDir(), "test.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if err := s.migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	names, _ := migrationNames(s.Driver())
	var n int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != len(names) {
		t.Fatalf("%d migrations recorded, want %d", n, len(names))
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

// TestUniqueViolationMapping pins the constraint identifiers of both dialects to their domain errors.
func TestUniqueViolationMapping(t *testing.T) {
	cases := map[string]error{
		"UNIQUE constraint failed: rooms.number":                        ErrNumberTaken,
		"UNIQUE constraint failed: room_seats.user_id":                  ErrAlreadyInRoom,
		"UNIQUE constraint failed: rooms.owner_id":                      ErrAlreadyInRoom,
		"UNIQUE constraint failed: room_seats.room_id, room_seats.seat": ErrSeatTaken,
		"rooms_active_number":                                           ErrNumberTaken,
		"rooms_active_owner":                                            ErrAlreadyInRoom,
		"room_seats_active_user":                                        ErrAlreadyInRoom,
		"room_seats_pkey":                                               ErrSeatTaken,
	}
	for c, want := range cases {
		d := dialect{constraint: func(error) string { return c }}
		if got := d.uniqueViolation(errors.New("x")); !errors.Is(got, want) {
			t.Errorf("%q -> %v, want %v", c, got, want)
		}
	}
	other := errors.New("other")
	if got := sqliteDialect.uniqueViolation(other); !errors.Is(got, other) {
		t.Errorf("non-constraint error changed: %v", got)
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
		if a, b := columns(t, DriverSQLite, name), columns(t, DriverPostgres, name); !maps.EqualFunc(a, b,
			slices.Equal) {
			t.Errorf("%s: sqlite columns %v, postgres %v", name, a, b)
		}
	}
}

var (
	tableBody = regexp.MustCompile(`(?s)CREATE TABLE (\w+) \((.*?)\n\);`)
	columnDef = regexp.MustCompile(`^\s+([a-z_]+)\s`)
)

// columns lists each table's column names, in order, as a migration declares them.
func columns(t *testing.T, d, name string) map[string][]string {
	t.Helper()
	body, err := migrations.ReadFile("migrations/" + d + "/" + name)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, m := range tableBody.FindAllStringSubmatch(string(body), -1) {
		for line := range strings.SplitSeq(m[2], "\n") {
			if c := columnDef.FindStringSubmatch(line); c != nil && c[1] != "check" && c[1] != "primary" {
				out[m[1]] = append(out[m[1]], c[1])
			}
		}
	}
	return out
}
