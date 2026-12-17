package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// actorOf is the seat expected to act next: the first seat owing a discard, a responder still pending, or the
// current player.
func actorOf(s State) int {
	if pending := s.DiscardPending(); s.Phase == PhaseDiscard {
		return pending[0]
	}
	if s.Trade != nil {
		for _, r := range s.Trade.Responses {
			if r.Response == RespPending {
				return r.Seat
			}
		}
		return s.Trade.From
	}
	return s.CurrentSeat
}

// priority orders the driver's preferences so games progress towards a winner.
var priority = []ActionType{
	ActPlaceSettlement, ActPlaceRoad, ActDiscard, ActMoveRobber, ActRespondTrade, ActConfirmTrade, ActCancelTrade,
	ActBuildCity, ActBuildSettlement, ActPlayKnight, ActPlayMonopoly, ActPlayInvention, ActPlayRoadBuilding,
	ActBuildRoad, ActBuyDevCard, ActBankTrade, ActProposeTrade, ActRoll, ActEndTurn,
}

// driverAction picks one action for seat from LegalActions only, filling in the server-drawn values from r. Every
// action it returns must be accepted: LegalActions promises that each listed type has a legal target.
func driverAction(s State, seat int, r *prng) Action {
	las := LegalActions(s, seat)
	slices.SortStableFunc(las, func(a, b LegalAction) int {
		return slices.Index(priority, a.Type) - slices.Index(priority, b.Type)
	})
	la := las[0]
	// Mix things up: sometimes take a later option (never skipping the mandatory pre_roll roll forever).
	if len(las) > 1 && r.intn(4) == 0 {
		la = las[1+r.intn(len(las)-1)]
	}
	a := Action{Type: la.Type, Seat: seat}
	p := s.Players[seat]
	switch la.Type {
	case ActPlaceSettlement, ActBuildSettlement, ActBuildCity:
		a.Vertex = la.Vertices[r.intn(len(la.Vertices))]
	case ActPlaceRoad, ActBuildRoad:
		a.Edge = la.Edges[r.intn(len(la.Edges))]
	case ActRoll:
		a.Dice = [2]int{1 + r.intn(6), 1 + r.intn(6)}
	case ActDiscard:
		a.Cards = randomCards(p.Hand, la.Discard, r).Counts()
	case ActMoveRobber:
		tg := la.RobberTargets[r.intn(len(la.RobberTargets))]
		a.Hex, a.Victim = tg.Hex, noSeat
		if len(tg.Victims) > 0 {
			a.Victim = tg.Victims[r.intn(len(tg.Victims))]
			if k := s.Players[a.Victim].Hand.Total(); k > 0 {
				a.StealIndex = r.intn(k)
			}
		}
	case ActPlayMonopoly:
		a.Resource = Resources[r.intn(5)]
	case ActPlayInvention:
		a.A, a.B = inventionPick(s.Supply, r)
	case ActBankTrade:
		a.GiveOne, a.GetOne = bankPick(s, seat, la.TradeRates, r)
	case ActProposeTrade:
		a.Give, a.Get = proposePick(p.Hand, r)
	case ActRespondTrade:
		a.Response = RespReject
		switch {
		case p.Hand.Covers(s.Trade.Get) && r.intn(2) == 0:
			a.Response = RespAccept
		case p.Hand.Total() > 0 && r.intn(3) == 0:
			a.Response = RespCounter
			a.Get, a.Give = proposePick(p.Hand, r)
		}
	case ActConfirmTrade:
		a.Target = la.Seats[r.intn(len(la.Seats))]
	}
	return a
}

func randomCards(h Hand, n int, r *prng) Hand {
	var out Hand
	for range n {
		left := h.Minus(out)
		out = out.Plus(one(cardAt(left, r.intn(left.Total())), 1))
	}
	return out
}

func inventionPick(supply Hand, r *prng) (Resource, Resource) {
	for {
		a, b := Resources[r.intn(5)], Resources[r.intn(5)]
		if supply.Covers(one(a, 1).Plus(one(b, 1))) {
			return a, b
		}
	}
}

func bankPick(s State, seat int, rates *Hand, r *prng) (Resource, Resource) {
	for {
		i, k := r.intn(5), r.intn(5)
		if i != k && s.Players[seat].Hand[i] >= rates[i] && s.Supply[k] > 0 {
			return Resources[i], Resources[k]
		}
	}
}

