package e2e

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// TestWSUnauthenticated: the upgrade itself needs a valid session; without one it is a plain 401, never a socket.
func TestWSUnauthenticated(t *testing.T) {
	for name, token := range map[string]string{"no token": "", "unknown token": strings.Repeat("A", 43)} {
		ws, res, err := dialWS(token)
		if err == nil {
			_ = ws.CloseNow()
			t.Fatalf("%s: upgrade succeeded", name)
		}
		if res == nil || res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: %v (response %v)", name, err, res)
		}
	}
}

// TestWSHandshakeAndPushOnly: hello is seq 1 with the caller's id; the socket is push-only, so any client message
// closes it with a policy violation.
func TestWSHandshakeAndPushOnly(t *testing.T) {
	c := login(t, "wshello")
	ws := c.connectWS()
	_, m := ws.must(0, wsTimeout, "hello", isType("hello"))
	if m.Seq != 1 {
		t.Fatalf("hello seq = %d", m.Seq)
	}
	var hello struct {
		UserID int64 `json:"user_id"`
	}
	if err := json.Unmarshal(m.Data, &hello); err != nil || hello.UserID != c.user.ID {
		t.Fatalf("hello = %s", m.Data)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ws.ws.Write(ctx, websocket.MessageText, []byte(`{"type":"subscribe","room":"123456"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}
	code, err := ws.waitClosed(wsTimeout)
	if err != nil || code != websocket.StatusPolicyViolation {
		t.Fatalf("after a client message: close %d (%v), want %d", code, err, websocket.StatusPolicyViolation)
	}
}

// TestWSStreamDuringPlay: on connect to a running game the order is hello, room.state, game.state; then, while
// the human plays, every push is a complete, monotonic, redacted snapshot (checked per message by wsConn), and
// each applied action reaches the socket.
func TestWSStreamDuringPlay(t *testing.T) {
	a := loginClean(t, "wsplay")
	rm := a.createRoom(map[string]any{"max_players": 3, "max_rounds": 20})
	a.start(rm.Number)
	ws := a.connectWS()
	_, first := ws.must(0, wsTimeout, "game.state", isType("game.state"))
	if got := msgTypes(ws.snapshot(), 3); strings.Join(got, ",") != "hello,room.state,game.state" {
		t.Fatalf("connect sequence = %v", got)
	}
	from := stateOf(t, first).Version
	final := driveUntil(t, rm.Number, []*client{a}, 60*time.Second, func(s []gameState) bool {
		return s[0].View.Round >= 2
	})[0].Version
	ws.must(0, wsTimeout, "the polled version pushed", func(m wsMsg) bool {
		return m.Type == "game.state" && stateOf(t, m).Version >= final
	})
	applied := map[int]bool{}
	for _, m := range ws.snapshot() {
		if gs := stateOf(t, m); m.Type == "game.state" && len(gs.Events) > 0 {
			applied[gs.Version] = true
		}
	}
	for v := from + 1; v <= final; v++ {
		if !applied[v] {
			t.Fatalf("version %d (of %d..%d) never pushed with its events", v, from+1, final)
		}
	}
}

// TestWSReplacesOlderConnection: one connection per user. A second connection replaces the first (closed with
// 1001) and starts from a full snapshot; a user in another room never receives this room's pushes.
func TestWSReplacesOlderConnection(t *testing.T) {
	a := loginClean(t, "wsrepa")
	outsider := loginClean(t, "wsrepo")
	rm := a.createRoom(map[string]any{"max_players": 3, "max_rounds": 20})
	a.start(rm.Number)
	other := outsider.createRoom(map[string]any{"max_players": 3})
	ow := outsider.connectWS()
	ow.must(0, wsTimeout, "outsider's room.state", isType("room.state"))

	first := a.connectWS()
	first.must(0, wsTimeout, "game.state", isType("game.state"))
	second := a.connectWS()
	if code, err := first.waitClosed(wsTimeout); err != nil || code != websocket.StatusGoingAway {
		t.Fatalf("old connection: close %d (%v), want 1001", code, err)
	}
	second.must(0, wsTimeout, "game.state on the new connection", isType("game.state"))
	if got := msgTypes(second.snapshot(), 3); strings.Join(got, ",") != "hello,room.state,game.state" {
		t.Fatalf("replacing connection sequence = %v", got)
	}
	driveUntil(t, rm.Number, []*client{a}, 30*time.Second, func(s []gameState) bool { return s[0].View.Round >= 1 })
	for _, m := range ow.snapshot() {
		if m.Type == "game.state" || (m.Type == "room.state" && roomOf(t, m).Number != other.Number) {
			t.Fatalf("outsider received %s of another room: %s", m.Type, truncate(m.Data))
		}
	}
}

// TestCrashRecovery: SIGKILL the server mid-game, restart it on the same database, and a reconnecting client gets
// the identical game back (only the clocks restart) through the normal connect sequence; the game then goes on.
// The black-box twin of backend/cmd/catan-server TestCrashRecovery.
func TestCrashRecovery(t *testing.T) {
	lc := needLifecycle(t)
	a := loginClean(t, "crash")
	rm := a.createRoom(map[string]any{"max_players": 3, "max_rounds": 20})
	a.start(rm.Number)
	n := rm.Number

	// Make one setup move, then stop on the human's next decision: nothing moves while it waits on us.
	gs := waitState(t, a, n, 30*time.Second, "own setup placement", canAct)
	a.mustAct(n, gs.Version, basicMove(gs.View))
	gs = waitState(t, a, n, 30*time.Second, "own next decision", canAct)
	ws := a.connectWS()
	ws.must(0, wsTimeout, "game.state", func(m wsMsg) bool {
		return m.Type == "game.state" && stateOf(t, m).Version == gs.Version
	})
	before := withoutClock(t, a, n)

	if err := lc.kill(); err != nil {
		t.Fatalf("kill: %v", err)
	}
	if _, err := ws.waitClosed(wsTimeout); err != nil {
		t.Fatalf("socket survived the crash: %v", err)
	}
	if err := lc.start(); err != nil {
		t.Fatalf("restart: %v", err)
	}
	if after := withoutClock(t, a, n); after != before {
		t.Fatalf("state changed across the crash:\nbefore %s\nafter  %s", before, after)
	}
	cur := a.do(http.MethodGet, "/api/v1/rooms/current", nil)
	expectStatus(t, cur, http.StatusOK, "")

	ws2 := a.connectWS()
	_, m := ws2.must(0, wsTimeout, "game.state after restart", isType("game.state"))
	if got := msgTypes(ws2.snapshot(), 3); strings.Join(got, ",") != "hello,room.state,game.state" {
		t.Fatalf("connect sequence after restart = %v", got)
	}
	snap := stateOf(t, m)
	if snap.Version != gs.Version || snap.View.Timer == nil {
		t.Fatalf("snapshot after restart: v%d (want v%d), timer %v", snap.Version, gs.Version, snap.View.Timer)
	}
	next := a.mustAct(n, snap.Version, basicMove(snap.View))
	ws2.must(0, wsTimeout, "the move after restart pushed", func(m wsMsg) bool {
		return m.Type == "game.state" && stateOf(t, m).Version >= next.Version
	})
}

// withoutClock is the caller's game view without the timer, which legitimately restarts with the server.
func withoutClock(t *testing.T, c *client, number string) string {
	t.Helper()
	r := c.do(http.MethodGet, "/api/v1/rooms/"+number+"/game", nil)
	expectStatus(t, r, http.StatusOK, "")
	var gs struct {
		View map[string]any `json:"view"`
	}
	r.decode(t, &gs)
	delete(gs.View, "timer")
	b, err := json.Marshal(gs.View)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// msgTypes lists the types of the first n messages.
func msgTypes(msgs []wsMsg, n int) []string {
	var out []string
	for _, m := range msgs[:min(n, len(msgs))] {
		out = append(out, m.Type)
	}
	return out
}
