// Package storetest opens a fresh, migrated store for tests. By default each call gets its own SQLite file; when
// CATAN_TEST_POSTGRES_DSN is set (make test-pg) each call gets its own PostgreSQL schema instead, so every suite
// using this helper runs unchanged against both dialects.
package storetest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/superfive666/catan-island/backend/internal/store"
)

// EnvPostgresDSN names the variable selecting PostgreSQL for tests.
const EnvPostgresDSN = "CATAN_TEST_POSTGRES_DSN"

// Driver reports which database Open uses in this test run.
func Driver() string {
	if os.Getenv(EnvPostgresDSN) != "" {
		return store.DriverPostgres
	}
	return store.DriverSQLite
}

// Options returns options for a fresh empty database; reopening with the same options reaches the same data.
func Options(t testing.TB) store.Options {
	t.Helper()
	dsn := os.Getenv(EnvPostgresDSN)
	if dsn == "" {
		return store.Options{Driver: store.DriverSQLite, DSN: filepath.Join(t.TempDir(), "db", "test.db")}
	}
	return store.Options{Driver: store.DriverPostgres, DSN: freshSchema(t, dsn)}
}

// Open returns a migrated store on a fresh database, closed when the test ends.
func Open(t testing.TB) *store.Store {
	t.Helper()
	return OpenWith(t, Options(t))
}

// OpenWith opens (and migrates) the database of o, closed when the test ends. Opening the same options twice
// reaches the same data, which restart tests rely on.
func OpenWith(t testing.TB, o store.Options) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// freshSchema creates a uniquely named schema, dropped after the test, and returns dsn with search_path set to it.
func freshSchema(t testing.TB, dsn string) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	schema := "test_" + hex.EncodeToString(b) // [a-z0-9_] only: safe to quote into DDL
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open admin connection")
	}
	t.Cleanup(func() { _ = admin.Close() })
	if _, err := admin.Exec(`CREATE SCHEMA "` + schema + `"`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(`DROP SCHEMA "` + schema + `" CASCADE`); err != nil {
			t.Errorf("drop schema %s: %v", schema, err)
		}
	})
	if strings.Contains(dsn, "://") {
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal("parse " + EnvPostgresDSN)
		}
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		return u.String()
	}
	return dsn + " search_path=" + schema
}
