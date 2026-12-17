package room

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/superfive666/catan-island/backend/internal/bot"
	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/store"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

// soakGames is how many games TestSoak plays: 1000 by default (WORKPACKAGES wp/backend definition of done),
// CATAN_SOAK_GAMES overrides it (make -C backend soak runs the full count without the race detector).
func soakGames(t *testing.T) int {
	if v := os.Getenv("CATAN_SOAK_GAMES"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			t.Fatalf("CATAN_SOAK_GAMES=%q", v)
		}
		return n
	}
	if testing.Short() {
		return 20
	}
	return 1000
}

// splitmix is a deterministic fault schedule for the injected policy (tests never use math/rand).
type splitmix struct{ x atomic.Uint64 }

func (r *splitmix) intn(n int) int {
	z := r.x.Add(0x9e3779b97f4a7c15)
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return int((z ^ (z >> 31)) % uint64(n))
}

// faultyPolicy panics, answers junk or plays an illegal target now and then; the watchdog must finish the game
// through bot.Fallback. ARCHITECTURE §6.1.
func faultyPolicy(seed uint64) func(game.View, int) game.Action {
	r := &splitmix{}
	r.x.Store(seed)
	return func(v game.View, seat int) game.Action {
		switch r.intn(10) {
		case 0:
			panic("injected fault")
		case 1:
			return game.Action{Type: game.ActBuildCity, Seat: seat, Vertex: r.intn(game.NumVertices)}
		case 2:
			return game.Action{}
		}
		return bot.Decide(v, seat)
	}
}

// TestSoak: seeded games, 3 and 4 seats, driven entirely through the room layer with persistence: one human who
// never acts (played by the clocks: setup, turn, discard and robber timeouts) plus bots. Every fifth game runs a
// fault-injecting policy. Each game must reach game_over within max_rounds, the room must close as finished with
// the records written (which the actor only does after its own replay check), and replaying the stored action log
// from the stored init must reproduce the stored final state byte for byte. WORKPACKAGES wp/backend, GAME-RULES §13.
func TestSoak(t *testing.T) {
	games := soakGames(t)
	var fallbacks, finished atomic.Int64
	for i := range games {
		t.Run(fmt.Sprintf("game%04d", i), func(t *testing.T) {
			t.Parallel()
			faulty := i%5 == 4
			h := newHarness(t, func(o *Options) {
				if faulty {
					o.Decide = faultyPolicy(uint64(i))
				}
			})
			players := 3 + i%2
			r, err := h.m.Create(bg, h.user("afk"), CreateParams{MaxPlayers: players, MaxRounds: 20 + i%81})
			if err != nil {
				t.Fatal(err)
			}
			var gameID, roomID int64
			h.start("afk", r.Number)
			h.onActor(r.Number, func(a *actor) { gameID, roomID = a.g.id, a.room.ID })
			closed := playToEndAs(t, h, r.Number, "afk")
			if closed.Reason != ReasonFinished || closed.Result == nil {
				t.Fatalf("room.closed %+v", closed)
			}
			if u, _ := h.st.GetUser(bg, h.user("afk").ID); u.GamesPlayed != 1 {
				t.Fatal("no records: the actor's replay check failed")
			}
			n := replayStored(t, h.st, roomID, gameID)
			fallbacks.Add(int64(n))
			finished.Add(1)
		})
	}
	t.Cleanup(func() {
		if int(finished.Load()) == games {
			t.Logf("%d games finished and replayed byte for byte; %d watchdog fallbacks", games, fallbacks.Load())
		}
	})
}

// replayStored replays a finished game from its rows and compares the result with state_json byte for byte. It
// returns how many logged actions came from the watchdog's fallback.
func replayStored(t *testing.T, st *store.Store, roomID, gameID int64) int {
	t.Helper()
	g, err := st.GameByRoom(bg, roomID)
	if err != nil || g.Status != store.GameFinished {
		t.Fatalf("game row %+v %v", g.Status, err)
	}
	var in gameInit
	mustUnmarshal(t, g.Init, &in)
	log, err := st.GameActions(bg, gameID)
	if err != nil {
		t.Fatal(err)
	}
	actions := make([]game.Action, len(log))
	fallbacks := 0
	for i, row := range log {
		mustUnmarshal(t, row.Action, &actions[i])
		if row.Actor == store.ActorFallback {
			fallbacks++
		}
	}
	final, err := game.Replay(in.Init, actions)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(final)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, g.State) {
		t.Fatal("replay differs from the stored final state")
	}
	if final.Phase != game.PhaseGameOver || final.Round > in.Config.MaxRounds || g.Version != len(log) {
		t.Fatalf("phase %s round %d of %d, version %d for %d actions", final.Phase, final.Round,
			in.Config.MaxRounds, g.Version, len(log))
	}
	return fallbacks
}

func playToEndAs(t *testing.T, h *harness, number, name string) wire.RoomClosed {
	t.Helper()
	h.users["ada"] = h.user(name)
	return playToEnd(t, h, number)
}
