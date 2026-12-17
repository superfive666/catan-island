package room

import (
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/config"
)

func TestNewNumber(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		n, err := NewNumber()
		if err != nil {
			t.Fatal(err)
		}
		if !ValidNumber(n) {
			t.Fatalf("invalid number %q", n)
		}
		seen[n] = true
	}
	if len(seen) < 150 {
		t.Fatalf("only %d distinct numbers in 200 draws", len(seen))
	}
}

func TestValidNumber(t *testing.T) {
	for s, want := range map[string]bool{"100000": true, "999999": true, "099999": false, "12345": false,
		"１２３４５６": false, "1234567": false} {
		if ValidNumber(s) != want {
			t.Errorf("%q: want %v", s, want)
		}
	}
}

func TestPassword(t *testing.T) {
	if _, err := HashPassword("12345a"); err == nil {
		t.Fatal("non-digit password accepted")
	}
	if _, err := HashPassword("０４２９１７"); err == nil {
		t.Fatal("full-width digits accepted")
	}
	h, err := HashPassword("042917")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "042917") || CheckPassword(h, "042918") || CheckPassword(h, "") {
		t.Fatal("CheckPassword wrong")
	}
	if !CheckPassword("", "") || CheckPassword("", "042917") {
		t.Fatal("open room check wrong")
	}
}

func TestDeadlines(t *testing.T) {
	timers := config.Timers{Turn: 60 * time.Second, Trade: 20 * time.Second, TurnHardCap: 180 * time.Second,
		AnimGrace: 1500 * time.Millisecond}
	start := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	capAt := TurnCapAt(start, timers)
	if want := start.Add(181500 * time.Millisecond); !capAt.Equal(want) {
		t.Fatalf("cap %v, want %v", capAt, want)
	}
	if got := Deadline(start, timers.Turn, timers, capAt); !got.Equal(start.Add(61500 * time.Millisecond)) {
		t.Errorf("turn deadline %v", got)
	}
	late := start.Add(170 * time.Second) // a trade offer near the end of the turn
	if got := Deadline(late, timers.Trade, timers, capAt); !got.Equal(capAt) {
		t.Errorf("trade deadline %v must be clipped to the cap %v", got, capAt)
	}
	if got := Deadline(start, 30*time.Second, timers, time.Time{}); !got.Equal(start.Add(31500 * time.Millisecond)) {
		t.Errorf("setup deadline %v", got)
	}
}
