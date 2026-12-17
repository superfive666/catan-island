package realtime

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestHelloThenReplace(t *testing.T) {
	hub := NewHub(slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = hub.Serve(w, r, 7)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	first := dialHello(ctx, t, srv.URL)
	second := dialHello(ctx, t, srv.URL)
	defer func() { _ = second.CloseNow() }()
	// The first connection is closed by the hub once the second one attaches.
	if _, _, err := first.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Fatalf("first connection: %v", err)
	}
	if n := hub.Count(); n != 1 {
		t.Fatalf("%d live connections, want 1", n)
	}
	closed := make(chan error, 1)
	go func() { _, _, err := second.Read(ctx); closed <- err }() // a live client is always reading
	hub.Shutdown()
	if err := <-closed; websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Fatalf("after shutdown: %v", err)
	}
}

func dialHello(ctx context.Context, t *testing.T, url string) *websocket.Conn {
	t.Helper()
	ws, resp, err := websocket.Dial(ctx, "ws"+url[len("http"):], nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Body != nil { // nil after a successful upgrade
		_ = resp.Body.Close()
	}
	_, b, err := ws.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Type string `json:"type"`
		Seq  int    `json:"seq"`
		Data hello  `json:"data"`
	}
	if err := json.Unmarshal(b, &env); err != nil || env.Type != "hello" || env.Seq != 1 || env.Data.UserID != 7 {
		t.Fatalf("hello = %s (%v)", b, err)
	}
	return ws
}