// proposePick offers one held card for one card of another resource.
func proposePick(h Hand, r *prng) (Counts, Counts) {
	g := cardAt(h, r.intn(h.Total()))
	w := Resources[r.intn(5)]
	for w == g {
		w = Resources[r.intn(5)]
	}
	return Counts{g: 1}, Counts{w: 1}
}

// playRandomGame plays one seeded game to game_over and returns its init and action log.
func playRandomGame(t *testing.T, n int, seed uint64) (Init, []Action, State) {
	t.Helper()
	in := testInit(n, seed)
	r := &prng{x: seed * 7919}
	shuffle(r, in.TurnOrder)
	shuffle(r, in.DevDeck)
	in.Config.MaxRounds = minMaxRounds + r.intn(maxMaxRounds-minMaxRounds+1)
	s, err := NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
	if err != nil {
		t.Fatal(err)
	}
	var log []Action
	for step := 0; s.Phase != PhaseGameOver; step++ {
		if step > 50000 {
			t.Fatalf("seed %d: no game_over after %d actions (phase %s, round %d)", seed, step, s.Phase, s.Round)
		}
		a := driverAction(s, actorOf(s), r)
		next, _, err := Apply(s, a)
		if err != nil {
			t.Fatalf("seed %d step %d: listed action %s rejected: %v\naction %s", seed, step, a.Type, err,
				toJSON(t, a))
		}
		assertConserved(t, next)
		log = append(log, a)
		s = next
	}
	return in, log, s
}

// TestReplayReproducesState plays seeded games for 3 and 4 seats to game_over through LegalActions only, then
// replays each stored log from its init and requires byte-identical state JSON (GAME-RULES §13). The log is
// round-tripped through JSON first, as the server stores it.
func TestReplayReproducesState(t *testing.T) {
	games := 60
	if testing.Short() {
		games = 10
	}
	for _, n := range []int{3, 4} {
		for seed := uint64(1); seed <= uint64(games); seed++ {
			t.Run(fmt.Sprintf("%dp-seed%d", n, seed), func(t *testing.T) {
				in, log, final := playRandomGame(t, n, seed)
				stored := roundTrip(t, in, log)
				got, err := Replay(stored.Init, stored.Log)
				if err != nil {
					t.Fatal(err)
				}
				if toJSON(t, got) != toJSON(t, final) {
					t.Fatalf("replay differs from the live state")
				}
				if final.Winner == noSeat {
					t.Fatalf("game_over without a winner")
				}
			})
		}
	}
}

type storedGame struct {
	Init Init     `json:"init"`
	Log  []Action `json:"log"`
}

func roundTrip(t *testing.T, in Init, log []Action) storedGame {
	t.Helper()
	var out storedGame
	if err := json.Unmarshal([]byte(toJSON(t, storedGame{Init: in, Log: log})), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestStateJSONRoundTrip: a stored state_json decodes back to the identical state, so games resume after restart.
func TestStateJSONRoundTrip(t *testing.T) {
	_, _, s := playRandomGame(t, 4, 3)
	var back State
	if err := json.Unmarshal([]byte(toJSON(t, s)), &back); err != nil {
		t.Fatal(err)
	}
	if toJSON(t, back) != toJSON(t, s) {
		t.Fatal("state JSON does not round-trip")
	}
}

func TestReplayRejectsIllegalLog(t *testing.T) {
	in := testInit(3, 1)
	if _, err := Replay(in, []Action{act(0, ActEndTurn)}); ErrorCode(err) != CodeIllegalAction {
		t.Fatalf("illegal log replayed: %v", err)
	}
	in.TurnOrder = []int{0, 0, 1}
	if _, err := Replay(in, nil); !errors.Is(err, ErrInvalidInit) {
		t.Fatalf("bad init replayed: %v", err)
	}
}

// TestApplyIsDeterministic: the same state and action always give the same result (GAME-RULES §13).
func TestApplyIsDeterministic(t *testing.T) {
	in, log, _ := playRandomGame(t, 4, 9)
	s, err := NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range log[:min(len(log), 400)] {
		x, ex, _ := Apply(s, a)
		y, ey, _ := Apply(s, a)
		if toJSON(t, x) != toJSON(t, y) || toJSON(t, ex) != toJSON(t, ey) {
			t.Fatalf("action %d: two applies differ", i)
		}
		s = x
	}
}
