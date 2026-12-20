package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/superfive666/catan-island/backend/internal/auth"
	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/realtime"
	"github.com/superfive666/catan-island/backend/internal/room"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/store/storetest"
)

var (
	specOnce   sync.Once
	specDoc    *openapi3.T
	specRouter routers.Router
	specErr    error
)

// spec loads contracts/openapi.yaml once; every response in these tests is validated against it.
func spec(t *testing.T) (*openapi3.T, routers.Router) {
	t.Helper()
	specOnce.Do(func() {
		specDoc, specErr = openapi3.NewLoader().LoadFromFile("../../../contracts/openapi.yaml")
		if specErr != nil {
			return
		}
		specDoc.Servers = openapi3.Servers{{URL: "/"}} // any host
		specRouter, specErr = legacy.NewRouter(specDoc)
	})
	if specErr != nil {
		t.Fatalf("openapi.yaml: %v", specErr)
	}
	return specDoc, specRouter
}

// TestHarnessRoutesEveryPublicOperation guards validate(): every /api/v1 operation of the contract must resolve from
// a test-server URL, or its responses would silently go unvalidated (they did, until routing used path+query only).
func TestHarnessRoutesEveryPublicOperation(t *testing.T) {
	doc, router := spec(t)
	n := 0
	for path, item := range doc.Paths.Map() {
		if !strings.HasPrefix(path, "/api/v1/") {
			continue
		}
		concrete := strings.NewReplacer("{number}", "123456", "{seat}", "1").Replace(path)
		for method := range item.Operations() {
			req := httptest.NewRequest(method, "http://127.0.0.1:41234"+concrete, nil)
			local := req.Clone(context.Background())
			local.URL = &url.URL{Path: req.URL.Path}
			local.Host = ""
			if _, _, err := router.FindRoute(local); err != nil {
				t.Errorf("%s %s: %v", method, path, err)
			}
			n++
		}
	}
	if n < 15 {
		t.Fatalf("only %d public operations found in the contract", n)
	}
}

// fastTimers make whole games take about a second of wall clock: humans who never act are played by the clocks.
var fastTimers = config.Timers{Turn: 40 * time.Millisecond, Setup: 40 * time.Millisecond,
	Discard: 40 * time.Millisecond, Robber: 40 * time.Millisecond, Trade: 200 * time.Millisecond,
	TurnHardCap: 10 * time.Second, AnimGrace: 0, BotDelay: time.Millisecond, BotDeadline: 3 * time.Second}

type api struct {
	t   *testing.T
	srv *httptest.Server
	st  *store.Store
	m   *room.Manager
	hub *realtime.Hub
}

func newAPI(t *testing.T, mutate func(*config.Config)) *api {
	t.Helper()
	cfg := config.Config{Env: config.EnvDevelopment, DevLogin: true, Timers: fastTimers}
	if mutate != nil {
		mutate(&cfg)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st := storetest.Open(t)
	hub := realtime.NewHub(log)
	m := room.NewManager(st, hub, room.Options{Timers: cfg.Timers}, log)
	hub.OnConnect, hub.OnDisconnect = m.UserConnected, m.UserDisconnected
	authSvc := auth.NewService(st, auth.NewGoogleVerifier(context.Background(), "https://accounts.google.com",
		cfg.OIDCClientIDs), time.Hour, cfg.DevLogin)
	h := NewHandler(Deps{Config: cfg, Auth: authSvc, Rooms: m, Hub: hub, Log: log,
		Ready: func(ctx context.Context) error { return st.Ping(ctx) }})
	a := &api{t: t, srv: httptest.NewServer(h), st: st, m: m, hub: hub}
	t.Cleanup(func() {
		_ = hub.Shutdown(context.Background())
		a.srv.Close()
		m.Shutdown()
	})
	return a
}

// do sends a request and validates the response against the contract when the route is in openapi.yaml.
func (a *api) do(method, path, token, body string) (int, []byte, http.Header) {
	a.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, a.srv.URL+path, rd)
	if err != nil {
		a.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := a.srv.Client().Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	a.validate(req, res, raw)
	return res.StatusCode, raw, res.Header
}

func (a *api) validate(req *http.Request, res *http.Response, raw []byte) {
	a.t.Helper()
	_, router := spec(a.t)
	// Route on path and query only: the legacy router does not match the test server's absolute URL against the
	// spec's "/" server, and every response used to fall through to "not a contract route" unvalidated.
	local := req.Clone(context.Background())
	local.URL = &url.URL{Path: req.URL.Path, RawQuery: req.URL.RawQuery}
	local.Host = ""
	route, params, err := router.FindRoute(local)
	if err != nil {
		if strings.HasPrefix(req.URL.Path, "/api/v1/") && res.StatusCode != http.StatusNotFound {
			a.t.Errorf("%s %s -> %d is not a contract route: %v", req.Method, req.URL.Path, res.StatusCode, err)
		}
		return // unknown paths and the landing page are not contract routes
	}
	in := &openapi3filter.RequestValidationInput{Request: local, PathParams: params, Route: route,
		Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
	out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: res.StatusCode,
		Header: res.Header, Body: io.NopCloser(bytes.NewReader(raw))}
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		a.t.Errorf("%s %s -> %d violates the contract: %v\n%s", req.Method, req.URL.Path, res.StatusCode, err, raw)
	}
}

