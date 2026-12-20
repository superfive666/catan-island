// Package config loads and validates server configuration from CATAN_* environment variables
// (see docs/DEPLOYMENT.md). Validation is fail-closed: anything ambiguous is a startup error.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment names.
const (
	EnvProduction  = "production"
	EnvDevelopment = "development"
)

// Database drivers.
const (
	DBDriverSQLite   = "sqlite"
	DBDriverPostgres = "postgres"
)

const (
	maxDBConns     = 200
	maxAnimGrace   = 5 * time.Second
	maxBotDeadline = 10 * time.Second
)

// Timers are the server-side clocks of docs/ARCHITECTURE.md §6 (GAME-RULES §3, §5, §6 server rules).
type Timers struct {
	Turn    time.Duration // human turn activity timer; paused while a trade offer awaits responses
	Setup   time.Duration // each setup placement
	Discard time.Duration // each seat in discard_pending
	Robber  time.Duration // the robber move
	Trade   time.Duration // trade responders, then the proposer's confirm/cancel
	// TurnHardCap bounds a whole turn in wall-clock time, pauses included; on expiry the offer is cancelled and the
	// bot policy finishes the turn.
	TurnHardCap time.Duration
	// AnimGrace is added to every human deadline so client animations never eat into a player's time.
	AnimGrace time.Duration
	// BotDelay paces bot moves; BotDeadline bounds each bot.Decide call before the fallback action is used.
	BotDelay    time.Duration
	BotDeadline time.Duration
}

// Config is the validated server configuration.
type Config struct {
	Env      string
	HTTPAddr string
	// DBDriver is "sqlite" (default, zero-config file at DBPath) or "postgres" (DBDSN).
	DBDriver string
	DBPath   string
	// DBDSN is the PostgreSQL connection string. It may carry a password: never log it.
	DBDSN         string
	DBMaxConns    int
	OIDCIssuer    string
	OIDCClientIDs []string
	DevLogin      bool
	SessionTTL    time.Duration
	Timers        Timers
	WebDir        string
	APKPath       string
	LogLevel      string
	// TrustedProxies are reverse proxies whose X-Forwarded-For is believed for per-IP rate limits.
	TrustedProxies []netip.Prefix
	// Admin configures the operator console (off unless Admin.Addr is set).
	Admin Admin
}

// GoogleLoginEnabled reports whether at least one accepted OIDC audience is configured.
func (c Config) GoogleLoginEnabled() bool {
	return len(c.OIDCClientIDs) > 0
}

// loader collects every problem instead of stopping at the first, so one startup shows all mistakes.
type loader struct {
	lookup func(string) (string, bool)
	errs   []error
}

