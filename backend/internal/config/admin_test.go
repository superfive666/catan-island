package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func hashOf(t *testing.T, pw string, cost int) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(pw), cost)
	if err != nil {
		t.Fatal(err)
	}
	return string(h)
}

// A-01, A-09 (default), A-11 (defaults).
func TestAdminOffByDefault(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.AdminEnabled() || c.Admin.PasswordHash != "" || c.Admin.DevPassword != "" {
		t.Fatalf("admin must be off by default: %+v", c.Admin)
	}
	if c.Admin.SessionTTL != 8*time.Hour || c.Admin.IdleTimeout != 30*time.Minute {
		t.Errorf("ttl/idle defaults: %v %v", c.Admin.SessionTTL, c.Admin.IdleTimeout)
	}
	var got []string
	for _, p := range c.Admin.AllowedCIDRs {
		got = append(got, p.String())
	}
	if strings.Join(got, ",") != "127.0.0.0/8,::1/128" {
		t.Errorf("default CIDRs %v", got)
	}
}

// A-02 … A-11: every rejected admin configuration, with the text the error must (and must not) contain.
func TestAdminRejects(t *testing.T) {
	cost10 := hashOf(t, "a-long-operator-password", 10)
	dev := map[string]string{"CATAN_ENV": "development"}
	with := func(base map[string]string, kv ...string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	cases := []struct {
		name    string
		env     map[string]string
		want    string
		mustNot string
	}{
		{"addr without credential", with(nil, "CATAN_ADMIN_ADDR", ":8081"), "CATAN_ADMIN_PASSWORD_HASH", ""},
		{"hash without addr", with(nil, "CATAN_ADMIN_PASSWORD_HASH", cost10),
			"admin credential set but CATAN_ADMIN_ADDR is empty", cost10},
		{"plaintext in production", with(nil, "CATAN_ADMIN_ADDR", ":8081", "CATAN_ADMIN_PASSWORD",
			"hunter2-hunter2-x"), "CATAN_ADMIN_PASSWORD", "hunter2-hunter2-x"},
		{"plaintext too short", with(dev, "CATAN_ADMIN_ADDR", ":8081", "CATAN_ADMIN_PASSWORD", "elevenchars"),
			"at least 12", "elevenchars"},
		{"not a hash", with(nil, "CATAN_ADMIN_ADDR", ":8081", "CATAN_ADMIN_PASSWORD_HASH", "not-a-hash"),
			"not a bcrypt hash", "not-a-hash"},
		{"cost 10 in production", with(nil, "CATAN_ADMIN_ADDR", ":8081", "CATAN_ADMIN_PASSWORD_HASH", cost10),
			"at least 12", cost10},
		{"hash and plaintext", with(dev, "CATAN_ADMIN_ADDR", ":8081", "CATAN_ADMIN_PASSWORD_HASH", cost10,
			"CATAN_ADMIN_PASSWORD", "twelve-chars-ok"), "mutually exclusive", "twelve-chars-ok"},
		{"hash and hash file", with(nil, "CATAN_ADMIN_ADDR", ":8081", "CATAN_ADMIN_PASSWORD_HASH", cost10,
			"CATAN_ADMIN_PASSWORD_HASH_FILE", "/nonexistent"), "mutually exclusive", cost10},
		{"unreadable hash file", with(nil, "CATAN_ADMIN_ADDR", ":8081", "CATAN_ADMIN_PASSWORD_HASH_FILE",
			"/nonexistent/hash"), "CATAN_ADMIN_PASSWORD_HASH_FILE", ""},
		{"allow everyone", with(nil, "CATAN_ADMIN_ALLOWED_CIDRS", "0.0.0.0/0"), "would allow every client", ""},
		{"allow everyone v6", with(nil, "CATAN_ADMIN_ALLOWED_CIDRS", "::/0"), "would allow every client", ""},
		{"bad cidr", with(nil, "CATAN_ADMIN_ALLOWED_CIDRS", "10.0.0.0/33"), "not a CIDR", ""},
		{"same port as http", with(dev, "CATAN_ADMIN_ADDR", ":8080", "CATAN_ADMIN_PASSWORD", "twelve-chars-ok"),
			"must differ", ""},
		{"addr without port", with(dev, "CATAN_ADMIN_ADDR", "localhost", "CATAN_ADMIN_PASSWORD", "twelve-chars-ok"),
			"host:port", ""},
		{"ttl too short", with(nil, "CATAN_ADMIN_SESSION_TTL", "10m"), "CATAN_ADMIN_SESSION_TTL", ""},
		{"ttl too long", with(nil, "CATAN_ADMIN_SESSION_TTL", "25h"), "CATAN_ADMIN_SESSION_TTL", ""},
		{"idle too long", with(nil, "CATAN_ADMIN_IDLE_TIMEOUT", "5h"), "CATAN_ADMIN_IDLE_TIMEOUT", ""},
		{"idle too short", with(nil, "CATAN_ADMIN_IDLE_TIMEOUT", "1m"), "CATAN_ADMIN_IDLE_TIMEOUT", ""},
		{"idle above ttl", with(nil, "CATAN_ADMIN_SESSION_TTL", "1h", "CATAN_ADMIN_IDLE_TIMEOUT", "2h"),
			"at most CATAN_ADMIN_SESSION_TTL", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(env(tc.env))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
			if tc.mustNot != "" && strings.Contains(err.Error(), tc.mustNot) {
				t.Errorf("error echoes a secret: %q", err)
			}
		})
	}
}

