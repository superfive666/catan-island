package e2e

// Admin overview, reports, audit and system: docs/ADMIN-DESIGN.md §12.5 cases E-06, E-18, E-21, E-22 and the
// baseline half of E-28. Test name ↔ matrix id:
//
//	TestAdminCaseE06OverviewLive               E-06
//	TestAdminCaseE18AllReports                 E-18
//	TestAdminCaseE21AuditLog                   E-21 (+ A-66 black box: no token-like values in audit details)
//	TestAdminCaseE22SystemRedacted             E-22
//	TestAdminCaseE28Baseline                   E-28, part 1 (part 2: fullgame_zz_admin_test.go)

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"testing"
)

// TestAdminCaseE06OverviewLive — E-06: the overview is schema-valid with 14 series days, and live.online_players
// (never cached) rises by at least one when a dev user opens its socket.
func TestAdminCaseE06OverviewLive(t *testing.T) {
	adminToken(t)
	var before adminOverview
	adminGet(t, "/overview", &before)
	if len(before.Series14d) != 14 {
		t.Fatalf("series_14d has %d entries", len(before.Series14d))
	}
	c := login(t, "admonline")
	ws := c.connectWS()
	ws.must(0, wsTimeout, "hello", isType("hello"))
	var after adminOverview
	adminGet(t, "/overview?tz_offset=480", &after)
	if after.Live.OnlinePlayers < before.Live.OnlinePlayers+1 {
		t.Fatalf("online_players %d -> %d after a socket opened", before.Live.OnlinePlayers,
			after.Live.OnlinePlayers)
	}
	if exactCounts() && after.Live.OnlinePlayers != before.Live.OnlinePlayers+1 {
		t.Errorf("online_players %d -> %d, want +1", before.Live.OnlinePlayers, after.Live.OnlinePlayers)
	}
	if u := adminUser(t, c.user.ID); !u.Online {
		t.Error("user detail: online false with an open socket")
	}
}

// TestAdminCaseE18AllReports — E-18: all six reports answer 200 and match the contract for the default range,
// tz_offset=480 and tz_offset=-720; every range object reports 30 days by default.
func TestAdminCaseE18AllReports(t *testing.T) {
	adminToken(t)
	for _, report := range []string{"activity", "games", "dice", "wins", "economy", "actors"} {
		for _, q := range []string{"", "?tz_offset=480", "?tz_offset=-720", "?" + freshRange()} {
			var out struct {
				Range struct {
					From     string `json:"from"`
					To       string `json:"to"`
					TzOffset int    `json:"tz_offset"`
					Days     int    `json:"days"`
				} `json:"range"`
				GeneratedAt     string `json:"generated_at"`
				CacheAgeSeconds *int   `json:"cache_age_seconds"`
			}
			adminGet(t, "/analytics/"+report+q, &out)
			if out.GeneratedAt == "" || out.CacheAgeSeconds == nil || *out.CacheAgeSeconds < 0 {
				t.Errorf("%s%s: generated_at %q cache_age %v", report, q, out.GeneratedAt, out.CacheAgeSeconds)
			}
			if q != "" && q[1] == 'f' {
				continue
			}
			if out.Range.Days != 30 {
				t.Errorf("%s%s: default range has %d days (%s..%s)", report, q, out.Range.Days, out.Range.From,
					out.Range.To)
			}
		}
	}
	var dice diceReport
	adminGet(t, "/analytics/dice", &dice)
	valid := []string{"insufficient_data", "ok", "watch", "suspicious"}
	if !slices.Contains(valid, dice.Verdict) {
		t.Errorf("dice verdict %q", dice.Verdict)
	}
	if dice.Rolls < 180 && dice.Verdict != "insufficient_data" {
		t.Errorf("%d rolls but verdict %q, want insufficient_data", dice.Rolls, dice.Verdict)
	}
	var act activityReport
	adminGet(t, "/analytics/activity", &act)
	if len(act.Days) != 30 {
		t.Fatalf("activity default range: %d days (zero-filled 30 expected)", len(act.Days))
	}
}

