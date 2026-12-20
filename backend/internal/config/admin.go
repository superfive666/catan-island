package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Admin configures the operator console (docs/ADMIN-DESIGN.md §4.4). It is off unless Addr is set, and then it
// requires a credential: a bcrypt hash, or in development only a plaintext password.
type Admin struct {
	// Addr is the admin listener (host:port or :port); empty means the admin is off and nothing is reachable.
	Addr string
	// PasswordHash is the operator's bcrypt hash. Never log or echo it.
	PasswordHash string
	// DevPassword is the plaintext password accepted only with CATAN_ENV=development. Never log or echo it.
	DevPassword string
	// AllowedCIDRs bound the TCP peers that may reach the admin listener (X-Forwarded-For is never consulted).
	AllowedCIDRs []netip.Prefix
	SessionTTL   time.Duration // absolute admin session lifetime
	IdleTimeout  time.Duration // admin session idle timeout
	WebDir       string        // built admin SPA; empty serves the API only
}

// Admin limits (§4.4).
const (
	defaultAdminCIDRs  = "127.0.0.0/8,::1/128"
	minAdminTTL        = 15 * time.Minute
	maxAdminTTL        = 24 * time.Hour
	minAdminIdle       = 5 * time.Minute
	maxAdminIdle       = 4 * time.Hour
	minAdminDevPWRunes = 12
	maxAdminPWBytes    = 128
	// MinAdminBcryptCost is the lowest bcrypt cost accepted in production.
	MinAdminBcryptCost = 12
)

// AdminEnabled reports whether the admin listener runs.
func (c Config) AdminEnabled() bool {
	return c.Admin.Addr != ""
}

// loadAdmin reads the CATAN_ADMIN_* variables; cross-field rules live in validateAdmin.
func loadAdmin(l *loader) Admin {
	a := Admin{
		Addr:        l.get("CATAN_ADMIN_ADDR", ""),
		WebDir:      l.get("CATAN_ADMIN_WEB_DIR", ""),
		SessionTTL:  l.durationIn("CATAN_ADMIN_SESSION_TTL", "8h", minAdminTTL, maxAdminTTL),
		IdleTimeout: l.durationIn("CATAN_ADMIN_IDLE_TIMEOUT", "30m", minAdminIdle, maxAdminIdle),
	}
	hash, err := secret(l.lookup, "CATAN_ADMIN_PASSWORD_HASH")
	if err != nil {
		l.errs = append(l.errs, err)
	}
	a.PasswordHash = hash
	if v, ok := l.lookup("CATAN_ADMIN_PASSWORD"); ok && strings.TrimSpace(v) != "" {
		a.DevPassword = v // used verbatim: trimming would silently change the password
	}
	a.AllowedCIDRs = l.adminCIDRs()
	return a
}

// durationIn parses a duration that must lie in [lo, hi].
func (l *loader) durationIn(key, def string, lo, hi time.Duration) time.Duration {
	d, err := time.ParseDuration(l.get(key, def))
	if err != nil || d < lo || d > hi {
		l.errs = append(l.errs, fmt.Errorf("%s: must be a duration from %s to %s", key, lo, hi))
	}
	return d
}

// adminCIDRs parses CATAN_ADMIN_ALLOWED_CIDRS (default loopback only); a /0 prefix would admit every client.
func (l *loader) adminCIDRs() []netip.Prefix {
	const key = "CATAN_ADMIN_ALLOWED_CIDRS"
	var out []netip.Prefix
	for _, cidr := range splitList(l.get(key, defaultAdminCIDRs)) {
		pfx, err := netip.ParsePrefix(cidr)
		if err != nil {
			l.errs = append(l.errs, fmt.Errorf("%s: %q is not a CIDR", key, cidr))
			continue
		}
		if pfx.Bits() == 0 {
			l.errs = append(l.errs, fmt.Errorf("%s: %q would allow every client", key, cidr))
			continue
		}
		out = append(out, pfx.Masked())
	}
	if len(out) == 0 {
		l.errs = append(l.errs, fmt.Errorf("%s: at least one CIDR is required", key))
	}
	return out
}

// validateAdmin applies the fail-closed rules of §4.4. Credential values never appear in an error.
func (c Config) validateAdmin() []error {
	a := c.Admin
	var errs []error
	if a.PasswordHash != "" && a.DevPassword != "" {
		errs = append(errs, errors.New("CATAN_ADMIN_PASSWORD_HASH and CATAN_ADMIN_PASSWORD are mutually exclusive"))
	}
	if a.DevPassword != "" {
		errs = append(errs, c.validateDevPassword()...)
	}
	if a.PasswordHash != "" {
		errs = append(errs, c.validateHash()...)
	}
	hasCred := a.PasswordHash != "" || a.DevPassword != ""
	switch {
	case a.Addr == "" && hasCred:
		errs = append(errs, errors.New("admin credential set but CATAN_ADMIN_ADDR is empty"))
	case a.Addr != "" && !hasCred:
		errs = append(errs, errors.New(
			"CATAN_ADMIN_ADDR requires CATAN_ADMIN_PASSWORD_HASH (or CATAN_ADMIN_PASSWORD in development)"))
	}
	if a.Addr != "" {
		errs = append(errs, c.validateAdminAddr()...)
	}
	if a.IdleTimeout > a.SessionTTL {
		errs = append(errs, errors.New("CATAN_ADMIN_IDLE_TIMEOUT: must be at most CATAN_ADMIN_SESSION_TTL"))
	}
	return errs
}

func (c Config) validateDevPassword() []error {
	var errs []error
	if c.Env != EnvDevelopment {
		errs = append(errs, errors.New("CATAN_ADMIN_PASSWORD is accepted only with CATAN_ENV=development; "+
			"use CATAN_ADMIN_PASSWORD_HASH (generate with catan-server -admin-hash)"))
	}
	if n := len([]rune(c.Admin.DevPassword)); n < minAdminDevPWRunes || len(c.Admin.DevPassword) > maxAdminPWBytes {
		errs = append(errs, fmt.Errorf("CATAN_ADMIN_PASSWORD: must be at least %d characters and at most %d bytes",
			minAdminDevPWRunes, maxAdminPWBytes))
	}
	return errs
}

func (c Config) validateHash() []error {
	h := c.Admin.PasswordHash
	cost, err := bcrypt.Cost([]byte(h))
	validPrefix := strings.HasPrefix(h, "$2a$") || strings.HasPrefix(h, "$2b$") || strings.HasPrefix(h, "$2y$")
	if err != nil || !validPrefix {
		return []error{errors.New("CATAN_ADMIN_PASSWORD_HASH: not a bcrypt hash")}
	}
	if c.Env == EnvProduction && cost < MinAdminBcryptCost {
		return []error{fmt.Errorf("CATAN_ADMIN_PASSWORD_HASH: bcrypt cost must be at least %d in production",
			MinAdminBcryptCost)}
	}
	return nil
}

func (c Config) validateAdminAddr() []error {
	_, port, err := net.SplitHostPort(c.Admin.Addr)
	if err != nil || port == "" {
		return []error{errors.New("CATAN_ADMIN_ADDR: must be host:port or :port")}
	}
	if _, httpPort, err := net.SplitHostPort(c.HTTPAddr); err == nil && httpPort == port {
		return []error{errors.New("CATAN_ADMIN_ADDR: port must differ from CATAN_HTTP_ADDR")}
	}
	return nil
}
