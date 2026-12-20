package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

// runID keeps usernames unique across runs against a persistent database.
var runID = func() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}()

// username builds a dev-login name (^[a-z0-9_]{3,20}$) unique to this run.
func username(t *testing.T, short string) string {
	t.Helper()
	name := strings.ToLower(short) + "_" + runID
	if len(name) > 20 {
		t.Fatalf("username %q too long", name)
	}
	return name
}

// ---- contract validation ----

var (
	specOnce   sync.Once
	spec       *openapi3.T
	specRouter routers.Router
	specErr    error
)

// loadSpec loads contracts/openapi.yaml once.
func loadSpec(t *testing.T) (*openapi3.T, routers.Router) {
	t.Helper()
	specOnce.Do(func() {
		spec, specErr = openapi3.NewLoader().LoadFromFile("../contracts/openapi.yaml")
		if specErr != nil {
			return
		}
		spec.Servers = openapi3.Servers{{URL: "/"}} // match any host:port
		specRouter, specErr = gorillamux.NewRouter(spec)
	})
	if specErr != nil {
		t.Fatalf("load openapi spec: %v", specErr)
	}
	return spec, specRouter
}

func validateResponse(t *testing.T, req *http.Request, status int, header http.Header, body []byte) {
	t.Helper()
	_, router := loadSpec(t)
	route, params, err := router.FindRoute(req)
	if err != nil {
		t.Errorf("%s %s: no route in openapi.yaml: %v", req.Method, req.URL.Path, err)
		return
	}
	in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route,
		Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
	out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: status, Header: header,
		Options: &openapi3filter.Options{IncludeResponseStatus: true}}
	out.SetBodyBytes(body)
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		t.Errorf("%s %s -> %d violates openapi.yaml: %v\nbody: %s", req.Method, req.URL.Path, status, err,
			truncate(body))
	}
}

// validateSchema checks a decoded JSON value against components.schemas[name] and returns the violation.
func validateSchema(t *testing.T, name string, v any) error {
	t.Helper()
	s, _ := loadSpec(t)
	ref, ok := s.Components.Schemas[name]
	if !ok {
		t.Fatalf("no schema %q", name)
	}
	return ref.Value.VisitJSON(v)
}

// invalidExamples returns contracts/examples/invalid/<prefix>.*.json by file name.
func invalidExamples(t *testing.T, prefix string) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "contracts", "examples", "invalid", prefix+".*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no invalid %s examples (%v)", prefix, err)
	}
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(f)] = string(b)
	}
	return out
}

func truncate(b []byte) string {
	if len(b) > 512 {
		return string(b[:512]) + "…"
	}
	return string(b)
}

// ---- REST ----

// resp is a raw API response.
type resp struct {
	status int
	header http.Header
	body   []byte
}

// errCode returns error.code of an error body ("" if none).
func (r resp) errCode() string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.body, &e)
	return e.Error.Code
}

func (r resp) decode(t *testing.T, out any) {
	t.Helper()
	if err := json.Unmarshal(r.body, out); err != nil {
		t.Fatalf("decode %T: %v\nbody: %s", out, err, truncate(r.body))
	}
}

// reqOpts tunes do. Unless raw is set the response is validated against the contract.
type reqOpts struct {
	token  string
	xff    string
	raw    bool              // skip contract validation (deliberately malformed paths, non-API routes)
	base   string            // target base URL; empty = the public listener (tgt.url)
	header map[string]string // extra request headers (e.g. Origin)
}

