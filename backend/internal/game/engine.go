package game

import (
	"fmt"
	"slices"
)

// Rule constants (GAME-RULES §1, §2.3, §8, §9, §10); contracts/island.json carries the same numbers for clients.
const (
	minPlayers      = 3
	maxPlayers      = 4
	minMaxRounds    = 20
	maxMaxRounds    = 100
	supplyEach      = 19
	roadPieces      = 15
	settlementPiece = 5
	cityPieces      = 4
	winVP           = 10
	discardAbove    = 7
	longestMin      = 5
	armyMin         = 3
	proposalLimit   = 5
	responseLimit   = 3
	maxTradeCount   = 19
	freeRoadCount   = 2
)

// Official compositions (GAME-RULES §2.2, §8).
var (
	terrainCounts = map[Terrain]int{Forest: 4, Pasture: 4, Fields: 4, Hills: 3, Mountains: 3, Desert: 1}
	tokenSet      = []int{2, 3, 3, 4, 4, 5, 5, 6, 6, 8, 8, 9, 9, 10, 10, 11, 11, 12}
	portCounts    = map[PortType]int{GenericPort: 4, "brick": 1, "lumber": 1, "wool": 1, "grain": 1, "ore": 1}
	deckCounts    = map[DevCard]int{Knight: 14, VictoryPoint: 5, RoadBuilding: 2, Invention: 2, MonopolyCard: 2}
)

// Init is everything NewGame takes: the stored init params a replay starts from (GAME-RULES §13).
type Init struct {
	Config    Config      `json:"config"`
	TurnOrder []int       `json:"turn_order"`
	Layout    BoardLayout `json:"layout"`
	DevDeck   []DevCard   `json:"dev_deck"`
}

// NewGame validates the server-drawn inputs and returns the initial state in setup_settlement (GAME-RULES §1).
// A layout breaking §2.2 fails with CodeInvalidLayout; any other bad input with ErrInvalidInit.
func NewGame(cfg Config, turnOrder []int, layout BoardLayout, devDeck []DevCard) (State, error) {
	if err := validateInit(cfg, turnOrder, devDeck); err != nil {
		return State{}, err
	}
	if err := validateLayout(layout); err != nil {
		return State{}, err
	}
	s := State{
		Config:         cfg,
		Layout:         layout,
		TurnOrder:      slices.Clone(turnOrder),
		Phase:          PhaseSetupSettlement,
		CurrentSeat:    turnOrder[0],
		LastSettlement: -1,
		DevDeck:        slices.Clone(devDeck),
		Robber:         slices.Index(layout.Terrain[:], Desert),
		LongestRoute:   noSeat,
		LargestArmy:    noSeat,
		Winner:         noSeat,
	}
	for i := range s.Supply {
		s.Supply[i] = supplyEach
	}
	for i := range s.Roads {
		s.Roads[i] = noSeat
	}
	for seat := range cfg.Players {
		s.Players = append(s.Players, Player{Seat: seat, DevCards: []HeldCard{}, RoadsLeft: roadPieces,
			SettlementsLeft: settlementPiece, CitiesLeft: cityPieces})
	}
	return s, nil
}

func validateInit(cfg Config, turnOrder []int, devDeck []DevCard) error {
	if cfg.Players < minPlayers || cfg.Players > maxPlayers {
		return fmt.Errorf("%w: %d players", ErrInvalidInit, cfg.Players)
	}
	if cfg.MaxRounds < minMaxRounds || cfg.MaxRounds > maxMaxRounds {
		return fmt.Errorf("%w: max_rounds %d", ErrInvalidInit, cfg.MaxRounds)
	}
	seats := make([]int, cfg.Players)
	for i := range seats {
		seats[i] = i
	}
	if !isPermutation(seats, turnOrder) {
		return fmt.Errorf("%w: turn order %v", ErrInvalidInit, turnOrder)
	}
	if !hasCounts(devDeck, deckCounts) {
		return fmt.Errorf("%w: development deck composition", ErrInvalidInit)
	}
	return nil
}

// validateLayout enforces GAME-RULES §2.2: terrain, token and port compositions, the desert's 0 token and the
// red rule.
func validateLayout(l BoardLayout) error {
	if !hasCounts(l.Terrain[:], terrainCounts) || !hasCounts(l.Port[:], portCounts) {
		return fail(CodeInvalidLayout, "terrain or port composition")
	}
	var tokens []int
	for h, t := range l.Terrain {
		switch {
		case t == Desert && l.Token[h] != 0:
			return fail(CodeInvalidLayout, "desert hex %d has token %d", h, l.Token[h])
		case t != Desert:
			tokens = append(tokens, l.Token[h])
		}
	}
	if !isPermutation(tokenSet, tokens) {
		return fail(CodeInvalidLayout, "number tokens %v", l.Token)
	}
	for h := range NumHexes {
		for _, n := range isle.hexNeighbors[h] {
			if isRed(l.Token[h]) && isRed(l.Token[n]) {
				return fail(CodeInvalidLayout, "red tokens on adjacent hexes %d and %d", h, n)
			}
		}
	}
	return nil
}

func isRed(token int) bool { return token == 6 || token == 8 }

// hasCounts reports whether items holds exactly want[k] of every key k and nothing else.
func hasCounts[T comparable](items []T, want map[T]int) bool {
	got := map[T]int{}
	for _, it := range items {
		got[it]++
	}
	if len(got) != len(want) {
		return false
	}
	for k, n := range want {
		if got[k] != n {
			return false
		}
	}
	return true
}

