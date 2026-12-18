package wire

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/superfive666/catan-island/backend/internal/bot"
	"github.com/superfive666/catan-island/backend/internal/game"
)

// The round-trip tests pin the Go types to contracts/openapi.yaml: real engine output (seeded games driven by the
// bot plus human-like trades) is decorated as the room will decorate it, marshalled, and validated against the
// schema; every action is sent through its wire form and decoded back to the same engine action.

const contractsDir = "../../../contracts"

var (
	specOnce sync.Once
	specDoc  *openapi3.T
	specErr  error
)

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	specOnce.Do(func() {
		specDoc, specErr = openapi3.NewLoader().LoadFromFile(filepath.Join(contractsDir, "openapi.yaml"))
		if specErr == nil {
			specErr = specDoc.Validate(context.Background())
		}
	})
	if specErr != nil {
		t.Fatalf("openapi.yaml: %v", specErr)
	}
	return specDoc
}

// validate marshals v and checks it against components.schemas[name].
func validate(t *testing.T, name string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if err := loadSpec(t).Components.Schemas[name].Value.VisitJSON(doc); err != nil {
		t.Fatalf("%s does not match the contract: %v\n%s", name, err, raw)
	}
}

// prng is splitmix64, standing in for the server's crypto/rand so the games are reproducible.
type prng struct{ x uint64 }

func (r *prng) intn(n int) int {
	r.x += 0x9e3779b97f4a7c15
	z := r.x
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return int((z ^ (z >> 31)) % uint64(n))
}

func shuffle[T any](r *prng, xs []T) {
	for i := len(xs) - 1; i > 0; i-- {
		j := r.intn(i + 1)
		xs[i], xs[j] = xs[j], xs[i]
	}
}

// newGame draws what the server draws at start (GAME-RULES §1, §2.2, §8), re-shuffling tokens until the red rule
// holds.
func newGame(t *testing.T, players int, r *prng) game.State {
	t.Helper()
	order := []int{0, 1, 2, 3}[:players]
	shuffle(r, order)
	deck := slices.Repeat([]game.DevCard{game.Knight}, 14)
	deck = append(deck, slices.Repeat([]game.DevCard{game.VictoryPoint}, 5)...)
	deck = append(deck, game.RoadBuilding, game.RoadBuilding, game.Invention, game.Invention, game.MonopolyCard,
		game.MonopolyCard)
	shuffle(r, deck)
	terrain := []game.Terrain{game.Desert}
	for _, tr := range []game.Terrain{game.Forest, game.Pasture, game.Fields} {
		terrain = append(terrain, tr, tr, tr, tr)
	}
	for _, tr := range []game.Terrain{game.Hills, game.Mountains} {
		terrain = append(terrain, tr, tr, tr)
	}
	shuffle(r, terrain)
	ports := []game.PortType{game.GenericPort, game.GenericPort, game.GenericPort, game.GenericPort, "brick", "lumber",
		"wool", "grain", "ore"}
	shuffle(r, ports)
	var l game.BoardLayout
	copy(l.Terrain[:], terrain)
	copy(l.Port[:], ports)
	for {
		tokens := []int{2, 3, 3, 4, 4, 5, 5, 6, 6, 8, 8, 9, 9, 10, 10, 11, 11, 12}
		shuffle(r, tokens)
		k := 0
		for h := range game.NumHexes {
			l.Token[h] = 0
			if l.Terrain[h] != game.Desert {
				l.Token[h], k = tokens[k], k+1
			}
		}
		s, err := game.NewGame(game.Config{Players: players, MaxRounds: 60}, order, l, deck)
		if err == nil {
			return s
		}
		if game.ErrorCode(err) != game.CodeInvalidLayout {
			t.Fatal(err)
		}
	}
}

// actorOf is the seat the room would ask next.
func actorOf(s game.State) int {
	if s.Phase == game.PhaseDiscard {
		return s.DiscardPending()[0]
	}
	if s.Trade != nil {
		for _, x := range s.Trade.Responses {
			if x.Response == game.RespPending {
				return x.Seat
			}
		}
		return s.Trade.From
	}
	return s.CurrentSeat
}

