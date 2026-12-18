package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

type roomJSON struct {
	Number string
	Status string
	Seats  []struct {
		Seat     int
		Kind     string
		UserID   int64 `json:"user_id"`
		Nickname string
	}
}

func (a *api) createRoom(token, body string) roomJSON {
	a.t.Helper()
	var r roomJSON
	mustJSON(a.t, a.expect(http.MethodPost, "/api/v1/rooms", token, body, http.StatusCreated, ""), &r)
	return r
}

// slowHumans keep every human clock long so a test can act deliberately; bots still move at once.
func slowHumans(c *config.Config) {
	c.Timers.Setup, c.Timers.Turn, c.Timers.TurnHardCap = time.Hour, time.Hour, 2*time.Hour
}

func TestRoomRoutes(t *testing.T) {
	a := newAPI(t, slowHumans)
	ada, bob, eve := a.login("ada"), a.login("bob"), a.login("eve")
	a.expect(http.MethodPost, "/api/v1/rooms", ada, `{"max_players":2}`, http.StatusBadRequest, "invalid_argument")
	a.expect(http.MethodPost, "/api/v1/rooms", ada, `{"password":"１２３４５６"}`, http.StatusBadRequest,
		"invalid_argument")
	a.expect(http.MethodPost, "/api/v1/rooms", ada, `{"max_rounds":101}`, http.StatusBadRequest, "invalid_argument")
	a.expect(http.MethodGet, "/api/v1/rooms/current", ada, "", http.StatusNotFound, "not_found")
	r := a.createRoom(ada, `{"password":"042917","max_players":3}`)
	if len(r.Seats) != 3 || r.Seats[0].Kind != "human" || r.Status != "open" {
		t.Fatalf("room %+v", r)
	}
	a.expect(http.MethodPost, "/api/v1/rooms", ada, `{}`, http.StatusConflict, "already_in_room")
	base := "/api/v1/rooms/" + r.Number

	// Non-members: the same 404 as for a room that does not exist, on every room-scoped route.
	for _, n := range []string{r.Number, "999999"} {
		p := "/api/v1/rooms/" + n
		a.expect(http.MethodGet, p, eve, "", http.StatusNotFound, "not_found")
		a.expect(http.MethodGet, p+"/game", eve, "", http.StatusNotFound, "not_found")
		a.expect(http.MethodPost, p+"/leave", eve, "", http.StatusNotFound, "not_found")
		a.expect(http.MethodPost, p+"/bots", eve, "", http.StatusNotFound, "not_found")
		a.expect(http.MethodDelete, p+"/seats/1", eve, "", http.StatusNotFound, "not_found")
		a.expect(http.MethodPost, p+"/start", eve, "", http.StatusNotFound, "not_found")
		a.expect(http.MethodPost, p+"/game/actions", eve, `garbage`, http.StatusNotFound, "not_found")
	}
	a.expect(http.MethodGet, "/api/v1/rooms/012345", ada, "", http.StatusNotFound, "not_found")

	a.expect(http.MethodPost, base+"/join", bob, `{"password":"000000"}`, http.StatusForbidden, "wrong_password")
	a.expect(http.MethodPost, base+"/join", bob, `{"password":"42917"}`, http.StatusBadRequest, "invalid_argument")
	a.expect(http.MethodPost, base+"/join", bob, `{"password":"042917"}`, http.StatusOK, "")
	a.expect(http.MethodPost, base+"/join", bob, `{}`, http.StatusOK, "") // idempotent for members
	a.expect(http.MethodPost, base+"/bots", bob, "", http.StatusForbidden, "forbidden")
	a.expect(http.MethodPost, base+"/start", bob, "", http.StatusForbidden, "forbidden")
	a.expect(http.MethodDelete, base+"/seats/2", bob, "", http.StatusForbidden, "forbidden")
	a.expect(http.MethodDelete, base+"/seats/9", ada, "", http.StatusBadRequest, "invalid_argument")
	var withBot roomJSON
	mustJSON(t, a.expect(http.MethodPost, base+"/bots", ada, "", http.StatusOK, ""), &withBot)
	if withBot.Seats[2].Kind != "bot" {
		t.Fatalf("bot seat %+v", withBot.Seats[2])
	}
	a.expect(http.MethodPost, base+"/bots", ada, "", http.StatusConflict, "room_full")
	a.expect(http.MethodPost, base+"/join", eve, `{"password":"042917"}`, http.StatusConflict, "room_full")
	a.expect(http.MethodDelete, base+"/seats/2", ada, "", http.StatusOK, "")
	a.expect(http.MethodGet, base+"/game", ada, "", http.StatusNotFound, "not_found")
	a.expect(http.MethodPost, base+"/start", ada, "", http.StatusOK, "")
	a.expect(http.MethodPost, base+"/start", ada, "", http.StatusConflict, "room_not_open")
	a.expect(http.MethodPost, base+"/bots", ada, "", http.StatusConflict, "room_not_open")
	a.expect(http.MethodPost, base+"/join", eve, `{"password":"042917"}`, http.StatusConflict, "room_not_open")

	// bob leaves the running game: freed, and his seat plays on as a bot.
	a.expect(http.MethodPost, base+"/leave", bob, "", http.StatusNoContent, "")
	a.expect(http.MethodGet, base+"/game", bob, "", http.StatusNotFound, "not_found")
	var after roomJSON
	mustJSON(t, a.expect(http.MethodGet, base, ada, "", http.StatusOK, ""), &after)
	if after.Seats[1].Kind != "bot" || after.Seats[1].Nickname != "bob" || after.Status != "playing" {
		t.Fatalf("after bob left: %+v", after)
	}
	a.createRoom(bob, `{}`)
}

