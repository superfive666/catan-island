// Package realtime is the push-only WebSocket hub (docs/ARCHITECTURE.md §8): one connection per user, server →
// client envelopes {type, seq, data} with seq increasing per connection. Clients never choose what they receive;
// the room manager decides which users get which messages, from the caller's active room.
package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Protocol limits (ARCHITECTURE §8, SECURITY.md §3).
const (
	readLimit    = 512
	sendBuffer   = 64
	pingInterval = 30 * time.Second
	pingTimeout  = 10 * time.Second
	writeTimeout = 10 * time.Second
)

// MsgHello is the first message of every connection.
const MsgHello = "hello"

// Hello is the data of a hello message (contracts WsHello).
type Hello struct {
	UserID     int64     `json:"user_id"`
	ServerTime time.Time `json:"server_time"`
}

// Hub tracks live connections by user id.
//
// OnConnect runs synchronously for every new connection, which has nothing queued but hello until attach
// registers it (replacing the user's older connection). OnConnect calls attach at the point from which the
// connection must see every push: the room manager does so on the room actor right before queueing room.state and
// game.state, so no live update can precede or repeat that snapshot (connect order hello → room.state →
// game.state). If OnConnect returns without calling attach, the hub attaches the connection itself. OnDisconnect
// must not block.
type Hub struct {
	OnConnect    func(userID int64, attach func())
	OnDisconnect func(userID int64)
	log          *slog.Logger

	mu      sync.Mutex
	conns   map[int64]*conn
	closing bool           // set by Shutdown: new connections are refused
	active  sync.WaitGroup // running Serve calls
}

type conn struct {
	user   int64
	ws     *websocket.Conn
	out    chan outMsg
	cancel context.CancelFunc
}

type outMsg struct {
	typ  string
	data json.RawMessage
}

type envelope struct {
	Type string          `json:"type"`
	Seq  int64           `json:"seq"`
	Data json.RawMessage `json:"data"`
}

// NewHub returns an empty hub.
func NewHub(log *slog.Logger) *Hub {
	return &Hub{log: log, conns: map[int64]*conn{}, OnConnect: func(_ int64, attach func()) { attach() },
		OnDisconnect: func(int64) {}}
}

// Connected reports whether the user has a live connection.
func (h *Hub) Connected(userID int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.conns[userID]
	return ok
}

// Send queues a message for the user if connected. It never blocks: a client too slow to drain its buffer is
// disconnected and resynchronizes from the complete snapshot on reconnect (ARCHITECTURE §6.3).
func (h *Hub) Send(userID int64, msgType string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		h.log.Error("ws marshal", "type", msgType, "err", err)
		return
	}
	h.mu.Lock()
	c := h.conns[userID]
	h.mu.Unlock()
	if c == nil {
		return
	}
	select {
	case c.out <- outMsg{typ: msgType, data: raw}:
	default:
		h.log.Warn("ws client too slow, closing", "user", userID)
		c.cancel()
	}
}