// do sends a request. body may be nil, a string (sent raw) or any JSON-marshalable value.
func do(t *testing.T, method, path string, body any, o reqOpts) resp {
	t.Helper()
	var rawBody []byte
	switch b := body.(type) {
	case nil:
	case string:
		rawBody = []byte(b)
	default:
		var err error
		if rawBody, err = json.Marshal(b); err != nil {
			t.Fatal(err)
		}
	}
	var rd io.Reader
	if rawBody != nil {
		rd = bytes.NewReader(rawBody)
	}
	base := o.base
	if base == "" {
		base = tgt.url
	}
	req, err := http.NewRequest(method, base+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if rawBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if o.token != "" {
		req.Header.Set("Authorization", "Bearer "+o.token)
	}
	if o.xff != "" {
		req.Header.Set("X-Forwarded-For", o.xff)
	}
	for k, v := range o.header {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s: read body: %v", method, path, err)
	}
	if !o.raw {
		vreq, _ := http.NewRequest(method, "http://e2e"+path, nil)
		validateResponse(t, vreq, res.StatusCode, res.Header, data)
	}
	return resp{status: res.StatusCode, header: res.Header, body: data}
}

func expectStatus(t *testing.T, r resp, status int, code string) {
	t.Helper()
	if r.status != status || (code != "" && r.errCode() != code) {
		t.Fatalf("got %d %q, want %d %q; body: %s", r.status, r.errCode(), status, code, truncate(r.body))
	}
}

// ---- API models (only the fields the suite reads) ----

type stats struct {
	GamesPlayed int `json:"games_played"`
	Wins        int `json:"wins"`
	Losses      int `json:"losses"`
}

type user struct {
	ID       int64  `json:"id"`
	Nickname string `json:"nickname"`
	Stats    stats  `json:"stats"`
}

type seat struct {
	Seat      int    `json:"seat"`
	Kind      string `json:"kind"`
	UserID    int64  `json:"user_id"`
	Nickname  string `json:"nickname"`
	Connected bool   `json:"connected"`
}

type room struct {
	Number      string `json:"number"`
	Status      string `json:"status"`
	OwnerID     int64  `json:"owner_id"`
	HasPassword bool   `json:"has_password"`
	MaxPlayers  int    `json:"max_players"`
	MaxRounds   int    `json:"max_rounds"`
	TurnSeconds int    `json:"turn_seconds"`
	Seats       []seat `json:"seats"`
}

// seatOf returns the user's seat in a room, or -1.
func (r room) seatOf(userID int64) int {
	for _, s := range r.Seats {
		if s.UserID == userID {
			return s.Seat
		}
	}
	return -1
}

// resources is a hand or a trade side keyed by resource name.
type resources map[string]int

// resourceOrder is the contract's canonical order.
var resourceOrder = []string{"brick", "lumber", "wool", "grain", "ore"}

func (r resources) total() int {
	n := 0
	for _, c := range r {
		n += c
	}
	return n
}

type legalAction struct {
	Type          string `json:"type"`
	Vertices      []int  `json:"vertices"`
	Edges         []int  `json:"edges"`
	RobberTargets []struct {
		Hex     int   `json:"hex"`
		Victims []int `json:"victims"`
	} `json:"robber_targets"`
	Seats        []int          `json:"seats"`
	DiscardCount int            `json:"discard_count"`
	TradeRates   map[string]int `json:"trade_rates"`
}

type devCard struct {
	Card           string `json:"card"`
	BoughtThisTurn bool   `json:"bought_this_turn"`
}

type playerView struct {
	Seat          int       `json:"seat"`
	Name          string    `json:"name"`
	Kind          string    `json:"kind"`
	AutoPlayed    bool      `json:"auto_played"`
	ResourceCount int       `json:"resource_count"`
	Resources     resources `json:"resources"`
	DevCardCount  int       `json:"dev_card_count"`
	DevCards      []devCard `json:"dev_cards"`
	KnightsPlayed int       `json:"knights_played"`
	PublicVP      int       `json:"public_vp"`
	VP            *int      `json:"vp"`
}

type tradeResponse struct {
	Seat     int       `json:"seat"`
	Response string    `json:"response"`
	Give     resources `json:"give"`
	Get      resources `json:"get"`
}

type pendingTrade struct {
	FromSeat  int             `json:"from_seat"`
	Give      resources       `json:"give"`
	Get       resources       `json:"get"`
	Responses []tradeResponse `json:"responses"`
}

func (p *pendingTrade) responseOf(seat int) string {
	for _, r := range p.Responses {
		if r.Seat == seat {
			return r.Response
		}
	}
	return ""
}

type gameView struct {
	Version     int    `json:"version"`
	You         int    `json:"you"`
	Phase       string `json:"phase"`
	Round       int    `json:"round"`
	MaxRounds   int    `json:"max_rounds"`
	CurrentSeat int    `json:"current_seat"`
	TurnOrder   []int  `json:"turn_order"`
	Board       struct {
		Tokens    []int `json:"tokens"`
		RobberHex int   `json:"robber_hex"`
		Buildings []struct {
			Vertex int    `json:"vertex"`
			Seat   int    `json:"seat"`
			Kind   string `json:"kind"`
		} `json:"buildings"`
		Roads []struct {
			Edge int `json:"edge"`
			Seat int `json:"seat"`
		} `json:"roads"`
	} `json:"board"`
	Players      []playerView  `json:"players"`
	WinnerSeat   *int          `json:"winner_seat"`
	PendingTrade *pendingTrade `json:"pending_trade"`
	Timer        *struct {
		Kind       string    `json:"kind"`
		Seats      []int     `json:"seats"`
		DeadlineAt time.Time `json:"deadline_at"`
	} `json:"timer"`
	LegalActions []legalAction `json:"legal_actions"`
	TurnSeconds  int           `json:"turn_seconds"`
}

// legal returns the legal action of type typ, or nil.
func (v gameView) legal(typ string) *legalAction {
	for i := range v.LegalActions {
		if v.LegalActions[i].Type == typ {
			return &v.LegalActions[i]
		}
	}
	return nil
}

func (v gameView) me() playerView { return v.Players[v.You] }

// ownBuilding returns a vertex holding the caller's building of kind, or -1.
func (v gameView) ownBuilding(kind string) int {
	for _, b := range v.Board.Buildings {
		if b.Seat == v.You && b.Kind == kind {
			return b.Vertex
		}
	}
	return -1
}

type gameEvent map[string]any

func (e gameEvent) typ() string { s, _ := e["type"].(string); return s }

func (e gameEvent) int(key string) int {
	f, ok := e[key].(float64)
	if !ok {
		return -1
	}
	return int(f)
}

type gameState struct {
	Version    int         `json:"version"`
	ServerTime time.Time   `json:"server_time"`
	View       gameView    `json:"view"`
	Events     []gameEvent `json:"events"`
}

// hasEvent reports whether events hold one of type typ.
func (g gameState) hasEvent(typ string) bool {
	return slices.ContainsFunc(g.Events, func(e gameEvent) bool { return e.typ() == typ })
}

// ---- users ----

var xffCounter atomic.Uint32

// nextIP returns a distinct benchmarking-range client IP for X-Forwarded-For.
func nextIP() string {
	n := xffCounter.Add(1)
	return fmt.Sprintf("198.18.%d.%d", (n>>8)&0xff, n&0xff)
}

// client is a logged-in dev user.
type client struct {
	t     *testing.T
	name  string
	token string
	user  user
}

// login performs dev login. Against a target that does not trust our X-Forwarded-For, all logins share one per-IP
// bucket, so 429 is retried with backoff instead of failing.
func login(t *testing.T, short string) *client {
	t.Helper()
	return loginName(t, username(t, short))
}

// loginName is login with the exact dev username (^[a-z0-9_]{3,20}$).
func loginName(t *testing.T, name string) *client {
	t.Helper()
	var r resp
	for attempt := 0; ; attempt++ {
		o := reqOpts{}
		if tgt.trustedXFF {
			o.xff = nextIP()
		}
		r = do(t, http.MethodPost, "/api/v1/auth/dev", map[string]string{"username": name}, o)
		if r.status != http.StatusTooManyRequests || tgt.trustedXFF || attempt >= 60 {
			break
		}
		time.Sleep(time.Second)
	}
	expectStatus(t, r, http.StatusOK, "")
	var s struct {
		Token string `json:"token"`
		User  user   `json:"user"`
	}
	r.decode(t, &s)
	if s.Token == "" || s.User.ID == 0 {
		t.Fatalf("login %s: empty session: %s", name, r.body)
	}
	return &client{t: t, name: name, token: s.Token, user: s.User}
}

// loginClean logs in and leaves whatever room the user is still in when the test ends.
func loginClean(t *testing.T, short string) *client {
	t.Helper()
	c := login(t, short)
	t.Cleanup(c.cleanup)
	return c
}

// do sends an authenticated request; 429 (the per-user budgets) is waited out, as a real client does.
func (c *client) do(method, path string, body any) resp {
	c.t.Helper()
	for attempt := 0; ; attempt++ {
		r := do(c.t, method, path, body, reqOpts{token: c.token})
		if r.status != http.StatusTooManyRequests || attempt >= 50 {
			return r
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// doRaw is do without contract validation (malformed paths the router cannot match).
func (c *client) doRaw(method, path string, body any) resp {
	c.t.Helper()
	return do(c.t, method, path, body, reqOpts{token: c.token, raw: true})
}

func (c *client) me() user {
	c.t.Helper()
	r := c.do(http.MethodGet, "/api/v1/me", nil)
	expectStatus(c.t, r, http.StatusOK, "")
	var u user
	r.decode(c.t, &u)
	return u
}

func (c *client) createRoom(body any) room {
	c.t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	r := c.do(http.MethodPost, "/api/v1/rooms", body)
	expectStatus(c.t, r, http.StatusCreated, "")
	var rm room
	r.decode(c.t, &rm)
	return rm
}

func (c *client) join(number, password string) resp {
	c.t.Helper()
	body := map[string]any{}
	if password != "" {
		body["password"] = password
	}
	return c.do(http.MethodPost, "/api/v1/rooms/"+number+"/join", body)
}

func (c *client) mustJoin(number, password string) room {
	c.t.Helper()
	r := c.join(number, password)
	expectStatus(c.t, r, http.StatusOK, "")
	var rm room
	r.decode(c.t, &rm)
	return rm
}

func (c *client) leave(number string) {
	c.t.Helper()
	expectStatus(c.t, c.do(http.MethodPost, "/api/v1/rooms/"+number+"/leave", nil), http.StatusNoContent, "")
}

func (c *client) addBot(number string) room {
	c.t.Helper()
	r := c.do(http.MethodPost, "/api/v1/rooms/"+number+"/bots", nil)
	expectStatus(c.t, r, http.StatusOK, "")
	var rm room
	r.decode(c.t, &rm)
	return rm
}

func (c *client) start(number string) room {
	c.t.Helper()
	r := c.do(http.MethodPost, "/api/v1/rooms/"+number+"/start", nil)
	expectStatus(c.t, r, http.StatusOK, "")
	var rm room
	r.decode(c.t, &rm)
	return rm
}

func (c *client) room(number string) room {
	c.t.Helper()
	r := c.do(http.MethodGet, "/api/v1/rooms/"+number, nil)
	expectStatus(c.t, r, http.StatusOK, "")
	var rm room
	r.decode(c.t, &rm)
	return rm
}

// game returns the caller's current game.state (GET …/game).
func (c *client) game(number string) gameState {
	c.t.Helper()
	r := c.do(http.MethodGet, "/api/v1/rooms/"+number+"/game", nil)
	expectStatus(c.t, r, http.StatusOK, "")
	var gs gameState
	r.decode(c.t, &gs)
	c.checkView(gs)
	return gs
}

// checkView applies the WebSocket's hidden-information rules to a REST game.state.
func (c *client) checkView(gs gameState) {
	c.t.Helper()
	for _, p := range hiddenInfoProblems(gs) {
		c.t.Errorf("%s: %s", c.name, p)
	}
}

// act submits {expected_version, action}.
func (c *client) act(number string, version int, action map[string]any) resp {
	c.t.Helper()
	return c.do(http.MethodPost, "/api/v1/rooms/"+number+"/game/actions",
		map[string]any{"expected_version": version, "action": action})
}

// mustAct submits an action that must apply, and returns the new state.
func (c *client) mustAct(number string, version int, action map[string]any) gameState {
	c.t.Helper()
	r := c.act(number, version, action)
	if r.status != http.StatusOK {
		c.t.Fatalf("%s: action %v at v%d: %d %s", c.name, action, version, r.status, truncate(r.body))
	}
	var gs gameState
	r.decode(c.t, &gs)
	if gs.Version != version+1 {
		c.t.Fatalf("%s: action %v at v%d returned v%d", c.name, action, version, gs.Version)
	}
	c.checkView(gs)
	return gs
}

// cleanup leaves whatever active room the user is in, so later tests start from a clean slate even after a
// failure. It tolerates "not in a room".
func (c *client) cleanup() {
	r := do(c.t, http.MethodGet, "/api/v1/rooms/current", nil, reqOpts{token: c.token, raw: true})
	if r.status != http.StatusOK {
		return
	}
	var rm room
	if json.Unmarshal(r.body, &rm) != nil || rm.Number == "" {
		return
	}
	for range 50 { // leave shares the per-user action budget a test may have drained
		r = do(c.t, http.MethodPost, "/api/v1/rooms/"+rm.Number+"/leave", nil, reqOpts{token: c.token, raw: true})
		if r.status != http.StatusTooManyRequests {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// wsURL converts the target URL to ws(s)://.
func wsURL() string {
	u, _ := url.Parse(tgt.url)
	u.Scheme = strings.Replace(u.Scheme, "http", "ws", 1)
	u.Path = "/api/v1/ws"
	return u.String()
}
