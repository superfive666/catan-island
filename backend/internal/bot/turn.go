package bot

import "github.com/superfive666/catan-island/backend/internal/game"

// supplyEach is the supply's starting count per resource (GAME-RULES §2.3).
const supplyEach = 19

// armyMin is the knight count that can take largest army (GAME-RULES §9).
const armyMin = 3

// closeGoal is how many cards short a settlement or city may be for the bot to save its cards for it.
const closeGoal = 2

// monopolyMin is the fewest cards a monopoly must be expected to take before the bot plays it.
const monopolyMin = 3

func (t *table) act(typ game.ActionType) game.Action {
	return game.Action{Type: typ, Seat: t.seat}
}

func (t *table) legal(typ game.ActionType) (game.LegalAction, bool) {
	for _, la := range t.view.LegalActions {
		if la.Type == typ {
			return la, true
		}
	}
	return game.LegalAction{}, false
}

// setupSettlement takes the best-scoring free vertex (GAME-RULES §1).
func (t *table) setupSettlement(la game.LegalAction) game.Action {
	a := t.act(game.ActPlaceSettlement)
	a.Vertex, _, _ = best(la.Vertices, t.spotScore)
	return a
}

// setupRoad points the road at the best settlement site it opens (GAME-RULES §1).
func (t *table) setupRoad(la game.LegalAction) game.Action {
	a := t.act(game.ActPlaceRoad)
	a.Edge, _, _ = best(la.Edges, t.roadScore)
	return a
}

// freeRoad places a road_building road where it opens the best site (GAME-RULES §8).
func (t *table) freeRoad(la game.LegalAction) game.Action {
	a := t.act(game.ActBuildRoad)
	a.Edge, _, _ = best(la.Edges, t.roadScore)
	return a
}

// preRoll plays a knight when it pays (robber on an own producing hex, or it takes largest army), else rolls.
// The dice are the server's to fill (GAME-RULES §3).
func (t *table) preRoll() game.Action {
	if _, ok := t.legal(game.ActPlayKnight); ok && t.knightPays() {
		return t.act(game.ActPlayKnight)
	}
	return t.act(game.ActRoll)
}

// knightPays: the robber sits on a hex the seat earns from, or one more knight takes largest army (GAME-RULES §9).
func (t *table) knightPays() bool {
	if t.hexIncome(t.view.Board.RobberHex, t.seat) > 0 {
		return true
	}
	k := t.me.KnightsPlayed + 1
	h := t.view.LargestArmySeat
	return k >= armyMin && (h == nil || (*h != t.seat && k > t.view.Players[*h].KnightsPlayed))
}

// main is the build-and-trade step of a turn. Each call returns one action; every action it can return spends a
// card, a piece or the turn's one development play, so a turn always reaches end_turn.
func (t *table) main() game.Action {
	if a, ok := t.playDev(); ok {
		return a
	}
	if a, ok := t.build(); ok {
		return a
	}
	if la, ok := t.legal(game.ActBankTrade); ok {
		if a, ok := t.bankTrade(*la.TradeRates); ok {
			return a
		}
	}
	return t.act(game.ActEndTurn)
}

// build follows the priority settlement > city > road > development card, each only when listed (affordable,
// with a legal target). A road is built only to reach a new site; a card is bought only if it does not set back
// the settlement or city being saved for.
func (t *table) build() (game.Action, bool) {
	if la, ok := t.legal(game.ActBuildSettlement); ok {
		a := t.act(game.ActBuildSettlement)
		a.Vertex, _, _ = best(la.Vertices, t.spotScore)
		return a, true
	}
	if la, ok := t.legal(game.ActBuildCity); ok {
		a := t.act(game.ActBuildCity)
		a.Vertex, _, _ = best(la.Vertices, t.cityScore)
		return a, true
	}
	if la, ok := t.legal(game.ActBuildRoad); ok && t.wantRoad() {
		if e, top, _ := best(la.Edges, t.roadScore); top > 0 {
			a := t.act(game.ActBuildRoad)
			a.Edge = e
			return a, true
		}
	}
	if _, ok := t.legal(game.ActBuyDevCard); ok && !t.cardSetsBack() {
		return t.act(game.ActBuyDevCard), true
	}
	return game.Action{}, false
}

// cardSetsBack reports whether paying for a development card pushes back the first settlement or city goal while
// that goal is within closeGoal cards. A goal further off is not worth hoarding for.
func (t *table) cardSetsBack() bool {
	for _, g := range t.goals() {
		if g.action == game.ActBuildSettlement || g.action == game.ActBuildCity {
			now := missing(g.cost, t.hand).Total()
			return now <= closeGoal && missing(g.cost, t.hand.Minus(costDevCard)).Total() > now
		}
	}
	return false
}

