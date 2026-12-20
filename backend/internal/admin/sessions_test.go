package admin

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/superfive666/catan-island/backend/internal/store"
)

const devPW = "harbourmaster-dev"

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *fakeClock { return &fakeClock{t: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)} }

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type auditLog struct {
	mu      sync.Mutex
	entries []store.AuditEntry
}

func (a *auditLog) sink(_ context.Context, e store.AuditEntry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return nil
}

func (a *auditLog) count(action string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, e := range a.entries {
		if e.Action == action {
			n++
		}
	}
	return n
}

func newTestSessions(c *fakeClock, log *auditLog) *Sessions {
	return NewSessions(NewCredential("", devPW), 8*time.Hour, 30*time.Minute, log.sink, c.now)
}

var ctx = context.Background()

// A-13: a 43-char token; only its hash is kept.
func TestLoginIssuesHashedToken(t *testing.T) {
	c, log := newClock(), &auditLog{}
	s := newTestSessions(c, log)
	token, sess, err := s.Login(ctx, "127.0.0.1", devPW)
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 43 || len(sess.ID8) != 8 || sess.IP != "127.0.0.1" {
		t.Fatalf("token %d chars, session %+v", len(token), sess)
	}
	if got, err := s.Authenticate(token); err != nil || got.ID8 != sess.ID8 {
		t.Fatalf("authenticate: %v %+v", err, got)
	}
	for i := range reflect.TypeFor[Session]().NumField() {
		if f := reflect.TypeFor[Session]().Field(i); f.Type.Kind() == reflect.String &&
			strings.Contains(strings.ToLower(f.Name), "token") {
			t.Errorf("Session must not hold the raw token (field %s)", f.Name)
		}
	}
	if log.count(ActLoginOK) != 1 {
		t.Errorf("login_ok audited %d times", log.count(ActLoginOK))
	}
}

// A-14, A-20: wrong passwords of every length fail without panicking and are audited.
func TestWrongPassword(t *testing.T) {
	c, log := newClock(), &auditLog{}
	s := newTestSessions(c, log)
	for i, pw := range []string{"x", devPW[:len(devPW)-1], devPW + "x", strings.Repeat("y", len(devPW))} {
		_, _, err := s.Login(ctx, "10.0.0."+string(rune('1'+i)), pw)
		if !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("%q: %v", pw, err)
		}
	}
	if log.count(ActLoginFailed) != 4 {
		t.Errorf("login_failed audited %d times", log.count(ActLoginFailed))
	}
	if _, _, err := s.Login(ctx, "10.0.0.9", ""); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("empty password: %v", err)
	}
}

