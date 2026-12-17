package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const wsTimeout = 10 * time.Second

// wsMsg is one server push.
type wsMsg struct {
	Type string          `json:"type"`
	Seq  int64           `json:"seq"`
	Data json.RawMessage `json:"data"`
}

// wsConn reads continuously (the server drops slow clients) and checks the protocol invariants of ARCHITECTURE §8
// and §6.3 on every message; any violation fails the test at cleanup:
//   - the message matches WsMessage and seq is the previous seq + 1;
//   - a game.state carries the complete view: pending_trade, timer and legal_actions are present (even when null
//     or empty), and version equals view.version;
//   - game.state versions never go back, and an applied action (non-empty events) is never delivered twice; a
//     same-version repeat is legal only without events (a room-level change such as a seat turning bot);
//   - hidden information (GAME-RULES §11): before game_over no other seat's hand, development cards or total VP,
//     and per-recipient event redaction of `stolen` and `dev_card_bought`.
type wsConn struct {
	t      *testing.T
	ws     *websocket.Conn
	cancel context.CancelFunc

	mu       sync.Mutex
	msgs     []wsMsg
	notify   chan struct{}
	closed   error // read error once the connection ended
	lastSeq  int64
	lastVer  int
	problems []string
}

func dialWS(token string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), wsTimeout)
	defer cancel()
	h := http.Header{}
	if token != "" {
		h.Set("Authorization", "Bearer "+token)
	}
	return websocket.Dial(ctx, wsURL(), &websocket.DialOptions{HTTPHeader: h})
}

// connectWS opens the user's socket; it is closed at test cleanup and protocol problems fail the test.
func (c *client) connectWS() *wsConn {
	c.t.Helper()
	ws, res, err := dialWS(c.token)
	if err != nil {
		status := 0
		if res != nil {
			status = res.StatusCode
		}
		c.t.Fatalf("ws dial (%s): %v (status %d)", c.name, err, status)
	}
	ws.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(context.Background())
	w := &wsConn{t: c.t, ws: ws, cancel: cancel, notify: make(chan struct{}, 1), lastVer: -1}
	go w.readLoop(ctx)
	c.t.Cleanup(func() {
		w.close()
		w.assertClean()
	})
	return w
}

func (w *wsConn) readLoop(ctx context.Context) {
	for {
		_, data, err := w.ws.Read(ctx)
		w.mu.Lock()
		if err != nil {
			w.closed = err
			w.mu.Unlock()
			w.wake()
			return
		}
		var m wsMsg
		if err := json.Unmarshal(data, &m); err != nil {
			w.problems = append(w.problems, fmt.Sprintf("undecodable message: %v", err))
		} else {
			w.check(m, data)
			w.msgs = append(w.msgs, m)
		}
		w.mu.Unlock()
		w.wake()
	}
}

// check runs under w.mu.
func (w *wsConn) check(m wsMsg, raw []byte) {
	if m.Seq != w.lastSeq+1 {
		w.problems = append(w.problems, fmt.Sprintf("seq %d after %d", m.Seq, w.lastSeq))
	}
	w.lastSeq = m.Seq
	var v any
	_ = json.Unmarshal(raw, &v)
	if err := validateSchema(w.t, "WsMessage", v); err != nil {
		w.problems = append(w.problems, fmt.Sprintf("%s violates WsMessage: %v", m.Type, err))
	}
	if m.Type == "game.state" {
		w.problems = append(w.problems, w.checkGameState(m.Data)...)
	}
}

// checkGameState runs under w.mu and returns the violations of one game.state.
func (w *wsConn) checkGameState(data json.RawMessage) []string {
	var out []string
	var raw struct {
		View map[string]json.RawMessage `json:"view"`
	}
	_ = json.Unmarshal(data, &raw)
	for _, key := range []string{"pending_trade", "timer", "legal_actions"} {
		if _, ok := raw.View[key]; !ok {
			out = append(out, fmt.Sprintf("game.state without %s", key))
		}
	}
	var gs gameState
	_ = json.Unmarshal(data, &gs)
	switch {
	case gs.Version != gs.View.Version:
		out = append(out, fmt.Sprintf("game.state version %d != view.version %d", gs.Version, gs.View.Version))
	case gs.Version < w.lastVer:
		out = append(out, fmt.Sprintf("game.state version %d after %d", gs.Version, w.lastVer))
	case gs.Version == w.lastVer && len(gs.Events) > 0:
		out = append(out, fmt.Sprintf("game.state v%d with events delivered twice", gs.Version))
	}
	w.lastVer = max(w.lastVer, gs.Version)
	return append(out, hiddenInfoProblems(gs)...)
}

