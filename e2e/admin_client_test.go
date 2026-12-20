package e2e

// Admin (Harbourmaster) helpers and models for the admin_*_test.go cases of docs/ADMIN-DESIGN.md §12.5. Every admin
// call goes to the admin listener (tgt.adminURL) and, unless marked raw, its final response is validated against
// contracts/openapi.yaml like every other e2e response.

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const adminPrefix = "/api/admin/v1"

// needAdmin skips when the target has no admin listener configured (remote target without CATAN_E2E_ADMIN_URL and
// CATAN_E2E_ADMIN_PASSWORD). The bootstrapped server always has one, so bootstrap mode never skips.
func needAdmin(t *testing.T) {
	t.Helper()
	if tgt.adminURL == "" {
		t.Skip("remote target without CATAN_E2E_ADMIN_URL / CATAN_E2E_ADMIN_PASSWORD")
	}
}

// exactCounts reports whether aggregation deltas can be asserted exactly: the bootstrapped server only serves this
// (sequential) suite, so nothing else moves its numbers. A remote target may have other traffic, so deltas are
// lower bounds there.
func exactCounts() bool { return tgt.proc != nil }

// expectDelta checks an aggregation delta: exact on the bootstrapped server, a lower bound on a remote target.
func expectDelta(t *testing.T, what string, got, want int) {
	t.Helper()
	if got < want || (exactCounts() && got != want) {
		t.Errorf("%s: delta %d, want %d", what, got, want)
	}
}

// adminOpts tunes adminDo.
type adminOpts struct {
	token  string
	origin string
	raw    bool // skip contract validation
}

// adminDo sends one request to the admin listener; path is relative to /api/admin/v1 unless it starts with
// "/api/" or is "/" (then it is used as is).
func adminDo(t *testing.T, method, path string, body any, o adminOpts) resp {
	t.Helper()
	full := path
	if !strings.HasPrefix(path, "/api/") && path != "/" {
		full = adminPrefix + path
	}
	ro := reqOpts{token: o.token, raw: o.raw, base: tgt.adminURL}
	if o.origin != "" {
		ro.header = map[string]string{"Origin": o.origin}
	}
	return do(t, method, full, body, ro)
}

// validateAdmin validates a response that was fetched raw (e.g. after a 429 retry loop).
func validateAdmin(t *testing.T, method, path string, r resp) {
	t.Helper()
	vreq, _ := http.NewRequest(method, "http://e2e"+adminPrefix+path, nil)
	validateResponse(t, vreq, r.status, r.header, r.body)
}

// ---- the suite's admin session (ADMIN-DESIGN §12.5, E-02 decision: log in once, reuse the token) ----

var (
	adminMu    sync.Mutex
	adminCache string
)

// adminLogin performs POST /session with the configured password. 429 (the per-IP limiter, 5/min) is waited out
// so a re-login late in the suite never flakes.
func adminLogin(t *testing.T) string {
	t.Helper()
	waitAdminPort(10 * time.Second)
	var r resp
	for attempt := 0; ; attempt++ {
		r = adminDo(t, http.MethodPost, "/session", map[string]string{"password": tgt.adminPassword}, adminOpts{})
		if r.status != http.StatusTooManyRequests || attempt >= 45 {
			break
		}
		time.Sleep(2 * time.Second)
	}
	expectStatus(t, r, http.StatusOK, "")
	var s adminSession
	r.decode(t, &s)
	if s.Token == nil || len(*s.Token) != 43 {
		t.Fatalf("admin login: token %v", s.Token)
	}
	return *s.Token
}

// waitAdminPort gives the admin listener a moment to accept connections: the bootstrap (and a crash-test restart)
// only waits for the public /healthz. It never fails; the request that follows reports a dead listener.
func waitAdminPort(timeout time.Duration) {
	u, err := url.Parse(tgt.adminURL)
	if err != nil {
		return
	}
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if c, err := net.DialTimeout("tcp", u.Host, time.Second); err == nil {
			_ = c.Close()
			return
		}
	}
}

// adminToken returns the suite's shared admin token, logging in at first use.
func adminToken(t *testing.T) string {
	t.Helper()
	needAdmin(t)
	adminMu.Lock()
	defer adminMu.Unlock()
	if adminCache == "" {
		adminCache = adminLogin(t)
	}
	return adminCache
}

// dropAdminToken forgets a token the server no longer accepts (e.g. after the crash test restarted it).
func dropAdminToken(stale string) {
	adminMu.Lock()
	defer adminMu.Unlock()
	if adminCache == stale {
		adminCache = ""
	}
}