// TestAdminCaseE21AuditLog — E-21: after a login, a ban, an unban and a quarantine, /audit (newest first) holds
// all four kinds; ?action=ban returns only bans; ?limit=101 is 400. Audit details never carry a token-like value
// or the admin password (A-66, S-06).
func TestAdminCaseE21AuditLog(t *testing.T) {
	adminToken(t)
	u := login(t, "admaudit")
	moderate(t, u.user.ID, "ban", map[string]string{"reason": "audit sample"})
	moderate(t, u.user.ID, "unban", nil)
	owner := loginClean(t, "admaudrm")
	rm := owner.createRoom(map[string]any{"max_players": 3})
	quarantine(t, rm.Number, "audit sample")

	var l adminAuditList
	r := adminGet(t, "/audit?limit=100", &l)
	if l.Limit != 100 || l.Offset != 0 || l.Total < len(l.Entries) {
		t.Fatalf("audit page: total %d limit %d offset %d entries %d", l.Total, l.Limit, l.Offset, len(l.Entries))
	}
	for i := 1; i < len(l.Entries); i++ {
		a, b := l.Entries[i-1], l.Entries[i]
		if a.At.Before(b.At) || (a.At.Equal(b.At) && a.ID < b.ID) {
			t.Fatalf("audit not newest first at %d: %d@%s then %d@%s", i, a.ID, a.At, b.ID, b.At)
		}
	}
	seen := map[string]bool{}
	uid := itoa(u.user.ID)
	for _, e := range l.Entries {
		target := ""
		if e.TargetID != nil {
			target = *e.TargetID
		}
		switch {
		case e.Action == "login_ok":
			seen["login_ok"] = true
		case (e.Action == "ban" || e.Action == "unban") && e.TargetType == "user" && target == uid:
			seen[e.Action] = true
		case e.Action == "quarantine_room" && e.TargetType == "room" && target == rm.Number:
			seen["quarantine_room"] = true
		}
		if e.IP == "" {
			t.Errorf("audit %d without ip", e.ID)
		}
	}
	for _, want := range []string{"login_ok", "ban", "unban", "quarantine_room"} {
		if !seen[want] {
			t.Errorf("audit lacks %s among the newest %d entries", want, len(l.Entries))
		}
	}
	tokenLike := regexp.MustCompile(`[A-Za-z0-9_-]{43}`)
	for _, e := range l.Entries {
		b, _ := json.Marshal(e.Detail)
		if tokenLike.Match(b) {
			t.Errorf("audit %d detail holds a token-like value: %s", e.ID, b)
		}
	}
	if bytes.Contains(r.body, []byte(tgt.adminPassword)) {
		t.Fatal("audit log contains the admin password")
	}

	var bans adminAuditList
	adminGet(t, "/audit?action=ban&limit=100", &bans)
	if len(bans.Entries) == 0 {
		t.Fatal("?action=ban is empty after a ban")
	}
	for _, e := range bans.Entries {
		if e.Action != "ban" {
			t.Fatalf("?action=ban returned %s", e.Action)
		}
	}
	var page adminAuditList
	adminGet(t, "/audit?limit=1&offset=1", &page)
	if len(l.Entries) > 1 && (len(page.Entries) != 1 || page.Entries[0].ID != l.Entries[1].ID) {
		t.Fatalf("audit offset 1: %+v, want entry %d", page.Entries, l.Entries[1].ID)
	}
	q := url.Values{"target_type": {"user"}, "target_id": {uid}}
	var mine adminAuditList
	adminGet(t, "/audit?"+q.Encode(), &mine)
	if mine.Total != 2 || len(mine.Entries) != 2 || mine.Entries[0].Action != "unban" ||
		mine.Entries[1].Action != "ban" {
		t.Fatalf("audit for user %s: total %d %+v", uid, mine.Total, mine.Entries)
	}
	expectStatus(t, adminCall(t, http.MethodGet, "/audit?limit=101", nil, false), http.StatusBadRequest,
		"invalid_argument")
}

// TestAdminCaseE22SystemRedacted — E-22: /system matches the contract, reports the development env and both
// migrations, and the raw body never contains the admin password, a PostgreSQL DSN or a "dsn" key.
func TestAdminCaseE22SystemRedacted(t *testing.T) {
	adminToken(t)
	var s struct {
		Database struct {
			Driver     string         `json:"driver"`
			Migrations []string       `json:"migrations"`
			Tables     map[string]int `json:"tables"`
		} `json:"database"`
		Config struct {
			Env      string `json:"env"`
			DevLogin bool   `json:"dev_login"`
		} `json:"config"`
	}
	r := adminGet(t, "/system", &s)
	if s.Config.Env != "development" || !s.Config.DevLogin {
		t.Errorf("config: env %q dev_login %v", s.Config.Env, s.Config.DevLogin)
	}
	if !slices.Contains(s.Database.Migrations, "0002_admin.sql") {
		t.Errorf("migrations %v lack 0002_admin.sql", s.Database.Migrations)
	}
	for _, table := range []string{"users", "sessions", "rooms", "games", "game_actions", "admin_audit",
		"ops_samples"} {
		if _, ok := s.Database.Tables[table]; !ok {
			t.Errorf("table counts lack %s", table)
		}
	}
	if s.Database.Tables["users"] < 1 || s.Database.Tables["admin_audit"] < 1 {
		t.Errorf("table counts: %v", s.Database.Tables)
	}
	secrets := []string{tgt.adminPassword, "postgres://", "postgresql://", `"dsn"`, "password_hash", "$2a$", "$2b$"}
	if dsn := os.Getenv("CATAN_E2E_DB_DSN"); dsn != "" {
		secrets = append(secrets, dsn)
	}
	if p := tgt.proc; p != nil {
		secrets = append(secrets, envValue(p.env, "CATAN_DB_PATH"))
	}
	for _, secret := range secrets {
		if secret != "" && bytes.Contains(r.body, []byte(secret)) {
			t.Errorf("/system leaks %q", redactForLog(secret))
		}
	}
}

// redactForLog keeps a secret's shape in a failure message without printing it.
func redactForLog(s string) string {
	if len(s) <= 4 {
		return "****"
	}
	return fmt.Sprintf("%s…(%d chars)", s[:4], len(s))
}

// e28FinishedBaseline is the games report's finished count before the full game (E-28); -1 = not taken.
var e28FinishedBaseline = -1

// TestAdminCaseE28Baseline — E-28, part 1 (CATAN_E2E_FULL=1 only): remember outcomes.finished before
// TestFullGameHumansAndBots runs (fullgame_test.go sorts after the admin files).
func TestAdminCaseE28Baseline(t *testing.T) {
	if os.Getenv("CATAN_E2E_FULL") != "1" {
		t.Skip("E-28 runs with CATAN_E2E_FULL=1")
	}
	adminToken(t)
	var g gamesReport
	adminGet(t, "/analytics/games?"+freshRange(), &g)
	e28FinishedBaseline = g.Outcomes.Finished
}