func isPermutation[T comparable](want, got []T) bool {
	if len(want) != len(got) {
		return false
	}
	seen := map[T]int{}
	for _, v := range want {
		seen[v]++
	}
	for _, v := range got {
		if seen[v] == 0 {
			return false
		}
		seen[v]--
	}
	return true
}

// tx is one Apply in progress: a private copy of the state plus the events produced so far.
type tx struct {
	s      State
	events []Event
}

func (t *tx) emit(ev Event) { t.events = append(t.events, ev) }

func (t *tx) player(seat int) *Player { return &t.s.Players[seat] }

// Apply validates and applies a, returning the new state and its events. s is never mutated; on error the returned
// state is s unchanged and there are no events (GAME-RULES §13, §14).
func Apply(s State, a Action) (State, []Event, error) {
	if err := checkActor(s, a); err != nil {
		return s, nil, err
	}
	t := &tx{s: s.clone()}
	if err := t.dispatch(a); err != nil {
		return s, nil, err
	}
	t.checkWin()
	t.s.Version++
	return t.s, t.events, nil
}

// checkActor enforces "who may act" (GAME-RULES §3): the current player, except every seat in discard_pending
// during discard and the responders while an offer is pending. Then the phase matrix decides legality.
func checkActor(s State, a Action) error {
	if s.Phase == PhaseGameOver {
		return fail(CodeIllegalAction, "game is over")
	}
	if a.Seat < 0 || a.Seat >= len(s.Players) {
		return fail(CodeNotYourTurn, "no seat %d", a.Seat)
	}
	switch {
	case s.Phase == PhaseDiscard:
		if s.Players[a.Seat].MustDiscard == 0 {
			return fail(CodeNotYourTurn, "seat %d owes no discard", a.Seat)
		}
		if a.Type != ActDiscard {
			return fail(CodeIllegalAction, "%s during discard", a.Type)
		}
		return nil
	case a.Type == ActRespondTrade && s.Trade != nil && a.Seat != s.Trade.From:
		return nil
	case a.Seat != s.CurrentSeat:
		return fail(CodeNotYourTurn, "seat %d, current is %d", a.Seat, s.CurrentSeat)
	case s.Trade != nil:
		if a.Type != ActConfirmTrade && a.Type != ActCancelTrade {
			return fail(CodeIllegalAction, "%s while an offer is pending", a.Type)
		}
		return nil
	case !slices.Contains(phaseActions[s.Phase], a.Type):
		return fail(CodeIllegalAction, "%s in phase %s", a.Type, s.Phase)
	}
	return nil
}

// phaseActions is the legality matrix of GAME-RULES §3 for the current player with no offer pending.
var phaseActions = map[Phase][]ActionType{
	PhaseSetupSettlement: {ActPlaceSettlement},
	PhaseSetupRoad:       {ActPlaceRoad},
	PhasePreRoll:         {ActRoll, ActPlayKnight, ActPlayMonopoly, ActPlayRoadBuilding, ActPlayInvention},
	PhaseMoveRobber:      {ActMoveRobber},
	PhaseRoadBuilding:    {ActBuildRoad},
	PhaseMain: {ActBuildRoad, ActBuildSettlement, ActBuildCity, ActBuyDevCard, ActPlayKnight, ActPlayMonopoly,
		ActPlayRoadBuilding, ActPlayInvention, ActBankTrade, ActProposeTrade, ActEndTurn},
}

func (t *tx) dispatch(a Action) error {
	switch a.Type {
	case ActPlaceSettlement:
		return t.placeSetupSettlement(a.Vertex)
	case ActPlaceRoad:
		return t.placeSetupRoad(a.Edge)
	case ActRoll:
		return t.roll(a.Dice)
	case ActDiscard:
		return t.discard(a.Seat, a.Cards)
	case ActMoveRobber:
		return t.moveRobber(a.Hex, a.Victim, a.StealIndex)
	case ActBuildRoad:
		return t.buildRoad(a.Edge)
	case ActBuildSettlement:
		return t.buildSettlement(a.Vertex)
	case ActBuildCity:
		return t.buildCity(a.Vertex)
	case ActBuyDevCard:
		return t.buyDevCard()
	case ActPlayKnight, ActPlayMonopoly, ActPlayRoadBuilding, ActPlayInvention:
		return t.playDev(a)
	case ActBankTrade:
		return t.bankTrade(a.GiveOne, a.GetOne)
	case ActProposeTrade:
		return t.proposeTrade(a.Give, a.Get)
	case ActRespondTrade:
		return t.respondTrade(a)
	case ActConfirmTrade:
		return t.confirmTrade(a.Target)
	case ActCancelTrade:
		return t.cancelTrade()
	case ActEndTurn:
		t.endTurn()
		return nil
	}
	return fail(CodeIllegalAction, "unknown action %q", a.Type)
}

// Replay folds an action log over NewGame(in) (GAME-RULES §13). The server replays every finished game and
// requires the result to equal the live state byte-for-byte before writing records.
func Replay(in Init, actions []Action) (State, error) {
	s, err := NewGame(in.Config, in.TurnOrder, in.Layout, in.DevDeck)
	if err != nil {
		return State{}, err
	}
	for i, a := range actions {
		next, _, err := Apply(s, a)
		if err != nil {
			return State{}, fmt.Errorf("replay action %d (%s by seat %d): %w", i+1, a.Type, a.Seat, err)
		}
		s = next
	}
	return s, nil
}
