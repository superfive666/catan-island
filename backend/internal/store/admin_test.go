package store_test

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/store/storetest"
)

// openAdmin returns a migrated store and its read-only analytics handle on the same fresh database.
func openAdmin(t *testing.T) (*store.Store, *store.Analytics) {
	t.Helper()
	o := storetest.Options(t)
	s := storetest.OpenWith(t, o)
	a, err := store.OpenAnalytics(ctx, o)
	must(t, err)
	t.Cleanup(func() { _ = a.Close() })
	return s, a
}

func audit(action, target string) store.AuditEntry {
	return store.AuditEntry{At: time.Now(), Action: action, TargetType: store.AuditUser, TargetID: target,
		Outcome: store.OutcomeOK, IP: "127.0.0.1", SessionID8: "0123abcd", Detail: map[string]any{"reason": "spam"}}
}

func session(t *testing.T, s *store.Store, b byte, user int64) []byte {
	t.Helper()
	h := bytes.Repeat([]byte{b}, 32)
	now := time.Now()
	must(t, s.CreateSession(ctx, h, user, now, now.Add(time.Hour)))
	return h
}

// TestBanUser (A-22/23/24): ban purges sessions and audits in one transaction, a banned user's session is refused,
// a second ban keeps the original, unban clears it, a missing user is not found.
func TestBanUser(t *testing.T) {
	s, _ := openAdmin(t)
	u, _ := s.UpsertDevUser(ctx, "ada")
	h := session(t, s, 1, u.ID)
	session(t, s, 2, u.ID)

	changed, revoked, err := s.BanUser(ctx, u.ID, "spam", audit("ban", fmt.Sprint(u.ID)))
	must(t, err)
	if !changed || revoked != 2 {
		t.Fatalf("ban: changed %v revoked %d", changed, revoked)
	}
	got, _ := s.GetUser(ctx, u.ID)
	if got.BannedAt == nil {
		t.Fatal("banned_at not set")
	}
	first := *got.BannedAt
	if _, err := s.SessionUser(ctx, h, time.Now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("session of banned user: %v", err)
	}
	// A session created after the ban (race with login) is still refused.
	h3 := session(t, s, 3, u.ID)
	if _, err := s.SessionUser(ctx, h3, time.Now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("new session of banned user: %v", err)
	}
	later := audit("ban", fmt.Sprint(u.ID))
	later.At = time.Now().Add(time.Hour)
	changed, revoked, err = s.BanUser(ctx, u.ID, "again", later)
	must(t, err)
	if changed || revoked != 1 {
		t.Fatalf("second ban: changed %v revoked %d", changed, revoked)
	}
	if again, _ := s.GetUser(ctx, u.ID); !again.BannedAt.Equal(first) {
		t.Fatalf("second ban moved banned_at: %v", again.BannedAt)
	}
	if _, _, err := s.BanUser(ctx, 9999, "x", audit("ban", "9999")); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing user: %v", err)
	}

	entries, total, err := s.ListAudit(ctx, store.AuditFilter{Action: "ban"}, 10, 0)
	must(t, err)
	if total != 2 || len(entries) != 2 {
		t.Fatalf("audit rows %d %d (failed ban must not be audited)", total, len(entries))
	}
	if d := entries[1].Detail; d["changed"] != true || d["sessions_revoked"] != float64(2) || d["reason"] != "spam" {
		t.Fatalf("audit detail: %v", d)
	}
	if entries[0].SessionID8 != "0123abcd" || entries[0].TargetID != fmt.Sprint(u.ID) {
		t.Fatalf("audit entry: %+v", entries[0])
	}

	changed, err = s.UnbanUser(ctx, u.ID, audit("unban", fmt.Sprint(u.ID)))
	must(t, err)
	if !changed {
		t.Fatal("unban not changed")
	}
	if got, _ := s.GetUser(ctx, u.ID); got.BannedAt != nil {
		t.Fatal("still banned")
	}
	if changed, _ = s.UnbanUser(ctx, u.ID, audit("unban", fmt.Sprint(u.ID))); changed {
		t.Fatal("second unban changed")
	}
	if _, err := s.SessionUser(ctx, h, time.Now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("unban restored a session")
	}
}

