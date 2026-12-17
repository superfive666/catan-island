package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/bot"
	"github.com/superfive666/catan-island/backend/internal/game"
)

// These tests run the real binary as a black box over HTTP: the full flow of a game, and a crash (SIGKILL) in the
// middle of one. CATAN_SMOKE_URL points TestFullFlow at an already running dev server instead (make dev), where
// the test plays its human seat itself through bot.Decide, since the default human clocks are long.

// fast clocks: humans who do not act are played by the server within milliseconds.
var fastEnv = []string{"CATAN_TURN_TIMEOUT=50ms", "CATAN_SETUP_TIMEOUT=50ms", "CATAN_DISCARD_TIMEOUT=50ms",
	"CATAN_ROBBER_TIMEOUT=50ms", "CATAN_TRADE_TIMEOUT=50ms", "CATAN_TURN_HARD_CAP=10s", "CATAN_ANIM_GRACE=0s",
	"CATAN_BOT_DELAY=1ms"}

// slowHumans: bots still move at once, but a human's setup placement waits an hour.
var slowHumans = []string{"CATAN_SETUP_TIMEOUT=1h", "CATAN_TURN_TIMEOUT=1h", "CATAN_TURN_HARD_CAP=2h",
	"CATAN_BOT_DELAY=1ms"}

type proc struct {
	t    *testing.T
	bin  string
	dir  string
	url  string
	addr string
	cmd  *exec.Cmd
	log  *bytes.Buffer
	done chan error
}

func buildServer(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "catan-server")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func newProc(t *testing.T) *proc {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	p := &proc{t: t, bin: buildServer(t), dir: t.TempDir(), url: "http://" + addr, addr: addr}
	if err := os.WriteFile(filepath.Join(p.dir, "index.html"), []byte("<!doctype html><title>CatIsland</title>"),
		0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.kill(syscall.SIGTERM) })
	return p
}

// start runs the binary on the same database and port, with extra environment.
func (p *proc) start(env ...string) {
	p.t.Helper()
	p.log = &bytes.Buffer{}
	p.cmd = exec.Command(p.bin)
	p.cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "CATAN_ENV=development", "CATAN_AUTH_DEV_LOGIN=true",
		"CATAN_HTTP_ADDR=" + p.addr, "CATAN_DB_PATH=" + filepath.Join(p.dir, "data", "catan.db"),
		"CATAN_WEB_DIR=" + p.dir, "CATAN_LOG_LEVEL=warn"}, env...)
	p.cmd.Stdout, p.cmd.Stderr = p.log, p.log
	if err := p.cmd.Start(); err != nil {
		p.t.Fatal(err)
	}
	p.done = make(chan error, 1)
	go func(c *exec.Cmd, done chan error) { done <- c.Wait() }(p.cmd, p.done)
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if res, err := http.Get(p.url + "/healthz"); err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
	}
	p.t.Fatalf("server not healthy:\n%s", p.log)
}

// kill stops the server with sig (SIGKILL: a crash, nothing flushed or drained).
func (p *proc) kill(sig syscall.Signal) {
	if p.cmd == nil {
		return
	}
	_ = p.cmd.Process.Signal(sig)
	select {
	case err := <-p.done:
		if sig == syscall.SIGTERM && err != nil {
			p.t.Errorf("graceful stop: %v\n%s", err, p.log)
		}
	case <-time.After(20 * time.Second):
		_ = p.cmd.Process.Kill()
		p.t.Errorf("server did not stop\n%s", p.log)
	}
	p.cmd = nil
}

// client is a dev-login user of a server.
type client struct {
	t     *testing.T
	base  string
	token string
}

