package auth

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestTokenRoundTrip(t *testing.T) {
	raw, hash, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 43 {
		t.Fatalf("token length %d, want 43 (contracts Session.token)", len(raw))
	}
	got, err := HashToken(raw)
	if err != nil || !bytes.Equal(got, hash) {
		t.Fatalf("HashToken mismatch: %v", err)
	}
	other, _, _ := NewToken()
	if other == raw {
		t.Fatal("two tokens are equal")
	}
}

func TestHashTokenRejectsMalformed(t *testing.T) {
	for _, raw := range []string{"", "short", "!!!!", string(make([]byte, 43))} {
		if _, err := HashToken(raw); err == nil {
			t.Errorf("%q accepted", raw)
		}
	}
}

func TestDevUsername(t *testing.T) {
	for name, want := range map[string]bool{"ada": true, "bot_7": true, "ab": false, "Ada": false,
		"a-b-c": false, "abcdefghijklmnopqrstu": false} {
		if ValidDevUsername(name) != want {
			t.Errorf("%q: want %v", name, want)
		}
	}
}

func TestEmptyAudienceRejects(t *testing.T) {
	v := NewGoogleVerifier(context.Background(), "https://accounts.google.com", nil)
	if _, err := v.Verify(context.Background(), "x.y.z"); err == nil {
		t.Fatal("empty audience list must reject")
	}
}

func TestCheckIssuedAt(t *testing.T) {
	now := time.Now()
	for name, c := range map[string]struct {
		iat time.Time
		ok  bool
	}{
		"fresh": {now.Add(-time.Minute), true}, "zero": {time.Time{}, false},
		"future": {now.Add(time.Hour), false}, "stale": {now.Add(-2 * time.Hour), false},
	} {
		if err := checkIssuedAt(c.iat, now); (err == nil) != c.ok {
			t.Errorf("%s: err=%v", name, err)
		}
	}
}
