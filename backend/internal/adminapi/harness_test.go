package adminapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/superfive666/catan-island/backend/internal/admin"
	"github.com/superfive666/catan-island/backend/internal/auth"
	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/realtime"
	"github.com/superfive666/catan-island/backend/internal/room"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/store/storetest"
)

// devPassword is the harness's development admin password (test fixture, not a secret).
const devPassword = "harbour-test-password"

var (
	specOnce   sync.Once
	specRouter routers.Router
	specErr    error
)

// spec loads contracts/openapi.yaml once; every admin response in these tests is validated against it (A-58).
func spec(t *testing.T) routers.Router {
	t.Helper()
	specOnce.Do(func() {
		doc, err := openapi3.NewLoader().LoadFromFile("../../../contracts/openapi.yaml")
		if err != nil {
			specErr = err
			return
		}
		doc.Servers = openapi3.Servers{{URL: "/"}}
		specRouter, specErr = legacy.NewRouter(doc)
	})
	if specErr != nil {
		t.Fatalf("openapi.yaml: %v", specErr)
	}
	return specRouter
}

// fastTimers make bot-only games finish in about a second.
var fastTimers = config.Timers{Turn: 40 * time.Millisecond, Setup: 40 * time.Millisecond,
	Discard: 40 * time.Millisecond, Robber: 40 * time.Millisecond, Trade: 200 * time.Millisecond,
	TurnHardCap: 10 * time.Second, AnimGrace: 0, BotDelay: time.Millisecond, BotDeadline: 3 * time.Second}

type harness struct {
	t    *testing.T
	h    http.Handler
	srv  *httptest.Server
	st   *store.Store
	an   *store.Analytics
	m    *room.Manager
	auth *auth.Service
}

// newHarness wires the admin handler to a real store, analytics handle, room manager and hub. tune may adjust the
// config and the analytics handle before anything starts.
func newHarness(t *testing.T, tune func(*config.Config, *store.Analytics)) *harness {
	t.Helper()
	cfg := config.Config{Env: config.EnvDevelopment, DevLogin: true, HTTPAddr: ":0", Timers: fastTimers,
		LogLevel: "info", DBMaxConns: 10,
		Admin: config.Admin{Addr: "127.0.0.1:0", DevPassword: devPassword, SessionTTL: 8 * time.Hour,
			IdleTimeout: 30 * time.Minute, AllowedCIDRs: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"),
				netip.MustParsePrefix("::1/128")}}}
	o := storetest.Options(t)
	st := storetest.OpenWith(t, o)
	an, err := store.OpenAnalytics(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = an.Close() })
	if tune != nil {
		tune(&cfg, an)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := realtime.NewHub(log)
	m := room.NewManager(st, hub, room.Options{Timers: cfg.Timers}, log)
	svc := admin.NewService(admin.Deps{Config: cfg, Store: st, Analytics: an, Rooms: m, Hub: hub, Log: log})
	h := NewHandler(Deps{Config: cfg, Service: svc, Log: log})
	hs := &harness{t: t, h: h, srv: httptest.NewServer(h), st: st, an: an, m: m,
		auth: auth.NewService(st, auth.NewGoogleVerifier(context.Background(), "https://accounts.google.com", nil),
			time.Hour, true)}
	t.Cleanup(func() {
		hs.srv.Close()
		m.Shutdown()
		_ = hub.Shutdown(context.Background())
	})
	return hs
}

type reqOpt func(*http.Request)

func header(k, v string) reqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }

// do sends a request to the live test server and validates the response against the contract.
func (h *harness) do(method, path, token, body string, opts ...reqOpt) (int, []byte, http.Header) {
	h.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, h.srv.URL+path, rd)
	if err != nil {
		h.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	res, err := h.srv.Client().Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	h.validate(req, res, raw)
	return res.StatusCode, raw, res.Header
}

func (h *harness) validate(req *http.Request, res *http.Response, raw []byte) {
	h.t.Helper()
	// Route on path and query only: the legacy router does not match the test server's absolute URL against the
	// spec's "/" server and would silently skip validation.
	local := req.Clone(context.Background())
	local.URL = &url.URL{Path: req.URL.Path, RawQuery: req.URL.RawQuery}
	local.Host = ""
	route, params, err := spec(h.t).FindRoute(local)
	if err != nil {
		if strings.HasPrefix(req.URL.Path, "/api/admin/v1/") && res.StatusCode != http.StatusNotFound {
			h.t.Errorf("%s %s -> %d is not a contract route: %v", req.Method, req.URL.Path, res.StatusCode, err)
		}
		return
	}
	in := &openapi3filter.RequestValidationInput{Request: local, PathParams: params, Route: route,
		Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
	out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: res.StatusCode,
		Header: res.Header, Body: io.NopCloser(bytes.NewReader(raw))}
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		h.t.Errorf("%s %s -> %d violates the contract: %v\n%s", req.Method, req.URL.Path, res.StatusCode, err, raw)
	}
}

// expect checks the status and, for errors, the contract code; status 0 means any 2xx.
func (h *harness) expect(method, path, token, body string, status int, code string, opts ...reqOpt) []byte {
	h.t.Helper()
	got, raw, _ := h.do(method, path, token, body, opts...)
	if status == 0 {
		if got/100 != 2 {
			h.t.Fatalf("%s %s: %d %s", method, path, got, raw)
		}
		return raw
	}
	if got != status || (code != "" && errorCode(h.t, raw) != code) {
		h.t.Fatalf("%s %s: %d %s, want %d %s", method, path, got, raw, status, code)
	}
	return raw
}

// login opens an admin session and returns its token.
func (h *harness) login() string {
	h.t.Helper()
	raw := h.expect(http.MethodPost, "/api/admin/v1/session", "", `{"password":"`+devPassword+`"}`, http.StatusOK, "")
	var s struct{ Token string }
	mustJSON(h.t, raw, &s)
	if len(s.Token) != 43 {
		h.t.Fatalf("token length %d", len(s.Token))
	}
	return s.Token
}

// player signs a player in through the public auth service.
func (h *harness) player(name string) (store.User, string) {
	h.t.Helper()
	s, err := h.auth.LoginDev(context.Background(), name)
	if err != nil {
		h.t.Fatal(err)
	}
	return s.User, s.Token
}

// finishedGame plays a bot game to its end (the owner leaves right after the start) and returns the room number.
func (h *harness) finishedGame(owner store.User) string {
	h.t.Helper()
	ctx := context.Background()
	r, err := h.m.Create(ctx, owner, room.CreateParams{MaxPlayers: 3, MaxRounds: 20})
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.m.Start(ctx, owner.ID, r.Number, room.StartParams{}); err != nil {
		h.t.Fatal(err)
	}
	return r.Number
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