func TestAuditDetailBound(t *testing.T) {
	s, _ := openAdmin(t)
	e := audit("ban", "1")
	e.Detail = map[string]any{"reason": string(bytes.Repeat([]byte{'x'}, 3000))}
	if err := s.AppendAudit(ctx, e); !errors.Is(err, store.ErrAuditDetailTooLarge) {
		t.Fatalf("oversized detail: %v", err)
	}
}

func TestResetNicknameAndRevoke(t *testing.T) {
	s, _ := openAdmin(t)
	u, _ := s.UpsertDevUser(ctx, "rude")
	session(t, s, 4, u.ID)
	old, err := s.ResetNickname(ctx, u.ID, fmt.Sprintf("Player %d", u.ID), audit("reset_nickname", "x"))
	must(t, err)
	if old != "rude" {
		t.Fatalf("old nickname %q", old)
	}
	n, err := s.RevokeUserSessions(ctx, u.ID, audit("revoke_sessions", "x"))
	must(t, err)
	if n != 1 {
		t.Fatalf("revoked %d", n)
	}
	if _, err := s.RevokeUserSessions(ctx, 9999, audit("revoke_sessions", "x")); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing user: %v", err)
	}
}

func ids(rows []store.UserRow) []int64 {
	out := []int64{}
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

// TestListUsers (A-25/26): search is a literal substring (wildcards escaped), #id matches exactly, filters and
// whitelisted sorts work, NULL last_login sorts last, a sort outside the whitelist is rejected.
func TestListUsers(t *testing.T) {
	s, an := openAdmin(t)
	ada, _ := s.UpsertDevUser(ctx, "ada")
	pct, _ := s.UpsertDevUser(ctx, "100%_real")
	g, _ := s.UpsertGoogleUser(ctx, "sub-1", "Grace")
	must(t, s.TouchLogin(ctx, g.ID, time.Unix(2000, 0)))
	must(t, s.TouchLogin(ctx, ada.ID, time.Unix(1000, 0)))
	_, _, err := s.BanUser(ctx, pct.ID, "x", audit("ban", "x"))
	must(t, err)
	base := store.UserQuery{ID: -1, Status: "all", Kind: "all", Sort: "id", Order: "asc", Limit: 50}

	cases := []struct {
		name string
		edit func(q *store.UserQuery)
		want []int64
	}{
		{"all", func(*store.UserQuery) {}, []int64{ada.ID, pct.ID, g.ID}},
		{"substring", func(q *store.UserQuery) { q.Q = "a" }, []int64{ada.ID, pct.ID, g.ID}},
		{"percent literal", func(q *store.UserQuery) { q.Q = "%" }, []int64{pct.ID}},
		{"underscore literal", func(q *store.UserQuery) { q.Q = "_" }, []int64{pct.ID}},
		{"case folded", func(q *store.UserQuery) { q.Q = "grace" }, []int64{g.ID}},
		{"by id", func(q *store.UserQuery) { q.Q, q.ID = "#", g.ID }, []int64{g.ID}},
		{"banned", func(q *store.UserQuery) { q.Status = "banned" }, []int64{pct.ID}},
		{"active", func(q *store.UserQuery) { q.Status = "active" }, []int64{ada.ID, g.ID}},
		{"google", func(q *store.UserQuery) { q.Kind = "google" }, []int64{g.ID}},
		{"dev", func(q *store.UserQuery) { q.Kind = "dev" }, []int64{ada.ID, pct.ID}},
		{"desc", func(q *store.UserQuery) { q.Order = "desc" }, []int64{g.ID, pct.ID, ada.ID}},
		{"login asc nulls last", func(q *store.UserQuery) { q.Sort = "last_login_at" }, []int64{ada.ID, g.ID, pct.ID}},
		{"login desc nulls last", func(q *store.UserQuery) { q.Sort, q.Order = "last_login_at", "desc" },
			[]int64{g.ID, ada.ID, pct.ID}},
		{"nickname", func(q *store.UserQuery) { q.Sort = "nickname" }, []int64{pct.ID, g.ID, ada.ID}},
		{"offset", func(q *store.UserQuery) { q.Offset, q.Limit = 1, 1 }, []int64{pct.ID}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := base
			tc.edit(&q)
			rows, total, err := an.ListUsers(ctx, q)
			must(t, err)
			if got := ids(rows); fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
			if q.Offset == 0 && total != int64(len(tc.want)) {
				t.Fatalf("total %d", total)
			}
		})
	}
	for _, bad := range []store.UserQuery{{Sort: "password", Order: "asc"}, {Sort: "id", Order: "asc; DROP"}} {
		if _, _, err := an.ListUsers(ctx, bad); !errors.Is(err, store.ErrBadSort) {
			t.Fatalf("sort %q %q: %v", bad.Sort, bad.Order, err)
		}
	}
	rows, _, _ := an.ListUsers(ctx, base)
	if rows[2].Kind != "google" || rows[0].Kind != "dev" || rows[1].BanReason == nil || *rows[1].BanReason != "x" {
		t.Fatalf("row fields: %+v", rows)
	}
}

