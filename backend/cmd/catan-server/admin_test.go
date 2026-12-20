package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/superfive666/catan-island/backend/internal/config"
)

// TestAdminHash (A-12): -admin-hash refuses a short or over-long password and prints a cost-12 bcrypt hash that
// verifies otherwise; the password is never echoed.
func TestAdminHash(t *testing.T) {
	cases := []struct {
		name string
		in   string
		ok   bool
	}{
		{"15 chars", "fifteen-chars-x\n", false},
		{"empty", "", false},
		{"73 bytes", strings.Repeat("a", 73) + "\n", false},
		{"16 chars", "sixteen-chars-xx\n", true},
		{"no newline", "a-long-enough-password", true},
		{"crlf", "a-long-enough-password\r\n", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := hashAdminPassword(strings.NewReader(tc.in), &out, &errOut)
			pw := strings.TrimRight(tc.in, "\r\n")
			if pw != "" && (strings.Contains(out.String(), pw) || strings.Contains(errOut.String(), pw)) {
				t.Fatal("password echoed")
			}
			if !tc.ok {
				if code == 0 || out.Len() != 0 {
					t.Fatalf("accepted: %d %q", code, out.String())
				}
				return
			}
			hash := strings.TrimSpace(out.String())
			if code != 0 || !strings.HasPrefix(hash, "$2a$12$") {
				t.Fatalf("hash %q code %d (%s)", hash, code, errOut.String())
			}
			if bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) != nil {
				t.Fatal("hash does not verify")
			}
		})
	}
}

// TestAdminOffBindsNothing (A-01): with the admin disabled nothing is opened, bound or started.
func TestAdminOffBindsNothing(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	stopped := false
	srv, err := startAdmin(context.Background(), config.Config{}, log, nil, nil, nil, func() { stopped = true })
	if err != nil || srv == nil || srv.srv != nil || srv.an != nil || stopped {
		t.Fatalf("disabled admin started something: %+v %v", srv, err)
	}
	srv.shutdown(log) // a no-op, must not panic
}