// adminCall sends an authenticated request with the shared session. 429 (per-session read/write limiters) is
// waited out like a real client; a 401 on the cached token re-logs in once (sessions live in memory, so a server
// restart drops them). The final response is contract-validated unless raw.
func adminCall(t *testing.T, method, path string, body any, raw bool) resp {
	t.Helper()
	relogged := false
	for attempt := 0; ; attempt++ {
		token := adminToken(t)
		r := adminDo(t, method, path, body, adminOpts{token: token, raw: true})
		switch {
		case r.status == http.StatusUnauthorized && !relogged:
			relogged = true
			dropAdminToken(token)
			continue
		case r.status == http.StatusTooManyRequests && attempt < 120:
			time.Sleep(300 * time.Millisecond)
			continue
		}
		if !raw {
			validateAdmin(t, method, path, r)
		}
		return r
	}
}

// adminGet fetches path and decodes a 200 response into out.
func adminGet(t *testing.T, path string, out any) resp {
	t.Helper()
	r := adminCall(t, http.MethodGet, path, nil, false)
	expectStatus(t, r, http.StatusOK, "")
	if out != nil {
		r.decode(t, out)
	}
	return r
}

// adminPost posts body (nil = no body) and returns the response.
func adminPost(t *testing.T, path string, body any) resp {
	t.Helper()
	return adminCall(t, http.MethodPost, path, body, false)
}

// moderate posts a moderation action that must succeed and returns its result.
func moderate(t *testing.T, userID int64, action string, body any) adminModeration {
	t.Helper()
	r := adminPost(t, fmt.Sprintf("/users/%d/%s", userID, action), body)
	expectStatus(t, r, http.StatusOK, "")
	var m adminModeration
	r.decode(t, &m)
	if m.User.ID != userID {
		t.Fatalf("%s: result for user %d, want %d", action, m.User.ID, userID)
	}
	return m
}

func adminUser(t *testing.T, id int64) adminUserDetail {
	t.Helper()
	var d adminUserDetail
	adminGet(t, fmt.Sprintf("/users/%d", id), &d)
	return d
}

// quarantine force-closes a live room through the admin and returns the result.
func quarantine(t *testing.T, number, reason string) adminRoomAction {
	t.Helper()
	r := adminPost(t, "/rooms/"+number+"/quarantine", map[string]string{"reason": reason})
	expectStatus(t, r, http.StatusOK, "")
	var a adminRoomAction
	r.decode(t, &a)
	if a.RoomNumber != number || a.Effect != "quarantined" {
		t.Fatalf("quarantine %s: %+v", number, a)
	}
	return a
}

// devLoginStatus tries a dev login for an existing username and returns the raw response (banned users get 403).
func devLoginStatus(t *testing.T, name string) resp {
	t.Helper()
	o := reqOpts{}
	if tgt.trustedXFF {
		o.xff = nextIP()
	}
	return do(t, http.MethodPost, "/api/v1/auth/dev", map[string]string{"username": name}, o)
}

// errMessage returns error.message of an error body.
func (r resp) errMessage() string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.body, &e)
	return e.Error.Message
}

// ---- report ranges ----

// suiteDay is the UTC date the suite started on: every report range starts there, so before/after snapshots of
// one test always cover the same past.
var suiteDay = time.Now().UTC().Truncate(24 * time.Hour)

var rangeSeq atomic.Int32

// freshRange returns report params that are unique per call, so the 60 s report cache (keyed by report, from, to,
// tz_offset) never serves a stale snapshot to a before/after pair. from = the suite's UTC day, to = UTC tomorrow
// (allowed: to <= today + 1), tz_offset = a fresh 1..720 minutes. The window [from - tz, to + 1d - tz) therefore
// always contains every event since the suite started (tz < 1 day), whatever the clock does in between.
func freshRange() string {
	tz := rangeSeq.Add(1)%720 + 1
	to := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1)
	v := url.Values{}
	v.Set("from", suiteDay.Format(time.DateOnly))
	v.Set("to", to.Format(time.DateOnly))
	v.Set("tz_offset", fmt.Sprint(tz))
	return v.Encode()
}

// ---- admin models (only the fields the suite reads; the contract checks the rest) ----

type adminSession struct {
	Token              *string `json:"token"`
	CreatedAt          string  `json:"created_at"`
	ExpiresAt          string  `json:"expires_at"`
	IdleTimeoutSeconds int     `json:"idle_timeout_seconds"`
	IP                 string  `json:"ip"`
	SessionID8         string  `json:"session_id8"`
}