// Serve upgrades a request already authenticated as userID and runs the connection until it closes. A newer
// connection of the same user replaces this one.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, userID int64) {
	h.mu.Lock()
	if h.closing {
		h.mu.Unlock()
		w.Header().Set("Retry-After", "5")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"code":"unavailable","message":"server restarting"}}`))
		return
	}
	h.active.Add(1)
	h.mu.Unlock()
	defer h.active.Done()
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept already wrote the HTTP error
	}
	ws.SetReadLimit(readLimit)
	ctx, cancel := context.WithCancel(context.Background())
	c := &conn{user: userID, ws: ws, out: make(chan outMsg, sendBuffer), cancel: cancel}
	hello, _ := json.Marshal(Hello{UserID: userID, ServerTime: time.Now().UTC()})
	c.out <- outMsg{typ: MsgHello, data: hello} // queued before registration, so hello is always seq 1

	attach := sync.OnceValue(func() bool { return h.attach(c) })
	h.OnConnect(userID, func() { attach() })
	if !attach() { // Shutdown began while this upgrade was in flight
		cancel()
		_ = ws.Close(websocket.StatusGoingAway, "server restarting")
		return
	}

	go h.readLoop(c) //nolint:gosec // G118: the read must outlive ctx to finish the close handshake (readLoop)
	go h.pingLoop(ctx, c)
	h.writeLoop(ctx, c)

	h.mu.Lock()
	replaced := h.conns[userID] != c
	if !replaced {
		delete(h.conns, userID)
	}
	h.mu.Unlock()
	if !replaced {
		h.OnDisconnect(userID)
	}
}

// attach registers c as its user's connection and cancels the one it replaces; false once Shutdown has begun.
func (h *Hub) attach(c *conn) bool {
	h.mu.Lock()
	if h.closing {
		h.mu.Unlock()
		return false
	}
	old := h.conns[c.user]
	h.conns[c.user] = c
	h.mu.Unlock()
	if old != nil {
		old.cancel()
	}
	return true
}

// writeLoop delivers queued messages until ctx is cancelled (replacement, logout, slow client, shutdown), then
// closes with 1001 Going Away. Writes use their own timeout rather than ctx: cancelling a write mid-frame would drop
// TCP without a close frame.
func (h *Hub) writeLoop(ctx context.Context, c *conn) {
	defer c.cancel()
	var seq int64
	for {
		select {
		case <-ctx.Done():
			_ = c.ws.Close(websocket.StatusGoingAway, "")
			return
		case m := <-c.out:
			if ctx.Err() != nil { // select picks randomly among ready cases
				_ = c.ws.Close(websocket.StatusGoingAway, "")
				return
			}
			seq++
			raw, err := json.Marshal(envelope{Type: m.typ, Seq: seq, Data: m.data})
			if err != nil {
				h.log.Error("ws marshal envelope", "user", c.user, "err", err)
				_ = c.ws.Close(websocket.StatusInternalError, "")
				return
			}
			wctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
			err = c.ws.Write(wctx, websocket.MessageText, raw)
			cancel()
			if err != nil {
				_ = c.ws.CloseNow() // the frame may be half-written: no close handshake possible
				return
			}
		}
	}
}

// readLoop keeps control frames (pong, close) flowing. Clients send nothing, so any data frame, or one past the
// 512-byte read limit, closes the socket. It reads without the connection context because cancelling a read drops
// TCP, which would cut writeLoop's close handshake short.
func (h *Hub) readLoop(c *conn) {
	defer c.cancel()
	if _, _, err := c.ws.Read(context.Background()); err == nil {
		_ = c.ws.Close(websocket.StatusPolicyViolation, "client messages are not accepted")
	} else if !errors.Is(err, context.Canceled) {
		h.log.Debug("ws read ended", "user", c.user, "err", err)
	}
}

func (h *Hub) pingLoop(ctx context.Context, c *conn) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, pingTimeout)
			err := c.ws.Ping(pctx)
			cancel()
			if err != nil {
				c.cancel()
				return
			}
		}
	}
}

// Disconnect closes the user's connection, if any (after logout).
func (h *Hub) Disconnect(userID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.conns[userID]; c != nil {
		c.cancel()
	}
}

// Count returns the number of live connections.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

// Shutdown refuses new connections, closes every live one with 1001 Going Away (clients reconnect with backoff)
// and waits for their handlers until ctx ends. http.Server.Shutdown does not track hijacked connections, so this is
// what drains them.
func (h *Hub) Shutdown(ctx context.Context) error {
	h.mu.Lock()
	h.closing = true
	n := len(h.conns)
	for _, c := range h.conns {
		c.cancel()
	}
	h.mu.Unlock()
	done := make(chan struct{})
	go func() {
		h.active.Wait()
		close(done)
	}()
	select {
	case <-done:
		h.log.Info("websocket hub closed", "connections", n)
		return nil
	case <-ctx.Done():
		return fmt.Errorf("websocket drain: %w", ctx.Err())
	}
}
