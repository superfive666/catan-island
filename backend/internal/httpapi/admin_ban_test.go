package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/store"
)

// TestBannedPlayer: a ban ends the player's session at once and a new sign-in is refused with 403 "account
// suspended" (ADMIN-DESIGN §6); the public listener never serves the admin API (A-51).
func TestBannedPlayer(t *testing.T) {
	a := newAPI(t, nil)
	token := a.login("ada")
	id := a.userID(token)
	_, _, err := a.st.BanUser(context.Background(), id, "spam", store.AuditEntry{At: time.Now(), Action: "ban",
		TargetType: store.AuditUser, TargetID: strconv.FormatInt(id, 10), Outcome: store.OutcomeOK, IP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	a.expect(http.MethodGet, "/api/v1/me", token, "", http.StatusUnauthorized, "unauthenticated")
	raw := a.expect(http.MethodPost, "/api/v1/auth/dev", "", `{"username":"ada"}`, http.StatusForbidden, "forbidden")
	var e struct {
		Error struct{ Message string } `json:"error"`
	}
	mustJSON(t, raw, &e)
	if e.Error.Message != "account suspended" {
		t.Fatalf("message %q", e.Error.Message)
	}
	for _, path := range []string{"/api/admin/v1/overview", "/api/admin/v1/session", "/admin/"} {
		if code, _, _ := a.do(http.MethodGet, path, token, ""); code != http.StatusNotFound {
			t.Errorf("public %s: %d, want 404", path, code)
		}
	}
	a.expect(http.MethodPost, "/api/admin/v1/session", "", `{"password":"x"}`, http.StatusNotFound, "")
}