// TestStartTurnClock: the optional start body picks the turn clock. Shape errors are 400 before anything else,
// ownership comes before the bounds (403 / 404 whatever the value), out-of-bounds values are 400 with the bounds,
// and the accepted clock shows in the room and the game view and stays locked (409 on a second start).
func TestStartTurnClock(t *testing.T) {
	a := newAPI(t, func(c *config.Config) {
		slowHumans(c)
		c.Timers.Turn, c.Timers.TurnHardCap = 60*time.Second, 180*time.Second
	})
	ada, bob, eve := a.login("ada"), a.login("bob"), a.login("eve")
	r := a.createRoom(ada, `{"max_players":3}`)
	base := "/api/v1/rooms/" + r.Number
	a.expect(http.MethodPost, base+"/join", bob, `{}`, http.StatusOK, "")
	for _, body := range []string{`{"turn_seconds":0}`, `{"turn_seconds":-30}`, `{"turn_seconds":"60"}`,
		`{"turn_seconds":45.5}`, `{"turn_seconds":1e30}`, `{"turn":60}`, `[]`} {
		a.expect(http.MethodPost, base+"/start", ada, body, http.StatusBadRequest, "invalid_argument")
	}
	a.expect(http.MethodPost, base+"/start", eve, `{"turn_seconds":29}`, http.StatusNotFound, "not_found")
	a.expect(http.MethodPost, base+"/start", bob, `{"turn_seconds":29}`, http.StatusForbidden, "forbidden")
	for _, body := range []string{`{"turn_seconds":29}`, `{"turn_seconds":181}`} {
		raw := a.expect(http.MethodPost, base+"/start", ada, body, http.StatusBadRequest, "invalid_argument")
		if !strings.Contains(string(raw), "turn_seconds must be 30-180") {
			t.Fatalf("%s: message %s", body, raw)
		}
	}
	var started struct {
		Status      string
		TurnSeconds int `json:"turn_seconds"`
	}
	mustJSON(t, a.expect(http.MethodPost, base+"/start", ada, `{"turn_seconds":90}`, http.StatusOK, ""), &started)
	if started.Status != "playing" || started.TurnSeconds != 90 {
		t.Fatalf("started room %+v", started)
	}
	a.expect(http.MethodPost, base+"/start", ada, `{"turn_seconds":30}`, http.StatusConflict, "room_not_open")
	var gs wire.GameState
	mustJSON(t, a.expect(http.MethodGet, base+"/game", bob, "", http.StatusOK, ""), &gs)
	mustJSON(t, a.expect(http.MethodGet, base, bob, "", http.StatusOK, ""), &started)
	if gs.View.TurnSeconds != 90 || started.TurnSeconds != 90 {
		t.Fatalf("bob sees view %d s, room %d s", gs.View.TurnSeconds, started.TurnSeconds)
	}
}

