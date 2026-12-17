package realtime

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type frame struct {
	Type string          `json:"type"`
	Seq  int             `json:"seq"`
	Data json.RawMessage `json:"data"`
}

func newServer(t *testing.T, hub *Hub, user int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.Serve(w, r, user)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func dial(ctx context.Context, t *testing.T, url string) *websocket.Conn {
	t.Helper()
	ws, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
	return ws
}

func read(ctx context.Context, t *testing.T, ws *websocket.Conn) frame {
	t.Helper()
	_, b, err := ws.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var f frame
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func testHub() *Hub { return NewHub(slog.New(slog.NewTextHandler(io.Discard, nil))) }

// TestConnectOrder: hello is seq 1, then whatever OnConnect queues after attach, in order, before later pushes.
func TestConnectOrder(t *testing.T) {
	hub := testHub()
	hub.OnConnect = func(user int64, attach func()) {
		attach()
		hub.Send(user, "room.state", map[string]string{"number": "123456"})
		hub.Send(user, "game.state", map[string]int{"version": 3})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws := dial(ctx, t, newServer(t, hub, 7).URL)
	defer func() { _ = ws.CloseNow() }()
	for i, want := range []string{"hello", "room.state", "game.state"} {
		f := read(ctx, t, ws)
		if f.Type != want || f.Seq != i+1 {
			t.Fatalf("message %d: %s seq %d, want %s seq %d", i, f.Type, f.Seq, want, i+1)
		}
		if want == "hello" && !strings.Contains(string(f.Data), `"user_id":7`) {
			t.Fatalf("hello %s", f.Data)
		}
	}
	hub.Send(7, "room.state", map[string]string{})
	if f := read(ctx, t, ws); f.Seq != 4 {
		t.Fatalf("live push seq %d", f.Seq)
	}
}

func TestReplaceAndShutdown(t *testing.T) {
	hub := testHub()
	disconnected := make(chan int64, 4)
	hub.OnDisconnect = func(u int64) { disconnected <- u }
	srv := newServer(t, hub, 7)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	first := dial(ctx, t, srv.URL)
	read(ctx, t, first)
	second := dial(ctx, t, srv.URL)
	read(ctx, t, second)
	if _, _, err := first.Read(ctx); websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Fatalf("replaced connection: %v", err)
	}
	if !hub.Connected(7) || hub.Count() != 1 {
		t.Fatalf("connected %v count %d", hub.Connected(7), hub.Count())
	}
	select {
	case u := <-disconnected:
		t.Fatalf("replacement reported a disconnect of %d", u)
	default:
	}
	closed := make(chan error, 1)
	go func() { _, _, err := second.Read(ctx); closed <- err }()
	if err := hub.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-closed; websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Fatalf("after shutdown: %v", err)
	}
	if <-disconnected != 7 {
		t.Fatal("no disconnect callback")
	}
	res, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("upgrade during shutdown: %d", res.StatusCode)
	}
}

// TestClientMessagesClose: the protocol is push-only; any client message (or one past the read limit) ends it.
func TestClientMessagesClose(t *testing.T) {
	hub := testHub()
	srv := newServer(t, hub, 9)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, msg := range []string{"hi", strings.Repeat("x", 600)} {
		ws := dial(ctx, t, srv.URL)
		read(ctx, t, ws)
		_ = ws.Write(ctx, websocket.MessageText, []byte(msg))
		if _, _, err := ws.Read(ctx); err == nil {
			t.Fatalf("connection survived a %d-byte client message", len(msg))
		}
		_ = ws.CloseNow()
	}
}

func TestSendToNobodyIsNoop(t *testing.T) {
	hub := testHub()
	hub.Send(1, "room.state", map[string]int{})
	hub.Disconnect(1)
	if hub.Connected(1) {
		t.Fatal("phantom connection")
	}
}