// login returns a dev session token.
func (a *api) login(name string) string {
	a.t.Helper()
	code, body, _ := a.do(http.MethodPost, "/api/v1/auth/dev", "", `{"username":"`+name+`"}`)
	if code != http.StatusOK {
		a.t.Fatalf("dev login %s: %d %s", name, code, body)
	}
	var s struct{ Token string }
	mustJSON(a.t, body, &s)
	return s.Token
}

func (a *api) userID(token string) int64 {
	a.t.Helper()
	_, body, _ := a.do(http.MethodGet, "/api/v1/me", token, "")
	var u struct{ ID int64 }
	mustJSON(a.t, body, &u)
	return u.ID
}

func mustJSON(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("decode %s: %v", b, err)
	}
}

func errorCode(t *testing.T, b []byte) string {
	t.Helper()
	var e struct {
		Error struct{ Code string } `json:"error"`
	}
	mustJSON(t, b, &e)
	return e.Error.Code
}

// expect checks a status and, for errors, the contract code.
func (a *api) expect(method, path, token, body string, status int, code string) []byte {
	a.t.Helper()
	got, raw, _ := a.do(method, path, token, body)
	if status == 0 { // any 2xx
		if got/100 != 2 {
			a.t.Fatalf("%s %s: %d %s", method, path, got, raw)
		}
		return raw
	}
	if got != status || (code != "" && errorCode(a.t, raw) != code) {
		a.t.Fatalf("%s %s: %d %s, want %d %s", method, path, got, raw, status, code)
	}
	return raw
}

// wsMsg is one WebSocket envelope.
type wsMsg struct {
	Type string          `json:"type"`
	Seq  int             `json:"seq"`
	Data json.RawMessage `json:"data"`
}

// dialWS opens the caller's socket.
func (a *api) dialWS(ctx context.Context, token string) *websocket.Conn {
	a.t.Helper()
	ws, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(a.srv.URL, "http")+"/api/v1/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}})
	if err != nil {
		a.t.Fatal(err)
	}
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
	return ws
}

// readWS reads one envelope and validates it against the contract's WsMessage.
func (a *api) readWS(ctx context.Context, ws *websocket.Conn) wsMsg {
	a.t.Helper()
	_, raw, err := ws.Read(ctx)
	if err != nil {
		a.t.Fatal(err)
	}
	var m wsMsg
	mustJSON(a.t, raw, &m)
	doc, _ := spec(a.t)
	var v any
	mustJSON(a.t, raw, &v)
	if err := doc.Components.Schemas["WsMessage"].Value.VisitJSON(v); err != nil {
		a.t.Fatalf("ws message violates WsMessage: %v\n%s", err, raw)
	}
	return m
}
