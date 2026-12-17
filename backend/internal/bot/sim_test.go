package bot

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/superfive666/catan-island/backend/internal/game"
)

// prng is a splitmix64 generator standing in for the server's crypto/rand, so tests are reproducible and the bot
// package never imports math/rand.
type prng struct{ x uint64 }

func (r *prng) next() uint64 {
	r.x += 0x9e3779b97f4a7c15
	z := r.x
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *prng) intn(n int) int { return int(r.next() % uint64(n)) }

func shuffle[T any](r *prng, xs []T) {
	for i := len(xs) - 1; i > 0; i-- {
		j := r.intn(i + 1)
		xs[i], xs[j] = xs[j], xs[i]
	}
}

// newSeededGame draws what the server draws (GAME-RULES §1, §2.2, §8): turn order, a layout re-shuffling tokens
// until NewGame accepts it (the red rule), the deck order and max_rounds.
func newSeededGame(t testing.TB, n int, r *prng) game.State {
	t.Helper()
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	shuffle(r, order)
	var deck []game.DevCard
	for _, c := range []struct {
		card game.DevCard
		n    int
	}{{game.Knight, 14}, {game.VictoryPoint, 5}, {game.RoadBuilding, 2}, {game.Invention, 2}, {game.MonopolyCard, 2}} {
		for range c.n {
			deck = append(deck, c.card)
		}
	}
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
	cfg := game.Config{Players: n, MaxRounds: 20 + r.intn(81)}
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
		s, err := game.NewGame(cfg, order, l, deck)
		if err == nil {
			return s
		}
		if game.ErrorCode(err) != game.CodeInvalidLayout {
			t.Fatal(err)
		}
	}
}

// actorOf is the seat the room would ask next: the first seat owing a discard, a responder still pending, or the
// current player.
func actorOf(s game.State) int {
	if pending := s.DiscardPending(); s.Phase == game.PhaseDiscard {
		return pending[0]
	}
	if s.Trade != nil {
		for _, r := range s.Trade.Responses {
			if r.Response == game.RespPending {
				return r.Seat
			}
		}
		return s.Trade.From
	}
	return s.CurrentSeat
}

// serverFill sets the values the room draws from crypto/rand (GAME-RULES §5, §13): dice, and the steal index from
// the victim's hand size in the current state.
func serverFill(s game.State, a *game.Action, r *prng) {
	switch a.Type {
	case game.ActRoll:
		a.Dice = [2]int{1 + r.intn(6), 1 + r.intn(6)}
	case game.ActMoveRobber:
		a.StealIndex = 0
		if a.Victim >= 0 && a.Victim < len(s.Players) {
			if k := s.Players[a.Victim].Hand.Total(); k > 0 {
				a.StealIndex = r.intn(k)
			}
		}
	}
}

// policy is a decision source the simulator drives; it reports whether it already fell back (after a panic).
type policy func(view game.View, seat int, r *prng) (a game.Action, usedFallback bool)

// simOptions shape one simulated game.
type simOptions struct {
	players     int
	seed        uint64
	decide      policy
	offers      bool // a human-like current seat sometimes proposes, so bot responders answer real offers
	checkHidden bool // per step: the decision ignores everything the seat may not see
	tolerant    bool // like the room's watchdog: a rejected action is replaced by Fallback, which must pass
}

// simResult summarises one game.
type simResult struct {
	final     game.State
	steps     int
	fallbacks int
	accepts   int
	rejects   int
}

// simulate plays one game to game_over. Every action the policy returns goes through game.Apply; any rejection
// fails the test, which is what proves the policy legal in every phase it reaches.
func simulate(t *testing.T, o simOptions) simResult {
	t.Helper()
	r := &prng{x: o.seed}
	s := newSeededGame(t, o.players, r)
	var res simResult
	limit := (s.Config.MaxRounds + 1) * o.players * 400
	for ; s.Phase != game.PhaseGameOver; res.steps++ {
		if res.steps > limit {
			t.Fatalf("seed %d: no game_over after %d steps (round %d, phase %s)", o.seed, res.steps, s.Round, s.Phase)
		}
		if o.offers && s.Trade == nil && s.Phase == game.PhaseMain && r.intn(6) == 0 {
			if next, ok := humanOffer(s, r); ok {
				s = next
				continue
			}
		}
		seat := actorOf(s)
		view := game.ViewFor(s, seat)
		a, fell := o.decide(view, seat, r)
		if fell {
			res.fallbacks++
		}
		checkNeverInitiates(t, a)
		if o.checkHidden && res.steps%7 == 0 {
			checkHiddenIgnored(t, s, seat)
		}
		if a.Type == game.ActRespondTrade {
			if a.Response == game.RespAccept {
				res.accepts++
			} else {
				res.rejects++
			}
		}
		serverFill(s, &a, r)
		next, _, err := game.Apply(s, a)
		if err != nil && o.tolerant {
			res.fallbacks++
			a = Fallback(view, seat)
			serverFill(s, &a, r)
			next, _, err = game.Apply(s, a)
		}
		if err != nil {
			t.Fatalf("seed %d step %d: seat %d in %s: %+v rejected: %v", o.seed, res.steps, seat, s.Phase, a, err)
		}
		s = next
	}
	res.final = s
	return res
}