// hiddenInfoProblems checks GAME-RULES §11 for the recipient gs.View.You.
func hiddenInfoProblems(gs gameState) []string {
	var out []string
	v := gs.View
	over := v.Phase == "game_over"
	for _, p := range v.Players {
		mine := p.Seat == v.You
		shown := p.Resources != nil || p.DevCards != nil || p.VP != nil
		if !mine && !over && shown {
			out = append(out, fmt.Sprintf("v%d: seat %d sees seat %d's hand, cards or VP", v.Version, v.You, p.Seat))
		}
		if (mine || over) && (p.Resources == nil || p.VP == nil) {
			out = append(out, fmt.Sprintf("v%d: seat %d's hand or VP missing for seat %d", v.Version, p.Seat, v.You))
		}
	}
	for _, e := range gs.Events {
		_, hasRes := e["resource"]
		_, hasCard := e["card"]
		switch e.typ() {
		case "stolen":
			if party := e.int("seat") == v.You || e.int("to_seat") == v.You; party != hasRes {
				out = append(out, fmt.Sprintf("v%d: stolen for seat %d: resource shown=%v", v.Version, v.You, hasRes))
			}
		case "dev_card_bought":
			if buyer := e.int("seat") == v.You; buyer != hasCard {
				out = append(out, fmt.Sprintf("v%d: dev_card_bought for seat %d: card shown=%v", v.Version, v.You,
					hasCard))
			}
		}
	}
	return out
}

func (w *wsConn) wake() {
	select {
	case w.notify <- struct{}{}:
	default:
	}
}

func (w *wsConn) close() {
	_ = w.ws.Close(websocket.StatusNormalClosure, "")
	w.cancel()
}

func (w *wsConn) assertClean() {
	w.t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.problems {
		w.t.Errorf("websocket protocol: %s", p)
	}
}

// snapshot returns a copy of all messages received so far.
func (w *wsConn) snapshot() []wsMsg {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]wsMsg(nil), w.msgs...)
}

// waitFor blocks until pred holds for some message at index >= from, returning that index.
func (w *wsConn) waitFor(from int, timeout time.Duration, pred func(wsMsg) bool) (int, wsMsg, error) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		w.mu.Lock()
		for i := from; i < len(w.msgs); i++ {
			if pred(w.msgs[i]) {
				m := w.msgs[i]
				w.mu.Unlock()
				return i, m, nil
			}
		}
		closed := w.closed
		w.mu.Unlock()
		if closed != nil {
			return 0, wsMsg{}, fmt.Errorf("connection closed: %w", closed)
		}
		select {
		case <-w.notify:
		case <-deadline.C:
			return 0, wsMsg{}, errors.New("timeout")
		}
	}
}

// must is waitFor that fails the test.
func (w *wsConn) must(from int, timeout time.Duration, what string, pred func(wsMsg) bool) (int, wsMsg) {
	w.t.Helper()
	i, m, err := w.waitFor(from, timeout, pred)
	if err != nil {
		w.t.Fatalf("ws: waiting for %s: %v", what, err)
	}
	return i, m
}

// waitClosed waits for the connection to end and returns the close status (-1 without a close frame).
func (w *wsConn) waitClosed(timeout time.Duration) (websocket.StatusCode, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		w.mu.Lock()
		err := w.closed
		w.mu.Unlock()
		if err != nil {
			return websocket.CloseStatus(err), nil
		}
		select {
		case <-w.notify:
		case <-time.After(50 * time.Millisecond):
		}
	}
	return -1, errors.New("connection still open")
}

func isType(typ string) func(wsMsg) bool { return func(m wsMsg) bool { return m.Type == typ } }

func roomOf(t *testing.T, m wsMsg) room {
	t.Helper()
	var r room
	if err := json.Unmarshal(m.Data, &r); err != nil {
		t.Fatalf("room.state: %v", err)
	}
	return r
}

func stateOf(t *testing.T, m wsMsg) gameState {
	t.Helper()
	var g gameState
	if err := json.Unmarshal(m.Data, &g); err != nil {
		t.Fatalf("game.state: %v", err)
	}
	return g
}

// roomClosed is the data of a room.closed push.
type roomClosed struct {
	Number string `json:"number"`
	Reason string `json:"reason"`
	Result *struct {
		WinnerSeat int    `json:"winner_seat"`
		Reason     string `json:"reason"`
	} `json:"result"`
}

func closedOf(t *testing.T, m wsMsg) roomClosed {
	t.Helper()
	var r roomClosed
	if err := json.Unmarshal(m.Data, &r); err != nil {
		t.Fatalf("room.closed: %v", err)
	}
	return r
}