type adminStats struct {
	GamesPlayed int     `json:"games_played"`
	Wins        int     `json:"wins"`
	Losses      int     `json:"losses"`
	WinRate     float64 `json:"win_rate"`
}

type adminUserSummary struct {
	ID       int64      `json:"id"`
	Nickname string     `json:"nickname"`
	Kind     string     `json:"kind"`
	Stats    adminStats `json:"stats"`
	Status   string     `json:"status"`
	Online   bool       `json:"online"`
	InRoom   *string    `json:"in_room"`
}

type adminUserDetail struct {
	adminUserSummary
	Ban *struct {
		At     string `json:"at"`
		Reason string `json:"reason"`
	} `json:"ban"`
	SessionsActive int `json:"sessions_active"`
	RecentGames    []struct {
		GameID     int64  `json:"game_id"`
		RoomNumber string `json:"room_number"`
		Status     string `json:"status"`
		Seat       int    `json:"seat"`
		Outcome    string `json:"outcome"`
	} `json:"recent_games"`
	ActionMix map[string]int    `json:"action_mix"`
	Audit     []adminAuditEntry `json:"audit"`
}

type adminUserList struct {
	Total  int                `json:"total"`
	Limit  int                `json:"limit"`
	Offset int                `json:"offset"`
	Users  []adminUserSummary `json:"users"`
}

// find returns the listed user with id, or nil.
func (l adminUserList) find(id int64) *adminUserSummary {
	for i := range l.Users {
		if l.Users[i].ID == id {
			return &l.Users[i]
		}
	}
	return nil
}

type adminModeration struct {
	User    adminUserSummary `json:"user"`
	Changed bool             `json:"changed"`
	Effects struct {
		SessionsRevoked int     `json:"sessions_revoked"`
		Disconnected    bool    `json:"disconnected"`
		RoomNumber      *string `json:"room_number"`
		RoomEffect      string  `json:"room_effect"`
	} `json:"effects"`
}

type adminAuditEntry struct {
	ID         int64          `json:"id"`
	At         time.Time      `json:"at"`
	Action     string         `json:"action"`
	TargetType string         `json:"target_type"`
	TargetID   *string        `json:"target_id"`
	Outcome    string         `json:"outcome"`
	IP         string         `json:"ip"`
	SessionID8 *string        `json:"session_id8"`
	Detail     map[string]any `json:"detail"`
}

type adminAuditList struct {
	Total   int               `json:"total"`
	Limit   int               `json:"limit"`
	Offset  int               `json:"offset"`
	Entries []adminAuditEntry `json:"entries"`
}

type adminLiveSeat struct {
	Seat     int     `json:"seat"`
	Kind     string  `json:"kind"`
	UserID   *int64  `json:"user_id"`
	Nickname *string `json:"nickname"`
	Online   *bool   `json:"online"`
	LeftGame bool    `json:"left_game"`
}

type adminLiveRoom struct {
	Number      string          `json:"number"`
	Status      string          `json:"status"`
	HasPassword bool            `json:"has_password"`
	MaxPlayers  int             `json:"max_players"`
	Seats       []adminLiveSeat `json:"seats"`
	Game        *struct {
		ID       int64  `json:"id"`
		Phase    string `json:"phase"`
		Version  int    `json:"version"`
		PublicVP []int  `json:"public_vp"`
	} `json:"game"`
}

type adminLiveRooms struct {
	Rooms []adminLiveRoom `json:"rooms"`
}

// find returns the live room with number, or nil.
func (l adminLiveRooms) find(number string) *adminLiveRoom {
	for i := range l.Rooms {
		if l.Rooms[i].Number == number {
			return &l.Rooms[i]
		}
	}
	return nil
}

type adminRoomAction struct {
	RoomNumber string `json:"room_number"`
	GameID     *int64 `json:"game_id"`
	Effect     string `json:"effect"`
}

type adminGameSummary struct {
	ID         int64  `json:"id"`
	RoomNumber string `json:"room_number"`
	Status     string `json:"status"`
	Players    int    `json:"players"`
	Humans     int    `json:"humans"`
	Bots       int    `json:"bots"`
	Actions    int    `json:"actions"`
}

type adminGameList struct {
	Total int                `json:"total"`
	Games []adminGameSummary `json:"games"`
}

