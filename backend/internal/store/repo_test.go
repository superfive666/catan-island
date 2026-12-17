package store_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/store/storetest"
)

var ctx = context.Background()

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// TestSchemaMatchesArchitecture selects every column ARCHITECTURE §3 lists, on whichever dialect runs.
func TestSchemaMatchesArchitecture(t *testing.T) {
	s := storetest.Open(t)
	tables := map[string]string{
		"users":    "id, google_sub, dev_username, nickname, gender, games_played, wins, losses, created_at, updated_at",
		"sessions": "token_hash, user_id, created_at, expires_at",
		"rooms": "id, number, owner_id, status, password_hash, max_players, max_rounds, created_at, " +
			"updated_at",
		"room_seats":   "room_id, seat, kind, user_id, bot_name, active, left_game, joined_at",
		"games":        "id, room_id, init_json, state_json, version, status, winner_seat, started_at, finished_at",
		"game_actions": "game_id, version, seat, actor, action_json, created_at",
	}
	for table, cols := range tables {
		if err := store.ExecForTest(ctx, s, `SELECT `+cols+` FROM `+table+` WHERE 1 = 0`); err != nil {
			t.Errorf("%s: %v", table, err)
		}
	}
}

func TestUsersAndSessions(t *testing.T) {
	s := storetest.Open(t)
	a, err := s.UpsertDevUser(ctx, "ada")
	must(t, err)
	again, err := s.UpsertDevUser(ctx, "ada")
	must(t, err)
	if a.ID != again.ID || a.Nickname != "ada" || a.Gender != "unspecified" {
		t.Fatalf("dev upsert: %+v %+v", a, again)
	}
	g, err := s.UpsertGoogleUser(ctx, "sub-1", "Grace")
	must(t, err)
	if g2, _ := s.UpsertGoogleUser(ctx, "sub-1", "Renamed"); g2.ID != g.ID || g2.Nickname != "Grace" {
		t.Fatalf("google upsert must not rename: %+v", g2)
	}
	nick, gender := "Ada L", "female"
	u, err := s.UpdateProfile(ctx, a.ID, &nick, &gender)
	must(t, err)
	if u.Nickname != nick || u.Gender != gender {
		t.Fatalf("profile: %+v", u)
	}
	if _, err := s.GetUser(ctx, 999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing user: %v", err)
	}

	now := time.Now()
	hash := bytes.Repeat([]byte{7}, 32)
	must(t, s.CreateSession(ctx, hash, a.ID, now, now.Add(time.Hour)))
	if su, err := s.SessionUser(ctx, hash, now); err != nil || su.ID != a.ID {
		t.Fatalf("session user: %+v %v", su, err)
	}
	if _, err := s.SessionUser(ctx, hash, now.Add(2*time.Hour)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expired session accepted: %v", err)
	}
	must(t, s.DeleteSession(ctx, hash))
	if _, err := s.SessionUser(ctx, hash, now); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted session accepted: %v", err)
	}
	old := bytes.Repeat([]byte{8}, 32)
	must(t, s.CreateSession(ctx, old, a.ID, now.Add(-2*time.Hour), now.Add(-time.Hour)))
	must(t, s.DeleteExpiredSessions(ctx, now))
	if n := store.CountForTest(ctx, s, `SELECT COUNT(*) FROM sessions`); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
}

func newRoom(t *testing.T, s *store.Store, owner int64, number string) int64 {
	t.Helper()
	id, err := s.CreateRoom(ctx, store.Room{Number: number, OwnerID: owner, MaxPlayers: 4, MaxRounds: 60})
	must(t, err)
	return id
}