// playDev plays one development card in main when it helps (GAME-RULES §8): a knight as in pre_roll, a monopoly
// on the resource opponents hold most of, an invention for the cards the goals lack, road building whenever held.
func (t *table) playDev() (game.Action, bool) {
	if _, ok := t.legal(game.ActPlayKnight); ok && t.knightPays() {
		return t.act(game.ActPlayKnight), true
	}
	if _, ok := t.legal(game.ActPlayMonopoly); ok {
		if r, n := t.monopolyPick(); n >= monopolyMin {
			a := t.act(game.ActPlayMonopoly)
			a.Resource = r
			return a, true
		}
	}
	if _, ok := t.legal(game.ActPlayInvention); ok {
		if a, b, ok := t.inventionPick(); ok {
			act := t.act(game.ActPlayInvention)
			act.A, act.B = a, b
			return act, true
		}
	}
	if _, ok := t.legal(game.ActPlayRoadBuilding); ok && t.me.PiecesLeft.Roads > 0 {
		return t.act(game.ActPlayRoadBuilding), true
	}
	return game.Action{}, false
}

// monopolyPick is the resource opponents hold most of, and how many they hold. That count is public: every card
// of a resource is in the supply or in some hand (GAME-RULES §2.3, §11).
func (t *table) monopolyPick() (game.Resource, int) {
	i, n, _ := best([]int{0, 1, 2, 3, 4}, func(i int) int { return supplyEach - t.view.Supply[i] - t.hand[i] })
	return game.Resources[i], n
}

// inventionPick takes the first two cards the goals lack, in goal order, that the supply holds; any free slot goes
// to the resource the seat holds fewest of. ok is false only when the supply cannot fill two cards.
func (t *table) inventionPick() (game.Resource, game.Resource, bool) {
	var want []int
	var took game.Hand
	add := func(i int) {
		if len(want) < 2 && t.view.Supply[i] > took[i] {
			want = append(want, i)
			took[i]++
		}
	}
	for _, g := range t.goals() {
		need := missing(g.cost, t.hand)
		for i := range need {
			for range need[i] {
				add(i)
			}
		}
	}
	for len(want) < 2 {
		i, _, ok := best([]int{0, 1, 2, 3, 4}, func(i int) int {
			if t.view.Supply[i] <= took[i] {
				return -1 << 20
			}
			return -t.hand[i] - took[i]
		})
		if !ok || t.view.Supply[i] <= took[i] {
			return "", "", false
		}
		add(i)
	}
	return game.Resources[want[0]], game.Resources[want[1]], true
}

// bankTrade trades towards the first goal that bank trades alone can complete this turn, giving the card it has
// most to spare. Failing that, with more than 7 cards it trades its most plentiful resource for its scarcest so a
// seven costs less. Every bank trade shrinks the hand, so repeated calls end.
func (t *table) bankTrade(rates game.Hand) (game.Action, bool) {
	for _, g := range t.goals() {
		need := missing(g.cost, t.hand)
		if need.Total() == 0 {
			continue
		}
		spare := t.hand.Minus(g.cost)
		trades := 0
		for i := range spare {
			if spare[i] > 0 {
				trades += spare[i] / rates[i]
			}
		}
		if trades < need.Total() {
			continue
		}
		get, _, _ := best([]int{0, 1, 2, 3, 4}, func(i int) int {
			if need[i] > 0 && t.view.Supply[i] > 0 {
				return need[i]
			}
			return -1
		})
		if need[get] == 0 || t.view.Supply[get] == 0 {
			continue
		}
		give, top, _ := best([]int{0, 1, 2, 3, 4}, func(i int) int { return spare[i] - rates[i] })
		if top >= 0 && give != get {
			return t.bankAction(give, get), true
		}
	}
	if t.hand.Total() <= discardAbove {
		return game.Action{}, false
	}
	give, top, _ := best([]int{0, 1, 2, 3, 4}, func(i int) int { return t.hand[i] - rates[i] })
	get, _, _ := best([]int{0, 1, 2, 3, 4}, func(i int) int {
		if i == give || t.view.Supply[i] == 0 {
			return -1 << 20
		}
		return -t.hand[i]
	})
	if top < 0 || get == give || t.view.Supply[get] == 0 {
		return game.Action{}, false
	}
	return t.bankAction(give, get), true
}

func (t *table) bankAction(give, get int) game.Action {
	a := t.act(game.ActBankTrade)
	a.GiveOne, a.GetOne = game.Resources[give], game.Resources[get]
	return a
}