func TestBcryptCredential(t *testing.T) {
	h, err := bcrypt.GenerateFromPassword([]byte("a-long-operator-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	cred := NewCredential(string(h), "")
	if !cred.Verify("a-long-operator-password") || cred.Verify("a-long-operator-passwor") {
		t.Fatal("bcrypt verify")
	}
	if (Credential{}).Verify("") || (Credential{}).Verify("anything") {
		t.Fatal("an unset credential must match nothing")
	}
}

// A-15: requests inside the idle window slide it; a request idle long after the last use fails.
func TestIdleExpiry(t *testing.T) {
	c, log := newClock(), &auditLog{}
	s := newTestSessions(c, log)
	token, _, _ := s.Login(ctx, "127.0.0.1", devPW)
	for range 3 {
		c.advance(30*time.Minute - time.Second)
		if _, err := s.Authenticate(token); err != nil {
			t.Fatalf("within idle window: %v", err)
		}
	}
	c.advance(30 * time.Minute)
	if _, err := s.Authenticate(token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("after idle timeout: %v", err)
	}
}

// A-16: the absolute TTL ends a session even while it is in use.
func TestAbsoluteExpiry(t *testing.T) {
	c, log := newClock(), &auditLog{}
	s := newTestSessions(c, log)
	token, _, _ := s.Login(ctx, "127.0.0.1", devPW)
	for elapsed := time.Duration(0); elapsed < 8*time.Hour-20*time.Minute; elapsed += 20 * time.Minute {
		c.advance(20 * time.Minute)
		if _, err := s.Authenticate(token); err != nil {
			t.Fatalf("at %v: %v", elapsed, err)
		}
	}
	c.advance(20 * time.Minute)
	if _, err := s.Authenticate(token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("after TTL: %v", err)
	}
}

// A-17: a sixth login evicts the oldest session.
func TestMaxSessions(t *testing.T) {
	c, log := newClock(), &auditLog{}
	s := newTestSessions(c, log)
	var tokens []string
	for i := range 6 {
		c.advance(time.Second)
		tok, _, err := s.Login(ctx, "10.0.1."+string(rune('1'+i)), devPW)
		if err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, tok)
	}
	if _, err := s.Authenticate(tokens[0]); !errors.Is(err, ErrUnauthenticated) {
		t.Error("the oldest session should be evicted")
	}
	for _, tok := range tokens[1:] {
		if _, err := s.Authenticate(tok); err != nil {
			t.Errorf("a newer session was evicted: %v", err)
		}
	}
	if s.Count() != maxSessions {
		t.Errorf("%d sessions", s.Count())
	}
}

// A-18: 20 failures in 15 minutes from various IPs lock every login, the correct password too, until 15 minutes
// after the 20th; login_locked is audited once.
func TestGlobalLockout(t *testing.T) {
	c, log := newClock(), &auditLog{}
	s := newTestSessions(c, log)
	for i := range lockoutFailures {
		c.advance(10 * time.Second)
		ip := "10.2." + string(rune('0'+i/10)) + "." + string(rune('0'+i%10))
		if _, _, err := s.Login(ctx, ip, "wrong-password"); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("failure %d: %v", i, err)
		}
	}
	if _, _, err := s.Login(ctx, "127.0.0.1", devPW); !errors.Is(err, ErrLocked) {
		t.Fatalf("correct password during lockout: %v", err)
	}
	for range 5 {
		_, _, _ = s.Login(ctx, "10.3.0.1", "wrong-password")
	}
	c.advance(lockoutWindow - time.Second)
	if _, _, err := s.Login(ctx, "127.0.0.2", devPW); !errors.Is(err, ErrLocked) {
		t.Fatalf("just before the lockout ends: %v", err)
	}
	c.advance(time.Second)
	if _, _, err := s.Login(ctx, "127.0.0.3", devPW); err != nil {
		t.Fatalf("after the lockout: %v", err)
	}
	if n := log.count(ActLoginLocked); n != 1 {
		t.Errorf("login_locked audited %d times", n)
	}
	if n := log.count(ActLoginFailed); n != lockoutFailures {
		t.Errorf("login_failed audited %d times (failures during lockout must not be)", n)
	}
}

// Failures spread over more than 15 minutes never lock.
func TestLockoutWindowRolls(t *testing.T) {
	c, log := newClock(), &auditLog{}
	s := newTestSessions(c, log)
	for i := range 40 {
		c.advance(time.Minute)
		_, _, _ = s.Login(ctx, "10.4.0."+string(rune('a'+i%26)), "wrong-password")
	}
	if _, _, err := s.Login(ctx, "127.0.0.1", devPW); err != nil {
		t.Fatalf("15 failures per window must not lock: %v", err)
	}
}

// A-19: the sixth attempt from one IP within a minute is rate limited whatever the password.
func TestPerIPLimit(t *testing.T) {
	c, log := newClock(), &auditLog{}
	s := newTestSessions(c, log)
	for i := range 5 {
		if _, _, err := s.Login(ctx, "10.9.9.9", "wrong-password"); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, _, err := s.Login(ctx, "10.9.9.9", devPW); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("sixth attempt: %v", err)
	}
	if _, _, err := s.Login(ctx, "10.9.9.10", devPW); err != nil {
		t.Fatalf("another IP: %v", err)
	}
}

func TestLogoutAndMalformedTokens(t *testing.T) {
	c, log := newClock(), &auditLog{}
	s := newTestSessions(c, log)
	token, _, _ := s.Login(ctx, "127.0.0.1", devPW)
	for _, bad := range []string{"", "x", strings.Repeat("A", 500), token + "A"} {
		if _, err := s.Authenticate(bad); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if err := s.Logout(ctx, token, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(token); !errors.Is(err, ErrUnauthenticated) {
		t.Error("token still valid after logout")
	}
	if err := s.Logout(ctx, token, "127.0.0.1"); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("second logout: %v", err)
	}
	if log.count(ActLogout) != 1 {
		t.Errorf("logout audited %d times", log.count(ActLogout))
	}
}
