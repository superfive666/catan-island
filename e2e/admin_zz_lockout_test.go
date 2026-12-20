package e2e

// docs/ADMIN-DESIGN.md §12.5 case E-02(b), deliberately the last admin test of the admin files (Go runs tests in
// file-name, then source order): it trips the per-IP login limiter (5/min, burst 5), so no admin_* test after it
// may need a fresh login. The shared token (adminToken) stays valid; a later re-login (E-28 after the crash test)
// waits the limiter out. 8 failures stay far below the global lockout (20 in 15 min).
//
//	TestAdminCaseE02bLoginRateLimit   E-02(b)

import (
	"net/http"
	"testing"
)

// TestAdminCaseE02bLoginRateLimit — E-02(b): 8 rapid wrong passwords → only 401/429, at least one 429, the 8th 429.
func TestAdminCaseE02bLoginRateLimit(t *testing.T) {
	needAdmin(t)
	var statuses []int
	for i := range 8 {
		r := adminDo(t, http.MethodPost, "/session", map[string]string{"password": "wrong-" + runID}, adminOpts{})
		statuses = append(statuses, r.status)
		switch r.status {
		case http.StatusUnauthorized:
			if r.errCode() != "unauthenticated" {
				t.Errorf("attempt %d: 401 with code %q", i+1, r.errCode())
			}
		case http.StatusTooManyRequests:
			if r.errCode() != "rate_limited" {
				t.Errorf("attempt %d: 429 with code %q", i+1, r.errCode())
			}
		default:
			t.Errorf("attempt %d: %d %s", i+1, r.status, truncate(r.body))
		}
	}
	if statuses[7] != http.StatusTooManyRequests {
		t.Fatalf("8 rapid wrong passwords: %v, want the 8th to be 429", statuses)
	}
}
