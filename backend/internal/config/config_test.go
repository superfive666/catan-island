package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := Timers{Turn: 60 * time.Second, Setup: 30 * time.Second, Discard: 20 * time.Second,
		Robber: 20 * time.Second, Trade: 20 * time.Second, TurnHardCap: 180 * time.Second,
		AnimGrace: 1500 * time.Millisecond, BotDelay: 800 * time.Millisecond, BotDeadline: 3 * time.Second}
	if c.Timers != want {
		t.Errorf("timers = %+v, want %+v", c.Timers, want)
	}
	if c.Env != EnvProduction || c.DBDriver != DBDriverSQLite || c.DevLogin || c.GoogleLoginEnabled() {
		t.Errorf("unexpected defaults: %+v", c)
	}
}

func TestRejects(t *testing.T) {
	cases := map[string]map[string]string{
		"dev login in production": {"CATAN_AUTH_DEV_LOGIN": "true"},
		"unknown env":             {"CATAN_ENV": "staging"},
		"http issuer":             {"CATAN_OIDC_ISSUER": "http://accounts.google.com"},
		"zero turn timeout":       {"CATAN_TURN_TIMEOUT": "0s"},
		"hard cap below turn":     {"CATAN_TURN_TIMEOUT": "60s", "CATAN_TURN_HARD_CAP": "30s"},
		"negative grace":          {"CATAN_ANIM_GRACE": "-1s"},
		"huge grace":              {"CATAN_ANIM_GRACE": "30s"},
		"huge bot deadline":       {"CATAN_BOT_DEADLINE": "1m"},
		"postgres without dsn":    {"CATAN_DB_DRIVER": "postgres"},
		"dsn with sqlite":         {"CATAN_DB_DSN": "postgres://x"},
		"dsn twice":               {"CATAN_DB_DRIVER": "postgres", "CATAN_DB_DSN": "a", "CATAN_DB_DSN_FILE": "b"},
		"trust everyone":          {"CATAN_TRUSTED_PROXIES": "0.0.0.0/0"},
		"bad cidr":                {"CATAN_TRUSTED_PROXIES": "10.0.0.0/33"},
		"max conns":               {"CATAN_DB_MAX_CONNS": "0"},
		"log level":               {"CATAN_LOG_LEVEL": "trace"},
		"addr without port":       {"CATAN_HTTP_ADDR": "localhost"},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(env(m)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestDevAndPostgresFromFile(t *testing.T) {
	dsnFile := filepath.Join(t.TempDir(), "dsn")
	if err := os.WriteFile(dsnFile, []byte("postgres://u:secret@db/catan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(env(map[string]string{
		"CATAN_ENV": "development", "CATAN_AUTH_DEV_LOGIN": "true", "CATAN_DB_DRIVER": "postgres",
		"CATAN_DB_DSN_FILE": dsnFile, "CATAN_OIDC_CLIENT_IDS": " a , b ,", "CATAN_ANIM_GRACE": "0s",
		"CATAN_TRUSTED_PROXIES": "127.0.0.1/32, 10.244.1.0/16",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.DBDSN != "postgres://u:secret@db/catan" || !c.DevLogin || c.Timers.AnimGrace != 0 {
		t.Errorf("unexpected config: %+v", c)
	}
	if strings.Join(c.OIDCClientIDs, ",") != "a,b" || len(c.TrustedProxies) != 2 ||
		c.TrustedProxies[1].String() != "10.244.0.0/16" {
		t.Errorf("lists: %v %v", c.OIDCClientIDs, c.TrustedProxies)
	}
}

func TestSecretErrorHidesValue(t *testing.T) {
	_, err := Load(env(map[string]string{"CATAN_DB_DSN": "postgres://u:hunter2@db/x"}))
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("error must not echo the DSN: %v", err)
	}
}