// humanMove is what a human might do where the bot never would: propose, counter, and confirm trades.
func humanMove(s game.State, seat int, r *prng) (game.Action, bool) {
	hand := s.Players[seat].Hand
	pick := func(skip int) (int, bool) {
		for k, i := 0, r.intn(5); k < 5; k, i = k+1, (i+1)%5 {
			if hand[i] > 0 && i != skip {
				return i, true
			}
		}
		return 0, false
	}
	one := func(i int) game.Counts { return game.Counts{game.Resources[i]: 1} }
	switch {
	case s.Trade == nil && s.Phase == game.PhaseMain && r.intn(4) == 0:
		if gi, ok := pick(-1); ok && s.ProposalsMade < 5 {
			return game.Action{Type: game.ActProposeTrade, Seat: seat, Give: one(gi),
				Get: one((gi + 1 + r.intn(4)) % 5)}, true
		}
	case s.Trade != nil && seat != s.Trade.From && r.intn(3) == 0:
		if wi, ok := pick(-1); ok {
			return game.Action{Type: game.ActRespondTrade, Seat: seat, Response: game.RespCounter,
				Give: one((wi + 1 + r.intn(4)) % 5), Get: one(wi)}, true
		}
	case s.Trade != nil && seat == s.Trade.From:
		for _, la := range game.LegalActions(s, seat) {
			if la.Type == game.ActConfirmTrade {
				return game.Action{Type: game.ActConfirmTrade, Seat: seat, Target: la.Seats[0]}, true
			}
		}
	}
	return game.Action{}, false
}

// serverFill draws the dice and the steal index, as the room does.
func serverFill(s game.State, a *game.Action, r *prng) {
	switch a.Type {
	case game.ActRoll:
		a.Dice = [2]int{1 + r.intn(6), 1 + r.intn(6)}
	case game.ActMoveRobber:
		if a.Victim >= 0 {
			if k := s.Players[a.Victim].Hand.Total(); k > 0 {
				a.StealIndex = r.intn(k)
			}
		}
	}
}

// toWire is the client's side of an engine action: what an app would send for it.
func toWire(a game.Action) map[string]any {
	m := map[string]any{"type": a.Type}
	switch a.Type {
	case game.ActPlaceSettlement, game.ActBuildSettlement, game.ActBuildCity:
		m["vertex"] = a.Vertex
	case game.ActPlaceRoad, game.ActBuildRoad:
		m["edge"] = a.Edge
	case game.ActDiscard:
		m["cards"] = a.Cards
	case game.ActMoveRobber:
		m["hex"], m["victim"] = a.Hex, a.Victim
	case game.ActPlayMonopoly:
		m["resource"] = a.Resource
	case game.ActPlayInvention:
		m["a"], m["b"] = a.A, a.B
	case game.ActBankTrade:
		m["give"], m["get"] = a.GiveOne, a.GetOne
	case game.ActProposeTrade:
		m["give"], m["get"] = a.Give, a.Get
	case game.ActRespondTrade:
		m["response"] = a.Response
		if a.Response == game.RespCounter {
			m["give"], m["get"] = a.Give, a.Get
		}
	case game.ActConfirmTrade:
		m["seat"] = a.Target
	}
	return m
}

// timerFor models the clock the room runs for s (ARCHITECTURE §6.0), enough to exercise the Timer schema.
func timerFor(s game.State, now time.Time) *Timer {
	if s.Phase == game.PhaseGameOver {
		return nil
	}
	capAt := now.Add(180 * time.Second)
	tm := &Timer{Kind: TimerTurn, Seats: []int{s.CurrentSeat}, DeadlineAt: now.Add(61500 * time.Millisecond),
		TurnCapAt: &capAt}
	switch {
	case s.Phase == game.PhaseSetupSettlement || s.Phase == game.PhaseSetupRoad:
		tm.Kind, tm.TurnCapAt = TimerSetup, nil
	case s.Phase == game.PhaseDiscard:
		tm.Kind, tm.Seats = TimerDiscard, s.DiscardPending()
	case s.Phase == game.PhaseMoveRobber:
		tm.Kind = TimerRobber
	case s.Trade != nil:
		tm.Kind, tm.Seats = TimerTradeConfirm, []int{s.Trade.From}
		for _, x := range s.Trade.Responses {
			if x.Response == game.RespPending {
				tm.Kind, tm.Seats = TimerTradeResponse, append(tm.Seats[:0:0], x.Seat)
			}
		}
	}
	return tm
}