// TestOneActiveRoomInvariants: the partial unique indexes map to domain errors on both dialects.
func TestOneActiveRoomInvariants(t *testing.T) {
	s := storetest.Open(t)
	a, _ := s.UpsertDevUser(ctx, "ada")
	b, _ := s.UpsertDevUser(ctx, "bob")
	c, _ := s.UpsertDevUser(ctx, "cyd")
	r1 := newRoom(t, s, a.ID, "100001")

	if _, err := s.CreateRoom(ctx, store.Room{Number: "100002", OwnerID: a.ID, MaxPlayers: 4,
		MaxRounds: 60}); !errors.Is(err, store.ErrAlreadyInRoom) {
		t.Fatalf("second room by owner: %v", err)
	}
	if _, err := s.CreateRoom(ctx, store.Room{Number: "100001", OwnerID: b.ID, MaxPlayers: 4,
		MaxRounds: 60}); !errors.Is(err, store.ErrNumberTaken) {
		t.Fatalf("number reuse: %v", err)
	}
	must(t, s.AddSeat(ctx, r1, store.Seat{Seat: 1, Kind: store.SeatHuman, UserID: b.ID}))
	if err := s.AddSeat(ctx, r1, store.Seat{Seat: 1, Kind: store.SeatHuman, UserID: c.ID}); !errors.Is(err,
		store.ErrSeatTaken) {
		t.Fatalf("seat reuse: %v", err)
	}
	r2 := newRoom(t, s, c.ID, "100003")
	if err := s.AddSeat(ctx, r2, store.Seat{Seat: 1, Kind: store.SeatHuman, UserID: b.ID}); !errors.Is(err,
		store.ErrAlreadyInRoom) {
		t.Fatalf("second active seat: %v", err)
	}
	// Closing frees every seat and the number.
	must(t, s.CloseRoom(ctx, r1))
	must(t, s.AddSeat(ctx, r2, store.Seat{Seat: 1, Kind: store.SeatHuman, UserID: b.ID}))
	newRoom(t, s, a.ID, "100001")
}

func TestRoomLifecycleAndGame(t *testing.T) {
	s := storetest.Open(t)
	a, _ := s.UpsertDevUser(ctx, "ada")
	b, _ := s.UpsertDevUser(ctx, "bob")
	r := newRoom(t, s, a.ID, "482913")
	must(t, s.AddSeat(ctx, r, store.Seat{Seat: 1, Kind: store.SeatHuman, UserID: b.ID}))
	must(t, s.AddSeat(ctx, r, store.Seat{Seat: 2, Kind: store.SeatBot, BotName: "Bot 2"}))
	must(t, s.RemoveSeat(ctx, r, 2))

	gid, err := s.StartGame(ctx, r, []store.Seat{{Seat: 2, Kind: store.SeatBot, BotName: "Bot 2"},
		{Seat: 3, Kind: store.SeatBot, BotName: "Bot 3"}}, []byte(`{"i":1}`), []byte(`{"v":0}`))
	must(t, err)
	must(t, s.AppendAction(ctx, store.ActionRecord{GameID: gid, Version: 1, Seat: 0, Actor: store.ActorHuman,
		Action: []byte(`{"a":1}`), State: []byte(`{"v":1}`)}))
	must(t, s.AppendAction(ctx, store.ActionRecord{GameID: gid, Version: 2, Seat: 2, Actor: store.ActorBot,
		Action: []byte(`{"a":2}`), State: []byte(`{"v":2}`)}))
	if err := s.AppendAction(ctx, store.ActionRecord{GameID: gid, Version: 2, Seat: 2, Actor: store.ActorBot,
		Action: []byte(`{}`), State: []byte(`{}`)}); err == nil {
		t.Fatal("duplicate version accepted")
	}
	if owner, err := s.LeaveGame(ctx, r, 1); err != nil || owner != a.ID {
		t.Fatalf("non-owner leave: owner %d %v", owner, err)
	}

	rooms, err := s.ActiveRooms(ctx)
	must(t, err)
	if len(rooms) != 1 || rooms[0].Status != store.RoomPlaying || len(rooms[0].Seats) != 4 {
		t.Fatalf("active rooms: %+v", rooms)
	}
	if st := rooms[0].Seats[1]; !st.LeftGame || st.UserID != b.ID || st.Nickname != "bob" {
		t.Fatalf("left seat: %+v", st)
	}
	if st := rooms[0].Seats[3]; st.Kind != store.SeatBot || st.BotName != "Bot 3" {
		t.Fatalf("bot seat: %+v", st)
	}
	g, err := s.GameByRoom(ctx, r)
	must(t, err)
	if g.ID != gid || g.Version != 2 || string(g.State) != `{"v":2}` || string(g.Init) != `{"i":1}` {
		t.Fatalf("game: %+v", g)
	}
	log, err := s.GameActions(ctx, gid)
	must(t, err)
	if len(log) != 2 || log[1].Actor != store.ActorBot || string(log[0].Action) != `{"a":1}` {
		t.Fatalf("log: %+v", log)
	}
	// bob left the game: free to open a room elsewhere while it runs.
	other := newRoom(t, s, b.ID, "555555")
	must(t, s.CloseRoom(ctx, other))

	winner := 0
	must(t, s.FinishGame(ctx, g, store.GameFinished, &winner, store.Records{Winner: a.ID,
		Players: []int64{a.ID, b.ID}}))
	ua, _ := s.GetUser(ctx, a.ID)
	ub, _ := s.GetUser(ctx, b.ID)
	if ua.Wins != 1 || ua.GamesPlayed != 1 || ub.Losses != 1 || ub.GamesPlayed != 1 || ub.Wins != 0 {
		t.Fatalf("records: %+v %+v", ua, ub)
	}
	if rooms, _ := s.ActiveRooms(ctx); len(rooms) != 0 {
		t.Fatalf("finished room still active: %+v", rooms)
	}
	newRoom(t, s, a.ID, "482913") // seats and number free again
}

