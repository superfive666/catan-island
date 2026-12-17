package bot

import "github.com/superfive666/catan-island/backend/internal/game"

// leadMargin: the bot never trades with a proposer this close to the 10 VP win (ARCHITECTURE §9).
const leadMargin = 2

// winVP is the victory target (GAME-RULES §10).
const winVP = 10

// moveRobber blocks the opponent with the highest public VP (ties: earliest in turn order) on the hex they earn
// most from, avoiding hexes the bot earns from, and steals from them (ARCHITECTURE §9). Only targets the view lists
// are used. When the leader cannot be hit without hurting the bot, it hits whoever earns most there instead. The
// server fills steal_index (GAME-RULES §5).
func (t *table) moveRobber(la game.LegalAction) game.Action {
	leader := t.leader()
	targets := la.RobberTargets
	score := func(i int) int {
		tg := targets[i]
		if t.hexIncome(tg.Hex, t.seat) > 0 {
			return -1
		}
		lead := 0
		if leader != noSeat {
			lead = t.hexIncome(tg.Hex, leader)
		}
		others := 0
		for _, v := range tg.Victims {
			others += t.hexIncome(tg.Hex, v)
		}
		return lead*100 + others
	}
	idx := make([]int, len(targets))
	for i := range idx {
		idx[i] = i
	}
	i, _, _ := best(idx, score)
	a := t.act(game.ActMoveRobber)
	a.Hex, a.Victim = targets[i].Hex, t.victim(targets[i].Victims, leader)
	return a
}

// leader is the opponent with the highest public VP, earliest in turn order on ties, or noSeat.
func (t *table) leader() int {
	lead, top := noSeat, -1
	for _, s := range t.view.TurnOrder {
		if s != t.seat && t.view.Players[s].PublicVP > top {
			lead, top = s, t.view.Players[s].PublicVP
		}
	}
	return lead
}

// victim is the leader if eligible, else the eligible seat holding most cards (first on ties), else -1.
func (t *table) victim(victims []int, leader int) int {
	if len(victims) == 0 {
		return noSeat
	}
	for _, v := range victims {
		if v == leader {
			return v
		}
	}
	v, _, _ := best(victims, func(s int) int { return t.view.Players[s].ResourceCount })
	return v
}

// discard drops n cards (GAME-RULES §5), keeping the costliest build the hand covers that still fits in what is
// left, and otherwise dropping the most plentiful resource first (ARCHITECTURE §9).
func (t *table) discard(n int) game.Action {
	var keep game.Hand
	for _, c := range []game.Hand{costCity, costSettlement, costDevCard, costRoad} {
		if t.hand.Covers(c) && c.Total() <= t.hand.Total()-n {
			keep = c
			break
		}
	}
	var drop game.Hand
	for range n {
		left := t.hand.Minus(drop)
		i, top, _ := best([]int{0, 1, 2, 3, 4}, func(i int) int { return left[i] - keep[i] })
		if top <= 0 {
			i, _, _ = best([]int{0, 1, 2, 3, 4}, func(i int) int { return left[i] })
		}
		drop[i]++
	}
	a := t.act(game.ActDiscard)
	a.Cards = drop.Counts()
	return a
}

// respond answers the open offer: accept only if the bot holds what is asked, the proposer is not within reach of
// winning, and the trade brings a goal closer (or covers more of the goals without shrinking the hand). It never
// counters (GAME-RULES §6.2).
func (t *table) respond() game.Action {
	a := t.act(game.ActRespondTrade)
	a.Response = game.RespReject
	if t.accepts(t.view.PendingTrade) {
		a.Response = game.RespAccept
	}
	return a
}

func (t *table) accepts(tr *game.TradeView) bool {
	if tr == nil || tr.FromSeat < 0 || tr.FromSeat >= len(t.view.Players) {
		return false
	}
	gets, gives := handOf(tr.Give), handOf(tr.Get) // the offer is written from the proposer's side
	if !t.hand.Covers(gives) || t.view.Players[tr.FromSeat].PublicVP >= winVP-leadMargin {
		return false
	}
	goals := t.goals()
	before, after := t.hand, t.hand.Minus(gives).Plus(gets)
	db, da := minDistance(goals, before), minDistance(goals, after)
	switch {
	case db < 0:
		return false
	case da < db:
		return true
	case da == db:
		return after.Total() >= before.Total() && handScore(goals, after) > handScore(goals, before)
	}
	return false
}