var seatInfo = []SeatInfo{{Name: "Ada", Kind: Human}, {Name: "Bot Fern", Kind: Bot},
	{Name: "Lin", Kind: Human, AutoPlayed: true}, {Name: "Bot Moss", Kind: Bot}}

// coverage records what the games produced, so the test can prove every type went through the schema.
type coverage struct {
	actions, events, legal, phases map[string]bool
	redactedSteal, revealedSteal   bool
	redactedBuy, revealedBuy       bool
}

func (c *coverage) record(evs []game.Event, seat int) {
	for _, ev := range evs {
		c.events[ev.Type] = true
		switch {
		case ev.Type == game.EvStolen && ev.Resource == "":
			c.redactedSteal = true
		case ev.Type == game.EvStolen && (*ev.Seat == seat || *ev.ToSeat == seat):
			c.revealedSteal = true
		case ev.Type == game.EvDevCardBought && ev.Card == "":
			c.redactedBuy = true
		case ev.Type == game.EvDevCardBought:
			c.revealedBuy = true
		}
	}
}

// playAndValidate plays one seeded game, validating every seat's push and every action's wire form.
func playAndValidate(t *testing.T, players int, seed uint64, cov *coverage) {
	t.Helper()
	r := &prng{x: seed}
	s := newGame(t, players, r)
	now := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	for step := 0; s.Phase != game.PhaseGameOver; step++ {
		if step > 20000 {
			t.Fatalf("seed %d: no game_over", seed)
		}
		seat := actorOf(s)
		a, human := humanMove(s, seat, r)
		if !human {
			a = bot.Decide(game.ViewFor(s, seat), seat)
		}
		serverFill(s, &a, r)
		next, events, err := game.Apply(s, a)
		if err != nil && !human {
			a = bot.Fallback(game.ViewFor(s, seat), seat)
			serverFill(s, &a, r)
			next, events, err = game.Apply(s, a)
		}
		if err != nil {
			continue // a human-like move the rules refuse; the bot answers next step
		}
		checkActionRoundTrip(t, a, next.Version-1)
		cov.actions[string(a.Type)] = true
		s = next
		now = now.Add(time.Second)
		cov.phases[string(s.Phase)] = true
		for p := range players {
			view := game.ViewFor(s, p)
			for _, la := range view.LegalActions {
				cov.legal[string(la.Type)] = true
			}
			redacted := game.EventsFor(events, p)
			cov.record(redacted, p)
			validate(t, "WsGameState", NewGameState(NewGameView(view, seatInfo, timerFor(s, now), time.Minute), redacted, now))
		}
	}
	validate(t, "WsRoomClosed", RoomClosed{Number: "482913", Reason: "finished",
		Result: &GameResult{WinnerSeat: s.Winner, Reason: game.ReasonVictory}})
}

// checkActionRoundTrip: the wire form matches the Action schema and decodes back to a without the server's values.
func checkActionRoundTrip(t *testing.T, a game.Action, version int) {
	t.Helper()
	req := map[string]any{"expected_version": version, "action": toWire(a)}
	validate(t, "ActionRequest", req)
	body, _ := json.Marshal(req)
	gotVersion, got, err := DecodeActionRequest(body, a.Seat)
	want := a
	want.Dice, want.StealIndex = [2]int{}, 0
	if err != nil || gotVersion != version || !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip of %s: got %+v (v%d, %v), want %+v", body, got, gotVersion, err, want)
	}
}