// seedGame creates a room with a human and a bot, starts a game and appends n roll actions.
func seedGame(t *testing.T, s *store.Store, owner int64, number string, n int) int64 {
	t.Helper()
	r := newRoom(t, s, owner, number)
	gid, err := s.StartGame(ctx, r, []store.Seat{{Seat: 1, Kind: store.SeatBot, BotName: "Bot 1"}},
		[]byte(`{}`), []byte(`{}`))
	must(t, err)
	for v := 1; v <= n; v++ {
		must(t, s.AppendAction(ctx, store.ActionRecord{GameID: gid, Version: v, Seat: v % 2, Actor: store.ActorBot,
			Action: fmt.Appendf(nil, `{"type":"roll","v":%d}`, v), State: []byte(`{}`)}))
		must(t, store.ExecForTest(ctx, s, `UPDATE game_actions SET created_at = ? WHERE game_id = ? AND version = ?`,
			1_000_000+v, gid, v))
	}
	return gid
}

// TestScanCaps (A-30/A-34): scans stop at the cap, report truncation and keep the newest rows; the prefix filter
// selects one action type with LIKE wildcards escaped.
func TestScanCaps(t *testing.T) {
	s, an := openAdmin(t)
	u, _ := s.UpsertDevUser(ctx, "ada")
	gid := seedGame(t, s, u.ID, "100001", 15)
	must(t, s.AppendAction(ctx, store.ActionRecord{GameID: gid, Version: 16, Seat: 0, Actor: store.ActorHuman,
		Action: []byte(`{"type":"build"}`), State: []byte(`{}`)}))
	must(t, store.ExecForTest(ctx, s, `UPDATE game_actions SET created_at = 1000100 WHERE version = 16`))

	an.ActionCap = 10
	var seen []string
	res, err := an.ScanActions(ctx, 0, math.MaxInt32, `{"type":"roll",`, func(r store.ActionRow) {
		seen = append(seen, r.Action)
	})
	must(t, err)
	if !res.Truncated || res.Scanned != 10 || len(seen) != 10 || seen[0] != `{"type":"roll","v":15}` {
		t.Fatalf("capped scan: %+v first %q", res, seen[0])
	}
	an.ActionCap = 100
	res, err = an.ScanActions(ctx, 0, math.MaxInt32, `{"type":"ro_l"`, func(store.ActionRow) {})
	must(t, err)
	if res.Scanned != 0 {
		t.Fatalf("underscore matched as wildcard: %+v", res)
	}
	res, err = an.ScanActions(ctx, 0, math.MaxInt32, "", func(store.ActionRow) {})
	must(t, err)
	if res.Truncated || res.Scanned != 16 {
		t.Fatalf("full scan: %+v", res)
	}

	b, _ := s.UpsertDevUser(ctx, "bob")
	seedGame(t, s, b.ID, "100002", 0)
	an.GameCap = 1
	var games []int64
	gres, err := an.ScanGames(ctx, 0, math.MaxInt64/2, false, func(g store.GameRow) { games = append(games, g.ID) })
	must(t, err)
	if !gres.Truncated || len(games) != 1 || games[0] == gid {
		t.Fatalf("game scan kept %v (%+v)", games, gres)
	}
}