func (c *client) do(method, path, body string) (int, []byte) {
	c.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+path, rd)
	if err != nil {
		c.t.Fatal(err)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func (c *client) must(method, path, body string, status int, out any) {
	c.t.Helper()
	code, b := c.do(method, path, body)
	if code != status {
		c.t.Fatalf("%s %s: %d %s", method, path, code, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			c.t.Fatal(err)
		}
	}
}

func login(t *testing.T, base, name string) *client {
	t.Helper()
	c := &client{t: t, base: base}
	var s struct{ Token string }
	c.must(http.MethodPost, "/api/v1/auth/dev", `{"username":"`+name+`"}`, http.StatusOK, &s)
	c.token = s.Token
	return c
}

type gameState struct {
	Version int             `json:"version"`
	View    json.RawMessage `json:"view"`
}

// play submits bot.Decide's move for the caller's seat whenever it has a legal action, until the room is gone.
// Races with the server's own clocks (409, 403, 422) just refetch.
func (c *client) play(number string, limit time.Duration) {
	c.t.Helper()
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); {
		code, b := c.do(http.MethodGet, "/api/v1/rooms/"+number+"/game", "")
		if code == http.StatusNotFound {
			return // finished: members are freed
		}
		if code != http.StatusOK {
			c.t.Fatalf("game: %d %s", code, b)
		}
		var gs gameState
		var view game.View
		if err := json.Unmarshal(b, &gs); err != nil {
			c.t.Fatal(err)
		}
		if err := json.Unmarshal(gs.View, &view); err != nil {
			c.t.Fatal(err)
		}
		if len(view.LegalActions) == 0 {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		a := bot.Decide(view, view.You)
		body := fmt.Sprintf(`{"expected_version":%d,"action":%s}`, gs.Version, wireAction(c.t, a))
		if code, b := c.do(http.MethodPost, "/api/v1/rooms/"+number+"/game/actions", body); code !=
			http.StatusOK && code != http.StatusConflict && code != http.StatusForbidden &&
			code != http.StatusUnprocessableEntity && code != http.StatusNotFound {
			c.t.Fatalf("action %s: %d %s", body, code, b)
		}
	}
	c.t.Fatalf("game in room %s not over within %s", number, limit)
}

// wireAction is the contract form of an engine action (no seat, dice or steal index).
func wireAction(t *testing.T, a game.Action) string {
	t.Helper()
	m := map[string]any{"type": a.Type}
	switch a.Type {
	case game.ActPlaceSettlement, game.ActBuildSettlement, game.ActBuildCity:
		m["vertex"] = a.Vertex
	case game.ActPlaceRoad, game.ActBuildRoad:
		m["edge"] = a.Edge
	case game.ActDiscard:
		m["cards"] = a.Cards
	case game.ActMoveRobber:
		m["hex"], m["victim"] = a.Hex, a.Victim
	case game.ActPlayMonopoly:
		m["resource"] = a.Resource
	case game.ActPlayInvention:
		m["a"], m["b"] = a.A, a.B
	case game.ActBankTrade:
		m["give"], m["get"] = a.GiveOne, a.GetOne
	case game.ActProposeTrade:
		m["give"], m["get"] = a.Give, a.Get
	case game.ActRespondTrade:
		m["response"] = a.Response
		if a.Response == game.RespCounter {
			m["give"], m["get"] = a.Give, a.Get
		}
	case game.ActConfirmTrade:
		m["seat"] = a.Target
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type stats struct {
	Stats struct {
		GamesPlayed int `json:"games_played"`
		Wins        int `json:"wins"`
		Losses      int `json:"losses"`
	} `json:"stats"`
}

// fullFlow: probes, island, landing, dev login → room → a bot → start (the rest filled with bots) → the whole
// game → records.
func fullFlow(t *testing.T, base string, name string, playHuman bool) {
	for _, p := range []string{"/healthz", "/readyz", "/api/v1/island"} {
		if code, b := (&client{t: t, base: base}).do(http.MethodGet, p, ""); code != http.StatusOK {
			t.Fatalf("%s: %d %s", p, code, b)
		}
	}
	if code, b := (&client{t: t, base: base}).do(http.MethodGet, "/", ""); code != http.StatusOK ||
		!bytes.Contains(b, []byte("<title>")) {
		t.Fatalf("landing: %d", code)
	}
	c := login(t, base, name)
	var before stats
	c.must(http.MethodGet, "/api/v1/me", "", http.StatusOK, &before)
	var r struct{ Number string }
	c.must(http.MethodPost, "/api/v1/rooms", `{"max_players":4,"max_rounds":30}`, http.StatusCreated, &r)
	c.must(http.MethodPost, "/api/v1/rooms/"+r.Number+"/bots", "", http.StatusOK, nil)
	c.must(http.MethodPost, "/api/v1/rooms/"+r.Number+"/start", "", http.StatusOK, nil)
	if playHuman {
		c.play(r.Number, 15*time.Minute)
	} else {
		waitGone(t, c, r.Number, 2*time.Minute)
	}
	var after stats
	c.must(http.MethodGet, "/api/v1/me", "", http.StatusOK, &after)
	if after.Stats.GamesPlayed != before.Stats.GamesPlayed+1 ||
		after.Stats.Wins+after.Stats.Losses != before.Stats.Wins+before.Stats.Losses+1 {
		t.Fatalf("records before %+v after %+v", before.Stats, after.Stats)
	}
	t.Logf("room %s finished; %s: %+v", r.Number, name, after.Stats)
}

func waitGone(t *testing.T, c *client, number string, limit time.Duration) {
	t.Helper()
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if code, _ := c.do(http.MethodGet, "/api/v1/rooms/"+number, ""); code == http.StatusNotFound {
			return
		}
	}
	t.Fatalf("room %s still active after %s", number, limit)
}

func TestFullFlow(t *testing.T) {
	if base := strings.TrimRight(os.Getenv("CATAN_SMOKE_URL"), "/"); base != "" {
		fullFlow(t, base, fmt.Sprintf("smoke_%d", time.Now().Unix()%100000), true)
		return
	}
	p := newProc(t)
	p.start(fastEnv...)
	fullFlow(t, p.url, "ada", false)
}

// TestCrashRecovery: SIGKILL mid-game, then a restart on the same database resumes the identical game, which goes
// on and finishes with its records (the replay check spans both processes). ARCHITECTURE §7.
func TestCrashRecovery(t *testing.T) {
	p := newProc(t)
	p.start(slowHumans...)
	c := login(t, p.url, "ada")
	var r struct{ Number string }
	c.must(http.MethodPost, "/api/v1/rooms", `{"max_players":3,"max_rounds":20}`, http.StatusCreated, &r)
	c.must(http.MethodPost, "/api/v1/rooms/"+r.Number+"/start", "", http.StatusOK, nil)
	path := "/api/v1/rooms/" + r.Number + "/game"

	// Let the bots place until ada's own placement, which waits for her; then make one move as ada.
	var gs gameState
	var view game.View
	waitTurn := func() {
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			c.must(http.MethodGet, path, "", http.StatusOK, &gs)
			if err := json.Unmarshal(gs.View, &view); err != nil {
				t.Fatal(err)
			}
			if len(view.LegalActions) > 0 {
				return
			}
		}
		t.Fatal("ada's turn never came")
	}
	waitTurn()
	c.must(http.MethodPost, path+"/actions", fmt.Sprintf(`{"expected_version":%d,"action":%s}`, gs.Version,
		wireAction(t, bot.Decide(view, view.You))), http.StatusOK, nil)
	waitTurn()
	before := stripClock(t, gs.View)

	p.kill(syscall.SIGKILL)
	p.start(slowHumans...)
	c.must(http.MethodGet, path, "", http.StatusOK, &gs)
	if after := stripClock(t, gs.View); after != before {
		t.Fatalf("state changed across the crash:\nbefore %s\nafter  %s", before, after)
	}
	if code, _ := c.do(http.MethodGet, "/api/v1/rooms/current", ""); code != http.StatusOK {
		t.Fatal("ada lost her room across the crash")
	}

	// Restart once more with fast clocks: the resumed game plays on to its end and is recorded.
	p.kill(syscall.SIGTERM)
	p.start(fastEnv...)
	waitGone(t, c, r.Number, 2*time.Minute)
	var me stats
	c.must(http.MethodGet, "/api/v1/me", "", http.StatusOK, &me)
	if me.Stats.GamesPlayed != 1 {
		t.Fatalf("no records after a resumed game (replay check failed?): %+v\n%s", me.Stats, p.log)
	}
}

// stripClock removes the parts of a view that legitimately change on restart: the clocks restart fresh.
func stripClock(t *testing.T, view json.RawMessage) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(view, &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "timer")
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