func (l *loader) get(key, def string) string {
	if v, ok := l.lookup(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

// duration parses a duration in (min, max]; min itself is allowed only when allowZero.
func (l *loader) duration(key, def string, allowZero bool, maxD time.Duration) time.Duration {
	d, err := time.ParseDuration(l.get(key, def))
	switch {
	case err != nil || d < 0 || (d == 0 && !allowZero):
		l.errs = append(l.errs, fmt.Errorf("%s: must be a positive duration", key))
	case maxD > 0 && d > maxD:
		l.errs = append(l.errs, fmt.Errorf("%s: must be at most %s", key, maxD))
	}
	return d
}

// Load builds a Config from a lookup function (os.LookupEnv in production, a map in tests).
func Load(lookup func(string) (string, bool)) (Config, error) {
	l := &loader{lookup: lookup}
	c := Config{
		Env:        l.get("CATAN_ENV", EnvProduction),
		HTTPAddr:   l.get("CATAN_HTTP_ADDR", ":8080"),
		DBDriver:   l.get("CATAN_DB_DRIVER", DBDriverSQLite),
		DBPath:     l.get("CATAN_DB_PATH", "./data/catan-island.db"),
		OIDCIssuer: l.get("CATAN_OIDC_ISSUER", "https://accounts.google.com"),
		SessionTTL: l.duration("CATAN_SESSION_TTL", "720h", false, 0),
		Timers:     loadTimers(l),
		WebDir:     l.get("CATAN_WEB_DIR", ""),
		APKPath:    l.get("CATAN_APK_PATH", ""),
		LogLevel:   l.get("CATAN_LOG_LEVEL", "info"),
	}
	c.DBMaxConns = l.intIn("CATAN_DB_MAX_CONNS", "10", 1, maxDBConns)
	dsn, err := secret(lookup, "CATAN_DB_DSN")
	if err != nil {
		l.errs = append(l.errs, err)
	}
	c.DBDSN = dsn
	c.OIDCClientIDs = splitList(l.get("CATAN_OIDC_CLIENT_IDS", ""))
	c.TrustedProxies = l.prefixes("CATAN_TRUSTED_PROXIES")
	devLogin, err := strconv.ParseBool(l.get("CATAN_AUTH_DEV_LOGIN", "false"))
	if err != nil {
		l.errs = append(l.errs, errors.New("CATAN_AUTH_DEV_LOGIN: must be true or false"))
	}
	c.DevLogin = devLogin
	c.Admin = loadAdmin(l)
	l.errs = append(l.errs, c.validate()...)
	if err := errors.Join(l.errs...); err != nil {
		return Config{}, err
	}
	return c, nil
}

func loadTimers(l *loader) Timers {
	return Timers{
		Turn:        l.duration("CATAN_TURN_TIMEOUT", "60s", false, 0),
		Setup:       l.duration("CATAN_SETUP_TIMEOUT", "30s", false, 0),
		Discard:     l.duration("CATAN_DISCARD_TIMEOUT", "20s", false, 0),
		Robber:      l.duration("CATAN_ROBBER_TIMEOUT", "20s", false, 0),
		Trade:       l.duration("CATAN_TRADE_TIMEOUT", "20s", false, 0),
		TurnHardCap: l.duration("CATAN_TURN_HARD_CAP", "180s", false, 0),
		AnimGrace:   l.duration("CATAN_ANIM_GRACE", "1500ms", true, maxAnimGrace),
		BotDelay:    l.duration("CATAN_BOT_DELAY", "800ms", false, 0),
		BotDeadline: l.duration("CATAN_BOT_DEADLINE", "3s", false, maxBotDeadline),
	}
}

func (l *loader) intIn(key, def string, lo, hi int) int {
	n, err := strconv.Atoi(l.get(key, def))
	if err != nil || n < lo || n > hi {
		l.errs = append(l.errs, fmt.Errorf("%s: must be an integer in %d..%d", key, lo, hi))
	}
	return n
}

func (l *loader) prefixes(key string) []netip.Prefix {
	var out []netip.Prefix
	for _, cidr := range splitList(l.get(key, "")) {
		pfx, err := netip.ParsePrefix(cidr)
		if err != nil {
			l.errs = append(l.errs, fmt.Errorf("%s: %q is not a CIDR", key, cidr))
			continue
		}
		if pfx.Bits() == 0 {
			l.errs = append(l.errs, fmt.Errorf("%s: %q would trust every client", key, cidr))
			continue
		}
		out = append(out, pfx.Masked())
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (c Config) validate() []error {
	var errs []error
	switch c.Env {
	case EnvProduction, EnvDevelopment:
	default:
		errs = append(errs, fmt.Errorf("CATAN_ENV: must be %q or %q", EnvProduction, EnvDevelopment))
	}
	if c.DevLogin && c.Env != EnvDevelopment {
		errs = append(errs, errors.New("CATAN_AUTH_DEV_LOGIN=true requires CATAN_ENV=development"))
	}
	if _, port, err := net.SplitHostPort(c.HTTPAddr); err != nil || port == "" {
		errs = append(errs, errors.New("CATAN_HTTP_ADDR: must be host:port or :port"))
	}
	if !strings.HasPrefix(c.OIDCIssuer, "https://") {
		errs = append(errs, errors.New("CATAN_OIDC_ISSUER: must be an https URL"))
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, errors.New("CATAN_LOG_LEVEL: must be debug, info, warn or error"))
	}
	if c.Timers.TurnHardCap < c.Timers.Turn {
		errs = append(errs, errors.New("CATAN_TURN_HARD_CAP: must be at least CATAN_TURN_TIMEOUT"))
	}
	errs = append(errs, c.validateAdmin()...)
	return append(errs, c.validateDB()...)
}

// validateDB checks the driver and its datasource fit together; a DSN for the wrong driver is a mistake, not
// something to silently ignore.
func (c Config) validateDB() []error {
	switch c.DBDriver {
	case DBDriverSQLite:
		if c.DBDSN != "" {
			return []error{errors.New("CATAN_DB_DSN is only used with CATAN_DB_DRIVER=postgres")}
		}
	case DBDriverPostgres:
		if c.DBDSN == "" {
			return []error{errors.New("CATAN_DB_DRIVER=postgres requires CATAN_DB_DSN or CATAN_DB_DSN_FILE")}
		}
	default:
		return []error{fmt.Errorf("CATAN_DB_DRIVER: must be %q or %q", DBDriverSQLite, DBDriverPostgres)}
	}
	return nil
}

// secret reads key from the environment, or from the file named by key_FILE (Docker / Kubernetes secrets). Setting
// both is ambiguous and rejected. Errors never include the value.
func secret(lookup func(string) (string, bool), key string) (string, error) {
	v, _ := lookup(key)
	file, _ := lookup(key + "_FILE")
	v, file = strings.TrimSpace(v), strings.TrimSpace(file)
	switch {
	case v != "" && file != "":
		return "", fmt.Errorf("%s and %s_FILE are mutually exclusive", key, key)
	case file != "":
		b, err := os.ReadFile(file) // #nosec G304 -- operator-provided secret path
		if err != nil {
			return "", fmt.Errorf("%s_FILE: cannot read %q", key, file)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return v, nil
}
