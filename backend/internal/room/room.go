// Package room runs room lifecycles and live games (docs/ARCHITECTURE.md §6-§7): seats, the per-room actor that
// serializes every input into the engine, server-drawn randomness, timers, the bot watchdog, and view pushes.
//
// Files: manager.go (registry and entry points), actor.go (the per-room goroutine and the lobby), play.go (start,
// the per-action pipeline, leave, finish), clocks.go (every clock, the hard cap and the bot watchdog), random.go
// (crypto/rand draws), and this file: room numbers, passwords and the deadline arithmetic.
package room

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/superfive666/catan-island/backend/internal/config"
)

const (
	numberMin  = 100000
	numberSpan = 900000 // 100000..999999

	// minTurnClock is the shortest turn clock an owner may pick: a shorter one is more likely a mis-tap than a
	// choice, and leaves no time to trade.
	minTurnClock = 30 * time.Second
)

var (
	numberRE   = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	passwordRE = regexp.MustCompile(`^[0-9]{6}$`)

	// ErrBadPassword is returned for a password that is not exactly 6 ASCII digits.
	ErrBadPassword = errors.New("room password must be 6 ASCII digits")
)

// NewNumber draws a 6-digit room number from crypto/rand. Uniqueness among active rooms is the store's job
// (partial unique index); callers retry on a collision.
func NewNumber() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(numberSpan))
	if err != nil {
		return "", fmt.Errorf("room number: %w", err)
	}
	return fmt.Sprintf("%d", numberMin+n.Int64()), nil
}

// ValidNumber reports whether s is a well-formed room number.
func ValidNumber(s string) bool { return numberRE.MatchString(s) }

// HashPassword bcrypts a room password after checking its shape.
func HashPassword(pw string) (string, error) {
	if !passwordRE.MatchString(pw) {
		return "", ErrBadPassword
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash room password: %w", err)
	}
	return string(h), nil
}

// CheckPassword reports whether pw matches hash. A room without a hash accepts only an empty password.
func CheckPassword(hash, pw string) bool {
	if hash == "" {
		return pw == ""
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// TurnClockBounds are the turn clocks an owner may pick at start: from 30 s (or the configured default, if an
// operator set a shorter one, as fast test clocks do) up to the turn hard cap, which keeps bounding every turn.
func TurnClockBounds(t config.Timers) (lo, hi time.Duration) {
	return min(minTurnClock, t.Turn), t.TurnHardCap
}

// TurnClock resolves an owner's pick in whole seconds into the game's turn clock; 0 is the configured default.
// Seconds are compared before multiplying, so no value can overflow into the bounds.
func TurnClock(t config.Timers, seconds int) (time.Duration, error) {
	if seconds == 0 {
		return t.Turn, nil
	}
	lo, hi := TurnClockBounds(t)
	if seconds < 0 || int64(seconds) > int64(hi/time.Second) {
		return 0, ErrTurnClock
	}
	d := time.Duration(seconds) * time.Second
	if d < lo {
		return 0, ErrTurnClock
	}
	return d, nil
}

// TurnCapAt is when a turn that started (was pushed) at start is cut off, pauses included (ARCHITECTURE §6.2).
func TurnCapAt(start time.Time, t config.Timers) time.Time {
	return start.Add(t.AnimGrace + t.TurnHardCap)
}

// Deadline is when a human clock of length d, started by a push at pushedAt, expires: the animation grace runs
// first (ARCHITECTURE §6.4) and no clock outlives the turn's hard cap. A zero turnCap means no cap (setup).
func Deadline(pushedAt time.Time, d time.Duration, t config.Timers, turnCap time.Time) time.Time {
	at := pushedAt.Add(t.AnimGrace + d)
	if !turnCap.IsZero() && turnCap.Before(at) {
		return turnCap
	}
	return at
}