// humanOffer has the current seat propose one held card for one card of another resource, as a human would.
func humanOffer(s game.State, r *prng) (game.State, bool) {
	seat := s.CurrentSeat
	h := s.Players[seat].Hand
	if h.Total() == 0 || s.ProposalsMade >= 5 {
		return s, false
	}
	gi := r.intn(5)
	for h[gi] == 0 {
		gi = (gi + 1) % 5
	}
	wi := (gi + 1 + r.intn(4)) % 5
	a := game.Action{Type: game.ActProposeTrade, Seat: seat, Give: game.Counts{game.Resources[gi]: 1},
		Get: game.Counts{game.Resources[wi]: 1}}
	next, _, err := game.Apply(s, a)
	return next, err == nil
}

// checkNeverInitiates: bots never propose and never counter (GAME-RULES §6.2).
func checkNeverInitiates(t *testing.T, a game.Action) {
	t.Helper()
	if a.Type == game.ActProposeTrade || a.Type == game.ActConfirmTrade ||
		(a.Type == game.ActRespondTrade && a.Response != game.RespAccept && a.Response != game.RespReject) {
		t.Fatalf("bot initiated a trade: %+v", a)
	}
}

// checkHiddenIgnored: Decide's answer is a function of the seat's view alone (GAME-RULES §11, §13). Scrambling
// what the seat may not see (other hands' composition, other dev cards, the deck order) never changes it; nor does
// a JSON round trip of the view, and calling twice gives the same action.
func checkHiddenIgnored(t *testing.T, s game.State, seat int) {
	t.Helper()
	view := game.ViewFor(s, seat)
	want := Decide(view, seat)
	if got := Decide(game.ViewFor(scrambleHidden(s, seat), seat), seat); !reflect.DeepEqual(got, want) {
		t.Fatalf("seat %d decision depends on hidden information: %+v vs %+v", seat, got, want)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var back game.View
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if got := Decide(back, seat); !reflect.DeepEqual(got, want) {
		t.Fatalf("decision changed across a JSON round trip: %+v vs %+v", got, want)
	}
	if got := Decide(view, seat); !reflect.DeepEqual(got, want) {
		t.Fatalf("decision is not deterministic: %+v vs %+v", got, want)
	}
}

// scrambleHidden rotates every other seat's hand composition (same total), flips their dev card types and reverses
// the deck. It writes to copies only.
func scrambleHidden(s game.State, seat int) game.State {
	x := s
	x.Players = append([]game.Player(nil), s.Players...)
	for i := range x.Players {
		if i == seat {
			continue
		}
		h := x.Players[i].Hand
		x.Players[i].Hand = game.Hand{h[4], h[0], h[1], h[2], h[3]}
		cards := append([]game.HeldCard(nil), s.Players[i].DevCards...)
		for k := range cards {
			cards[k].Card = game.VictoryPoint
			if s.Players[i].DevCards[k].Card == game.VictoryPoint {
				cards[k].Card = game.Knight
			}
			cards[k].BoughtThisTurn = !cards[k].BoughtThisTurn
		}
		x.Players[i].DevCards = cards
	}
	x.DevDeck = append([]game.DevCard(nil), s.DevDeck...)
	for i, j := 0, len(x.DevDeck)-1; i < j; i, j = i+1, j-1 {
		x.DevDeck[i], x.DevDeck[j] = x.DevDeck[j], x.DevDeck[i]
	}
	return x
}

func decidePolicy(view game.View, seat int, _ *prng) (game.Action, bool) {
	return Decide(view, seat), false
}

func fallbackPolicy(view game.View, seat int, _ *prng) (game.Action, bool) {
	return Fallback(view, seat), true
}

// gamesPerSize is how many seeded games each property test plays per player count.
const gamesPerSize = 100

// TestBotGamesAreLegal: seeded games with every seat driven by Decide, 3 and 4 players, from setup to game_over.
// The engine never rejects a bot action (no illegal_action, not_your_turn or any other code), in any phase.
// GAME-RULES §1, §3, §5, §6.1, §7, §8, §10; ARCHITECTURE §9.
func TestBotGamesAreLegal(t *testing.T) {
	for _, n := range []int{3, 4} {
		wins := 0
		for g := range gamesPerSize {
			res := simulate(t, simOptions{players: n, seed: uint64(1000*n + g), decide: decidePolicy, checkHidden: true})
			if res.fallbacks != 0 {
				t.Fatalf("Decide needed the fallback %d times", res.fallbacks)
			}
			if res.final.Winner >= 0 && res.final.VP(res.final.Winner) >= 10 {
				wins++
			}
		}
		// The bots must actually play the game, not just stall to the round cap.
		if wins < gamesPerSize*9/10 {
			t.Errorf("%d players: only %d/%d games ended by a 10 VP win", n, wins, gamesPerSize)
		}
		t.Logf("%d players: %d/%d games won at 10 VP", n, wins, gamesPerSize)
	}
}

// TestBotAnswersOffers: as above, but the current seat sometimes proposes a 1:1 trade the way a human would, so bot
// responders answer real offers and an auto-played proposer cancels. Every answer is legal and is accept or
// reject, never a counter. GAME-RULES §6.2.
func TestBotAnswersOffers(t *testing.T) {
	accepts, rejects := 0, 0
	for _, n := range []int{3, 4} {
		for g := range gamesPerSize / 2 {
			res := simulate(t, simOptions{players: n, seed: uint64(5000*n + g), decide: decidePolicy, offers: true})
			accepts += res.accepts
			rejects += res.rejects
		}
	}
	if accepts == 0 || rejects == 0 {
		t.Fatalf("accepts %d, rejects %d: both answers should occur", accepts, rejects)
	}
	t.Logf("trade answers: %d accept, %d reject", accepts, rejects)
}

// TestFallbackGamesAreLegal: games played by Fallback alone reach game_over (at the round cap, since it never
// builds) without one rejection: setup, discards, robber moves, rolls and end_turn all have a legal fallback.
// ARCHITECTURE §6.1.
func TestFallbackGamesAreLegal(t *testing.T) {
	for _, n := range []int{3, 4} {
		for g := range 20 {
			simulate(t, simOptions{players: n, seed: uint64(9000*n + g), decide: fallbackPolicy, offers: true})
		}
	}
}

// faultyDecide misbehaves on purpose: it panics, returns junk, or plays a listed action with an illegal target.
// Like the room's watchdog, it recovers a panic with Fallback; the simulator replaces a rejected action with
// Fallback and requires the engine to accept that. ARCHITECTURE §6.1.
func faultyDecide(view game.View, seat int, r *prng) (a game.Action, fell bool) {
	defer func() {
		if p := recover(); p != nil {
			a, fell = Fallback(view, seat), true
		}
	}()
	switch r.intn(8) {
	case 0:
		panic(fmt.Sprintf("injected fault at seat %d", seat))
	case 1:
		return game.Action{Type: game.ActBuildCity, Seat: seat, Vertex: r.intn(game.NumVertices)}, false
	case 2:
		return game.Action{Type: game.ActMoveRobber, Seat: seat, Hex: view.Board.RobberHex}, false
	case 3:
		return game.Action{Type: game.ActDiscard, Seat: (seat + 1) % len(view.Players)}, false
	}
	return Decide(view, seat), false
}

// TestFaultInjectedGamesFinish: with Decide panicking or returning junk, Fallback still finishes every game, in
// every phase including road_building. ARCHITECTURE §6.1.
func TestFaultInjectedGamesFinish(t *testing.T) {
	for _, n := range []int{3, 4} {
		fallbacks := 0
		for g := range 30 {
			res := simulate(t, simOptions{players: n, seed: uint64(7000*n + g), decide: faultyDecide, tolerant: true})
			fallbacks += res.fallbacks
		}
		if fallbacks == 0 {
			t.Fatal("no fault was injected")
		}
	}
}