type adminGameDetail struct {
	adminGameSummary
	Phase string `json:"phase"`
	Seats []struct {
		Seat     int            `json:"seat"`
		Kind     string         `json:"kind"`
		UserID   *int64         `json:"user_id"`
		Outcome  string         `json:"outcome"`
		VP       *int           `json:"vp"`
		PublicVP int            `json:"public_vp"`
		Actions  map[string]int `json:"actions"`
	} `json:"seats"`
	Dice struct {
		Rolls int   `json:"rolls"`
		Sums  []int `json:"sums"`
	} `json:"dice"`
	ActionTypes map[string]int `json:"action_types"`
}

type adminOverview struct {
	Live struct {
		OnlinePlayers int `json:"online_players"`
		RoomsOpen     int `json:"rooms_open"`
		RoomsPlaying  int `json:"rooms_playing"`
	} `json:"live"`
	Series14d []json.RawMessage `json:"series_14d"`
}

type activityDay struct {
	Date           string `json:"date"`
	NewUsers       int    `json:"new_users"`
	PlayersSeated  int    `json:"players_seated"`
	RoomsCreated   int    `json:"rooms_created"`
	GamesStarted   int    `json:"games_started"`
	GamesFinished  int    `json:"games_finished"`
	GamesAbandoned int    `json:"games_abandoned"`
	GamesPlaying   int    `json:"games_playing"`
}

type activityReport struct {
	Totals struct {
		NewUsers      int `json:"new_users"`
		PlayersSeated int `json:"players_seated"`
	} `json:"totals"`
	Days []activityDay `json:"days"`
}

// sum adds field over every day of the report.
func (a activityReport) sum(field func(activityDay) int) int {
	n := 0
	for _, d := range a.Days {
		n += field(d)
	}
	return n
}

type diceReport struct {
	Rolls   int `json:"rolls"`
	Skipped int `json:"skipped"`
	Sums    []struct {
		Sum      int `json:"sum"`
		Observed int `json:"observed"`
	} `json:"sums"`
	Faces []struct {
		Face     int `json:"face"`
		Observed int `json:"observed"`
	} `json:"faces"`
	Verdict string `json:"verdict"`
}

type countBucket struct {
	Players int `json:"players"`
	Humans  int `json:"humans"`
	Count   int `json:"count"`
}

type gamesReport struct {
	Outcomes struct {
		Finished  int `json:"finished"`
		Abandoned int `json:"abandoned"`
		Playing   int `json:"playing"`
	} `json:"outcomes"`
	TableSize     []countBucket `json:"table_size"`
	HumansPerGame []countBucket `json:"humans_per_game"`
}

// tableSize returns the count of games with n players.
func (g gamesReport) tableSize(n int) int {
	for _, b := range g.TableSize {
		if b.Players == n {
			return b.Count
		}
	}
	return 0
}

// humans returns the count of games with n humans.
func (g gamesReport) humans(n int) int {
	for _, b := range g.HumansPerGame {
		if b.Humans == n {
			return b.Count
		}
	}
	return 0
}

type winsReport struct {
	FinishedGames int `json:"finished_games"`
	WinnerKind    struct {
		Human int `json:"human"`
		Bot   int `json:"bot"`
	} `json:"winner_kind"`
}

type economyReport struct {
	Builds struct {
		Roads          int `json:"roads"`
		Settlements    int `json:"settlements"`
		Cities         int `json:"cities"`
		DevCardsBought int `json:"dev_cards_bought"`
	} `json:"builds"`
	Setup struct {
		Settlements int `json:"settlements"`
		Roads       int `json:"roads"`
	} `json:"setup"`
	RobberMoves int `json:"robber_moves"`
}

type actorsReport struct {
	Totals map[string]int `json:"totals"`
	Seats  struct {
		Human int `json:"human"`
		Bot   int `json:"bot"`
	} `json:"seats"`
	Games int `json:"games"`
}

// total sums every actor.
func (a actorsReport) total() int {
	n := 0
	for _, c := range a.Totals {
		n += c
	}
	return n
}

// reportSnapshot is one fresh read of every report a cross-check needs.
type reportSnapshot struct {
	activity activityReport
	games    gamesReport
	dice     diceReport
	economy  economyReport
	actors   actorsReport
}

func takeReports(t *testing.T) reportSnapshot {
	t.Helper()
	var s reportSnapshot
	adminGet(t, "/analytics/activity?"+freshRange(), &s.activity)
	adminGet(t, "/analytics/games?"+freshRange(), &s.games)
	adminGet(t, "/analytics/dice?"+freshRange(), &s.dice)
	adminGet(t, "/analytics/economy?"+freshRange(), &s.economy)
	adminGet(t, "/analytics/actors?"+freshRange(), &s.actors)
	return s
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