// TestStartWithoutBodyKeepsDefault: a start with no body or {} runs on the server default, reported as such.
func TestStartWithoutBodyKeepsDefault(t *testing.T) {
	a := newAPI(t, func(c *config.Config) {
		slowHumans(c)
		c.Timers.Turn, c.Timers.TurnHardCap = 60*time.Second, 180*time.Second
	})
	for i, body := range []string{"", `{}`} {
		tok := a.login("ada" + itoa(i))
		r := a.createRoom(tok, `{"max_players":3}`)
		var started struct {
			TurnSeconds int `json:"turn_seconds"`
		}
		mustJSON(t, a.expect(http.MethodPost, "/api/v1/rooms/"+r.Number+"/start", tok, body, http.StatusOK, ""),
			&started)
		if started.TurnSeconds != 60 {
			t.Fatalf("start with %q: turn_seconds %d, want the default 60", body, started.TurnSeconds)
		}
	}
}

// actionBody builds an ActionRequest body.
func actionBody(version int, action string) string {
	return `{"expected_version":` + itoa(version) + `,"action":` + action + `}`
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// TestActionRoute checks the contract's error order on POST …/game/actions: 404, 400, 409, 403, 422.
func TestActionRoute(t *testing.T) {
	a := newAPI(t, slowHumans)
	ada, bob := a.login("ada"), a.login("bob")
	r := a.createRoom(ada, `{"max_players":3}`)
	base := "/api/v1/rooms/" + r.Number
	a.expect(http.MethodPost, base+"/join", bob, `{}`, http.StatusOK, "")
	a.expect(http.MethodPost, base+"/game/actions", ada, actionBody(0, `{"type":"roll"}`), http.StatusNotFound,
		"not_found")
	a.expect(http.MethodPost, base+"/start", ada, "", http.StatusOK, "")

	// Wait for a human's setup placement (bots place at once).
	var gs wire.GameState
	var current, other string
	deadline := time.Now().Add(10 * time.Second)
	for current == "" && time.Now().Before(deadline) {
		mustJSON(t, a.expect(http.MethodGet, base+"/game", ada, "", http.StatusOK, ""), &gs)
		switch gs.View.Players[gs.View.CurrentSeat].Name {
		case "ada":
			current, other = ada, bob
		case "bob":
			current, other = bob, ada
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
	if current == "" {
		t.Fatal("no human placement")
	}
	mustJSON(t, a.expect(http.MethodGet, base+"/game", current, "", http.StatusOK, ""), &gs)
	v := gs.Version
	p := base + "/game/actions"
	a.expect(http.MethodPost, p, current, `{"expected_version":`, http.StatusBadRequest, "invalid_argument")
	a.expect(http.MethodPost, p, current, actionBody(v, `{"type":"roll","seat":0}`), http.StatusBadRequest,
		"invalid_argument")
	a.expect(http.MethodPost, p, current, actionBody(v, `{"type":"roll","dice":[6,6]}`), http.StatusBadRequest,
		"invalid_argument")
	a.expect(http.MethodPost, p, current, actionBody(v, `{"type":"move_robber","hex":1,"victim":-1,"steal_index":0}`),
		http.StatusBadRequest, "invalid_argument")
	a.expect(http.MethodPost, p, current, `{"expected_version":`+itoa(v)+`,"action":{"type":"roll"},"seat":1}`,
		http.StatusBadRequest, "invalid_argument")
	a.expect(http.MethodPost, p, current, actionBody(v+1, `{"type":"roll"}`), http.StatusConflict,
		"version_conflict")
	a.expect(http.MethodPost, p, other, actionBody(v, `{"type":"roll"}`), http.StatusForbidden, "not_your_turn")
	a.expect(http.MethodPost, p, current, actionBody(v, `{"type":"roll"}`), http.StatusUnprocessableEntity,
		"illegal_action")
	a.expect(http.MethodPost, p, current, actionBody(v, `{"type":"place_settlement","vertex":53}`), 0, "")
}

// TestWebSocketGame: hello → room.state → game.state on connect; every push is a valid WsMessage with a complete
// view; a replacing connection starts from a full snapshot; the game runs to room.closed with the result and the
// records. ARCHITECTURE §6.3, §8.
func TestWebSocketGame(t *testing.T) {
	a := newAPI(t, nil)
	ada := a.login("ada")
	adaID := a.userID(ada)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	ws := a.dialWS(ctx, ada)
	if m := a.readWS(ctx, ws); m.Type != "hello" || m.Seq != 1 || !strings.Contains(string(m.Data),
		`"user_id":`+itoa(int(adaID))) {
		t.Fatalf("first message %+v", m)
	}
	r := a.createRoom(ada, `{"max_players":4,"max_rounds":20}`)
	a.expect(http.MethodPost, "/api/v1/rooms/"+r.Number+"/start", ada, "", http.StatusOK, "")

	// Reconnect mid-game: the old socket is replaced, the new one starts from a complete snapshot.
	time.Sleep(50 * time.Millisecond)
	ws2 := a.dialWS(ctx, ada)
	defer func() { _ = ws2.CloseNow() }()
	if _, _, err := ws.Read(ctx); websocket.CloseStatus(err) != websocket.StatusGoingAway {
		for err == nil { // drain what was queued before the replacement
			_, _, err = ws.Read(ctx)
		}
	}
	var types []string
	for len(types) < 3 {
		types = append(types, a.readWS(ctx, ws2).Type)
	}
	if strings.Join(types, ",") != "hello,room.state,game.state" {
		t.Fatalf("connect order %v", types)
	}

	lastVersion := -1
	var closed wire.RoomClosed
	for closed.Reason == "" {
		m := a.readWS(ctx, ws2)
		switch m.Type {
		case "game.state":
			var raw struct {
				View map[string]json.RawMessage `json:"view"`
			}
			mustJSON(t, m.Data, &raw)
			for _, k := range []string{"pending_trade", "timer", "legal_actions"} {
				if _, ok := raw.View[k]; !ok {
					t.Fatalf("view without %s", k)
				}
			}
			var gs wire.GameState
			mustJSON(t, m.Data, &gs)
			if gs.Version < lastVersion {
				t.Fatalf("version went back from %d to %d", lastVersion, gs.Version)
			}
			lastVersion = gs.Version
		case "room.closed":
			mustJSON(t, m.Data, &closed)
		}
	}
	if closed.Reason != "finished" || closed.Result == nil {
		t.Fatalf("room.closed %+v", closed)
	}
	var me struct {
		Stats struct {
			GamesPlayed int `json:"games_played"`
		}
	}
	mustJSON(t, a.expect(http.MethodGet, "/api/v1/me", ada, "", http.StatusOK, ""), &me)
	if me.Stats.GamesPlayed != 1 {
		t.Fatalf("records %+v", me)
	}
	a.expect(http.MethodGet, "/api/v1/rooms/current", ada, "", http.StatusNotFound, "not_found")
}