func TestEngineOutputMatchesContract(t *testing.T) {
	cov := &coverage{actions: map[string]bool{}, events: map[string]bool{}, legal: map[string]bool{},
		phases: map[string]bool{}}
	for i, players := range []int{3, 4, 3, 4, 4, 3} {
		playAndValidate(t, players, uint64(1000+i), cov)
	}
	enum := func(schema string) []string {
		var out []string
		for _, v := range loadSpec(t).Components.Schemas[schema].Value.Enum {
			out = append(out, v.(string))
		}
		return out
	}
	for _, typ := range enum("ActionType") {
		if !cov.actions[typ] {
			t.Errorf("no game produced action %q", typ)
		}
		if !cov.legal[typ] {
			t.Errorf("no view listed legal action %q", typ)
		}
	}
	for _, ph := range enum("Phase") {
		if !cov.phases[ph] {
			t.Errorf("no game reached phase %q", ph)
		}
	}
	mapping := loadSpec(t).Components.Schemas["GameEvent"].Value.Discriminator.Mapping
	for typ := range mapping {
		if !cov.events[typ] && typ != "game_started" && typ != "auto_played" {
			t.Errorf("no game produced event %q", typ)
		}
	}
	if !cov.redactedSteal || !cov.revealedSteal || !cov.redactedBuy || !cov.revealedBuy {
		t.Errorf("per-recipient redaction not exercised: %+v", cov)
	}
}

// TestRoomEventsMatchContract covers the two event types only the room layer emits.
func TestRoomEventsMatchContract(t *testing.T) {
	validate(t, "GameEvent", game.Event{Type: "game_started"})
	validate(t, "GameEvent", game.Event{Type: "auto_played", Seat: new(2)})
}

// TestActionErrorsAreDeclared maps every GAME-RULES §14 code and checks the result against ErrorCode and §5's
// statuses.
func TestActionErrorsAreDeclared(t *testing.T) {
	declared := map[string]bool{}
	for _, v := range loadSpec(t).Components.Schemas["ErrorCode"].Value.Enum {
		declared[v.(string)] = true
	}
	for _, c := range []game.Code{game.CodeNotYourTurn, game.CodeIllegalAction, game.CodeInvalidLayout,
		game.CodeInvalidDice, game.CodeInvalidRandom, game.CodeInvalidPlacement, game.CodeInsufficientResources,
		game.CodeSupplyEmpty, game.CodeNoPieces, game.CodeDeckEmpty, game.CodeDevLimit, game.CodeInvalidDiscard,
		game.CodeInvalidRobberHex, game.CodeInvalidVictim, game.CodeInvalidTrade, game.CodeTradeLimit, "bogus"} {
		status, code := ActionError(c)
		want := 422
		switch c {
		case game.CodeNotYourTurn:
			want = 403
		case game.CodeInvalidLayout, game.CodeInvalidDice, game.CodeInvalidRandom, "bogus":
			want = 500
		}
		if status != want || !declared[code] {
			t.Errorf("%s -> %d %q, want %d and a declared code", c, status, code, want)
		}
	}
	for _, c := range []string{CodeInvalidArgument, CodeVersionConflict, CodeInternal} {
		if !declared[c] {
			t.Errorf("%q is not in ErrorCode", c)
		}
	}
}

// TestDecoderAgreesWithExamples: the decoder accepts every ActionRequest example and rejects every invalid one, so
// what the schema refuses never reaches the engine.
func TestDecoderAgreesWithExamples(t *testing.T) {
	for _, dir := range []string{"examples", "examples/invalid"} {
		files, _ := filepath.Glob(filepath.Join(contractsDir, dir, "ActionRequest.*.json"))
		if len(files) == 0 {
			t.Fatalf("no ActionRequest examples in %s", dir)
		}
		for _, f := range files {
			body, err := os.ReadFile(f) // #nosec G304 -- test fixture path from a glob
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = DecodeActionRequest(body, 0)
			if invalid := strings.HasSuffix(dir, "invalid"); invalid != (err != nil) {
				t.Errorf("%s: decode error %v, want rejected=%v", filepath.Base(f), err, invalid)
			}
		}
	}
}