// A-07 (cost 12 accepted), A-08 (file read and trimmed), dev plaintext accepted in development.
func TestAdminAccepts(t *testing.T) {
	hash12 := hashOf(t, "a-long-operator-password", 12)
	file := filepath.Join(t.TempDir(), "hash")
	if err := os.WriteFile(file, []byte("  "+hash12+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		env  map[string]string
		hash string
		dev  string
	}{
		{"production cost 12", map[string]string{"CATAN_ADMIN_ADDR": "127.0.0.1:8081",
			"CATAN_ADMIN_PASSWORD_HASH": hash12}, hash12, ""},
		{"hash from file", map[string]string{"CATAN_ADMIN_ADDR": ":8081", "CATAN_ADMIN_PASSWORD_HASH_FILE": file},
			hash12, ""},
		{"dev plaintext", map[string]string{"CATAN_ENV": "development", "CATAN_ADMIN_ADDR": ":8081",
			"CATAN_ADMIN_PASSWORD": "harbourmaster-dev"}, "", "harbourmaster-dev"},
		{"dev cost 10", map[string]string{"CATAN_ENV": "development", "CATAN_ADMIN_ADDR": ":8081",
			"CATAN_ADMIN_PASSWORD_HASH": hashOf(t, "a-long-operator-password", 10)}, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Load(env(tc.env))
			if err != nil {
				t.Fatal(err)
			}
			if !c.AdminEnabled() {
				t.Fatal("admin should be enabled")
			}
			if tc.hash != "" && c.Admin.PasswordHash != tc.hash {
				t.Errorf("hash = %q", c.Admin.PasswordHash)
			}
			if c.Admin.DevPassword != tc.dev {
				t.Errorf("dev password = %q", c.Admin.DevPassword)
			}
		})
	}
}

func TestAdminCIDRList(t *testing.T) {
	c, err := Load(env(map[string]string{"CATAN_ADMIN_ALLOWED_CIDRS": " 10.1.2.3/8 , ::1/128,"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Admin.AllowedCIDRs) != 2 || c.Admin.AllowedCIDRs[0].String() != "10.0.0.0/8" {
		t.Errorf("cidrs = %v", c.Admin.AllowedCIDRs)
	}
}