// TestLeaveGameTransfersOwner: an owner who leaves a running game holds nothing in it afterwards; the role goes to
// the remaining human seated earliest, and with no human left the owner is kept until the game ends.
func TestLeaveGameTransfersOwner(t *testing.T) {
	s := storetest.Open(t)
	a, _ := s.UpsertDevUser(ctx, "ada")
	b, _ := s.UpsertDevUser(ctx, "bob")
	c, _ := s.UpsertDevUser(ctx, "cyd")
	r := newRoom(t, s, a.ID, "300001")
	must(t, s.AddSeat(ctx, r, store.Seat{Seat: 1, Kind: store.SeatHuman, UserID: b.ID}))
	must(t, s.AddSeat(ctx, r, store.Seat{Seat: 2, Kind: store.SeatHuman, UserID: c.ID}))
	// cyd sat down before bob despite the higher seat: seating time, not seat index, decides.
	must(t, store.ExecForTest(ctx, s, `UPDATE room_seats SET joined_at = 1 WHERE room_id = ? AND seat = 2`, r))
	gid, err := s.StartGame(ctx, r, []store.Seat{{Seat: 3, Kind: store.SeatBot, BotName: "Bot 3"}}, []byte(`{}`),
		[]byte(`{}`))
	must(t, err)

	steps := []struct {
		seat  int
		owner int64
	}{{0, c.ID}, {2, b.ID}, {1, b.ID}} // the last human out keeps the role: the game is abandoned next
	for _, st := range steps {
		owner, err := s.LeaveGame(ctx, r, st.seat)
		must(t, err)
		rooms, _ := s.ActiveRooms(ctx)
		if owner != st.owner || len(rooms) != 1 || rooms[0].OwnerID != st.owner {
			t.Fatalf("seat %d left: owner %d, rooms %+v", st.seat, owner, rooms)
		}
	}
	// ada and cyd left with the room still playing: both are free at once.
	must(t, s.CloseRoom(ctx, newRoom(t, s, a.ID, "300002")))
	must(t, s.CloseRoom(ctx, newRoom(t, s, c.ID, "300003")))
	if _, err := s.LeaveGame(ctx, r, 3); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("bot seat leave: %v", err)
	}

	must(t, s.FinishGame(ctx, store.Game{ID: gid, RoomID: r}, store.GameAbandoned, nil, store.Records{}))
	must(t, s.CloseRoom(ctx, newRoom(t, s, b.ID, "300004")))
}

func TestQuarantine(t *testing.T) {
	s := storetest.Open(t)
	a, _ := s.UpsertDevUser(ctx, "ada")
	r := newRoom(t, s, a.ID, "700000")
	_, err := s.StartGame(ctx, r, nil, []byte(`{}`), []byte(`{}`))
	must(t, err)
	must(t, s.QuarantineRoom(ctx, r))
	g, err := s.GameByRoom(ctx, r)
	must(t, err)
	if g.Status != store.GameAbandoned {
		t.Fatalf("game status %s", g.Status)
	}
	if rooms, _ := s.ActiveRooms(ctx); len(rooms) != 0 {
		t.Fatal("quarantined room still active")
	}
	if u, _ := s.GetUser(ctx, a.ID); u.GamesPlayed != 0 {
		t.Fatal("quarantine wrote records")
	}
}
