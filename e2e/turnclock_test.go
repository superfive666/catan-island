package e2e

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// bootDuration reads one of bootClocks. A remote target must run the same clocks
// (deploy/compose/docker-compose.e2e.yml), as the rest of the suite already assumes.
func bootDuration(t *testing.T, key string) time.Duration {
	t.Helper()
	d, err := time.ParseDuration(envValue(bootClocks, key))
	if err != nil {
		t.Fatalf("%s in bootClocks: %v", key, err)
	}
	return d
}

func startBody(seconds int) string { return fmt.Sprintf(`{"turn_seconds":%d}`, seconds) }

// TestStartTurnClockChoice covers contract 1.1.0: the owner's turn_seconds is checked after ownership (404 for
// strangers, 403 for members whatever the value), every malformed or out-of-bounds value is 400 and leaves the
// room open, and the accepted clock is what every member sees in the room and the view, locked for the game.
func TestStartTurnClockChoice(t *testing.T) {
	owner := loginClean(t, "tcown")
	guest := loginClean(t, "tcgst")
	late := loginClean(t, "tclate")
	turn, hardCap := bootDuration(t, "CATAN_TURN_TIMEOUT"), bootDuration(t, "CATAN_TURN_HARD_CAP")
	picked := int(turn/time.Second) + 3
	rm := owner.createRoom(map[string]any{"max_players": 3})
	path := "/api/v1/rooms/" + rm.Number
	guest.mustJoin(rm.Number, "")

	expectStatus(t, late.do(http.MethodPost, path+"/start", startBody(picked)), http.StatusNotFound, "not_found")
	expectStatus(t, guest.do(http.MethodPost, path+"/start", startBody(picked)), http.StatusForbidden, "forbidden")
	bodies := map[string]string{
		"zero":               startBody(0),
		"negative":           startBody(-30),
		"below the floor":    startBody(1),
		"above the hard cap": startBody(int(hardCap/time.Second) + 1),
		"huge":               `{"turn_seconds":1e30}`,
		"not a number":       `{"turn_seconds":"60"}`,
	}
	for name, body := range invalidExamples(t, "StartGameRequest") {
		bodies[name] = body
	}
	for name, body := range bodies {
		if r := owner.do(http.MethodPost, path+"/start", body); r.status != http.StatusBadRequest ||
			r.errCode() != "invalid_argument" {
			t.Errorf("%s: %d %s", name, r.status, truncate(r.body))
		}
	}
	if r := guest.room(rm.Number); r.Status != "open" || r.TurnSeconds != 0 {
		t.Fatalf("after rejected starts: status %s, turn_seconds %d", r.Status, r.TurnSeconds)
	}

	r := owner.do(http.MethodPost, path+"/start", startBody(picked))
	expectStatus(t, r, http.StatusOK, "")
	var started room
	r.decode(t, &started)
	if started.Status != "playing" || started.TurnSeconds != picked {
		t.Fatalf("started room: status %s, turn_seconds %d, want %d", started.Status, started.TurnSeconds, picked)
	}
	expectStatus(t, owner.do(http.MethodPost, path+"/start", startBody(picked+1)), http.StatusConflict,
		"room_not_open")
	for _, c := range []*client{owner, guest} {
		if got := c.room(rm.Number).TurnSeconds; got != picked {
			t.Errorf("%s: room turn_seconds %d, want %d", c.name, got, picked)
		}
		if got := c.game(rm.Number).View.TurnSeconds; got != picked {
			t.Errorf("%s: view turn_seconds %d, want %d", c.name, got, picked)
		}
	}
}

// TestStartWithoutTurnClockKeepsDefault: no body and {} both run on the server default, as before 1.1.0.
func TestStartWithoutTurnClockKeepsDefault(t *testing.T) {
	want := int(bootDuration(t, "CATAN_TURN_TIMEOUT") / time.Second)
	for name, body := range map[string]any{"no body": nil, "empty object": map[string]any{}} {
		c := loginClean(t, "tcdef"+name[:2])
		rm := c.createRoom(map[string]any{"max_players": 3})
		r := c.do(http.MethodPost, "/api/v1/rooms/"+rm.Number+"/start", body)
		expectStatus(t, r, http.StatusOK, "")
		var started room
		r.decode(t, &started)
		if started.TurnSeconds != want || c.game(rm.Number).View.TurnSeconds != want {
			t.Errorf("%s: turn_seconds %d, want the default %d", name, started.TurnSeconds, want)
		}
	}
}

// TestPickedTurnClockFires: with a picked clock longer than the server default, an idle human's turn deadline is
// the picked length plus the grace, the turn is still theirs after the default would have run out, and the server
// auto-plays it once the picked clock expires.
func TestPickedTurnClockFires(t *testing.T) {
	c := loginClean(t, "tcfire")
	turn, grace := bootDuration(t, "CATAN_TURN_TIMEOUT"), bootDuration(t, "CATAN_ANIM_GRACE")
	picked := turn + 4*time.Second
	rm := c.createRoom(map[string]any{"max_players": 3})
	expectStatus(t, c.do(http.MethodPost, "/api/v1/rooms/"+rm.Number+"/start",
		startBody(int(picked/time.Second))), http.StatusOK, "")

	gs := driveUntil(t, rm.Number, []*client{c}, 60*time.Second, func(s []gameState) bool {
		v := s[0].View
		return v.Phase == "pre_roll" && v.CurrentSeat == v.You && v.Timer != nil && v.Timer.Kind == "turn"
	})[0]
	left := gs.View.Timer.DeadlineAt.Sub(gs.ServerTime)
	if left <= turn+grace || left > picked+grace {
		t.Fatalf("turn deadline %s after the push, want in (%s, %s]", left, turn+grace, picked+grace)
	}

	time.Sleep(left - time.Second) // well past the default clock, still inside the picked one
	if now := c.game(rm.Number); now.Version != gs.Version || now.View.CurrentSeat != gs.View.You {
		t.Fatalf("the server moved before the picked clock ran out: v%d -> v%d", gs.Version, now.Version)
	}
	waitState(t, c, rm.Number, 5*time.Second, "the auto-played turn to pass", func(s gameState) bool {
		return s.View.CurrentSeat != gs.View.You || s.View.Round != gs.View.Round
	})
}