// TestAnalyticsReadOnly (A-35): the analytics handle cannot write, on either dialect.
func TestAnalyticsReadOnly(t *testing.T) {
	s, an := openAdmin(t)
	u, _ := s.UpsertDevUser(ctx, "ada")
	if err := store.AnalyticsExecForTest(ctx, an, `UPDATE users SET nickname = 'x' WHERE id = ?`, u.ID); err == nil {
		t.Fatal("analytics handle wrote")
	}
	if got, _ := s.GetUser(ctx, u.ID); got.Nickname != "ada" {
		t.Fatalf("nickname changed: %q", got.Nickname)
	}
	if _, _, err := an.ListUsers(ctx, store.UserQuery{ID: -1, Status: "all", Kind: "all", Sort: "id",
		Order: "asc", Limit: 1}); err != nil {
		t.Fatalf("read on analytics handle: %v", err)
	}
}

// TestOpsSamples (A-36): one sample per minute, ordered, pruned by age.
func TestOpsSamples(t *testing.T) {
	s, an := openAdmin(t)
	must(t, s.InsertOpsSample(ctx, time.Unix(600, 0), 3, 1, 2))
	must(t, s.InsertOpsSample(ctx, time.Unix(600, 0), 9, 9, 9))
	must(t, s.InsertOpsSample(ctx, time.Unix(300, 0), 1, 0, 0))
	got, err := an.OpsSamples(ctx, 0, 1000)
	must(t, err)
	if len(got) != 2 || got[0].At != 300 || got[1].Online != 3 {
		t.Fatalf("samples: %+v", got)
	}
	must(t, s.DeleteOpsSamplesBefore(ctx, time.Unix(400, 0)))
	first, err := an.FirstSample(ctx)
	must(t, err)
	if first == nil || *first != 600 {
		t.Fatalf("first sample %v", first)
	}
}

// TestRecentGamesAndUserGames (A-37): a user's games carry the outcome inputs; a leaver is flagged.
func TestRecentGamesAndUserGames(t *testing.T) {
	s, an := openAdmin(t)
	a, _ := s.UpsertDevUser(ctx, "ada")
	b, _ := s.UpsertDevUser(ctx, "bob")
	r := newRoom(t, s, a.ID, "200001")
	must(t, s.AddSeat(ctx, r, store.Seat{Seat: 1, Kind: store.SeatHuman, UserID: b.ID}))
	_, err := s.StartGame(ctx, r, nil, []byte(`{}`), []byte(`{}`))
	must(t, err)
	_, err = s.LeaveGame(ctx, r, 1)
	must(t, err)
	g, _ := s.GameByRoom(ctx, r)
	w := 0
	must(t, s.FinishGame(ctx, g, store.GameFinished, &w, store.Records{Winner: a.ID, Players: []int64{a.ID, b.ID}}))

	games, err := an.UserRecentGames(ctx, b.ID)
	must(t, err)
	if len(games) != 1 || !games[0].LeftGame || games[0].Seat != 1 || games[0].WinnerSeat == nil ||
		games[0].RoomNumber != "200001" || games[0].FinishedAt == nil {
		t.Fatalf("bob's games: %+v", games)
	}
	recent, err := an.RecentGames(ctx, 8)
	must(t, err)
	if len(recent) != 1 || recent[0].Status != store.GameFinished {
		t.Fatalf("recent: %+v", recent)
	}
}

// TestAnalyticsEmptyAndHuge (A-38/39): an empty database answers zeros; counters near the column limit (INTEGER on
// PostgreSQL) survive the scan into int64.
func TestAnalyticsEmptyAndHuge(t *testing.T) {
	s, an := openAdmin(t)
	tot, err := an.AllTimeTotals(ctx)
	must(t, err)
	if tot != (store.AllTime{}) {
		t.Fatalf("empty totals: %+v", tot)
	}
	if last, err := an.LastSample(ctx); err != nil || last != nil {
		t.Fatalf("empty last sample: %v %v", last, err)
	}
	u, _ := s.UpsertDevUser(ctx, "big")
	const big = int64(2_000_000_000)
	must(t, store.ExecForTest(ctx, s, `UPDATE users SET games_played = ?, wins = ? WHERE id = ?`, big, big-1, u.ID))
	row, err := an.UserByID(ctx, u.ID)
	must(t, err)
	if row.GamesPlayed != big || row.Wins != big-1 {
		t.Fatalf("huge counters: %+v", row)
	}
	if _, err := an.UserByID(ctx, 424242); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing user: %v", err)
	}
}
