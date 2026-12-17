// Package realtime is the push-only WebSocket hub (docs/ARCHITECTURE.md §8): one connection per user, server →
// client envelopes {type, seq, data} with seq increasing per connection. Clients never choose what they receive;
// the room manager decides which users get which messages.
//
// This scaffold accepts a connection for an already authenticated user, sends hello and keeps the socket until it
// closes or is replaced; pushes from rooms are added by wp/backend.
package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Protocol limits.
const (
	readLimit    = 512
	writeTimeout = 10 * time.Second
)

// ErrClosing is returned by Serve once Shutdown has begun.
var ErrClosing = errors.New("realtime hub shutting down")

// Envelope is one server → client message.
type Envelope struct {
	Type string `json:"type"`
	Seq  int    `json:"seq"`
	Data any    `json:"data"`
}

type hello struct {
	UserID     int64     `json:"user_id"`
	ServerTime time.Time `json:"server_time"`
}

// Hub tracks live connections by user id.
type Hub struct {
	log *slog.Logger

	mu      sync.Mutex
	conns   map[int64]*websocket.Conn
	closing bool
}

// NewHub returns an empty hub.
func NewHub(log *slog.Logger) *Hub {
	return &Hub{log: log, conns: map[int64]*websocket.Conn{}}
}

// Serve upgrades the request for userID, who must already be authenticated by the caller, and blocks until the
// connection ends. A newer connection of the same user replaces this one.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, userID int64) error {
	h.mu.Lock()
	closing := h.closing
	h.mu.Unlock()
	if closing {
		w.Header().Set("Retry-After", "5")
		http.Error(w, "shutting down", http.StatusServiceUnavailable)
		return ErrClosing
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return err
	}
	ws.SetReadLimit(readLimit)
	h.attach(userID, ws)
	defer h.detach(userID, ws)
	if err := write(r.Context(), ws, Envelope{Type: "hello", Seq: 1,
		Data: hello{UserID: userID, ServerTime: time.Now().UTC()}}); err != nil {
		return err
	}
	// Clients send nothing; any message (or a read past the limit) ends the connection.
	_, _, err = ws.Read(r.Context())
	_ = ws.Close(websocket.StatusPolicyViolation, "client messages are not accepted")
	return err
}

func (h *Hub) attach(userID int64, ws *websocket.Conn) {
	h.mu.Lock()
	old := h.conns[userID]
	h.conns[userID] = ws
	h.mu.Unlock()
	if old != nil {
		// Asynchronous: Close waits for the peer's close frame, and the new connection must not wait on the old one.
		go func() { _ = old.Close(websocket.StatusNormalClosure, "replaced by a newer connection") }()
	}
}

func (h *Hub) detach(userID int64, ws *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[userID] == ws {
		delete(h.conns, userID)
	}
}

func write(ctx context.Context, ws *websocket.Conn, e Envelope) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return ws.Write(ctx, websocket.MessageText, b)
}

// Count returns the number of live connections.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

// Shutdown refuses new connections and closes live ones with 1001 Going Away so clients reconnect elsewhere.
func (h *Hub) Shutdown() {
	h.mu.Lock()
	h.closing = true
	conns := h.conns
	h.conns = map[int64]*websocket.Conn{}
	h.mu.Unlock()
	// In parallel: each Close waits for its peer's close frame, so slow peers must not add up.
	var wg sync.WaitGroup
	for _, ws := range conns {
		wg.Go(func() { _ = ws.Close(websocket.StatusGoingAway, "server shutting down") })
	}
	wg.Wait()
	h.log.Info("websocket hub closed", "connections", len(conns))
}
