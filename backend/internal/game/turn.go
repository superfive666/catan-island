package game

import "slices"

// roll applies server-drawn dice (GAME-RULES §3): production on n ≠ 7, the robber sequence on 7.
func (t *tx) roll(d [2]int) error {
	if d[0] < 1 || d[0] > 6 || d[1] < 1 || d[1] > 6 {
		return fail(CodeInvalidDice, "dice %v", d)
	}
	seat := t.s.CurrentSeat
	t.s.LastDice = ptr(d)
	t.emit(Event{Type: EvDiceRolled, Seat: ptr(seat), Dice: ptr(d)})
	if n := d[0] + d[1]; n != 7 {
		t.produce(n)
		t.s.Phase = PhaseMain
		return nil
	}
	t.s.ResumePhase = PhaseMain
	for i := range t.s.Players {
		if p := t.player(i); p.Hand.Total() > discardAbove {
			p.MustDiscard = p.Hand.Total() / 2
		}
	}
	t.s.Phase = PhaseMoveRobber
	if len(t.s.DiscardPending()) > 0 {
		t.s.Phase = PhaseDiscard
	}
	return nil
}

// produce pays out token n with the shortage rule, resolved per resource (GAME-RULES §4).
func (t *tx) produce(n int) {
	earned := make([]Hand, len(t.s.Players))
	for h, tok := range t.s.Layout.Token {
		r, ok := terrainResource[t.s.Layout.Terrain[h]]
		if tok != n || h == t.s.Robber || !ok {
			continue
		}
		for _, v := range isle.Hexes[h].Vertices {
			switch b := t.s.Buildings[v]; b.Kind {
			case Settlement:
				earned[b.Seat] = earned[b.Seat].Plus(one(r, 1))
			case City:
				earned[b.Seat] = earned[b.Seat].Plus(one(r, 2))
			}
		}
	}
	for i, r := range Resources {
		total, earners := 0, 0
		for _, e := range earned {
			total += e[i]
			if e[i] > 0 {
				earners++
			}
		}
		switch {
		case total <= t.s.Supply[i]:
		case earners == 1:
			for seat := range earned {
				earned[seat][i] = min(earned[seat][i], t.s.Supply[i])
			}
		default:
			for seat := range earned {
				earned[seat][i] = 0
			}
			t.emit(Event{Type: EvProduced, Resource: r, Reason: ReasonShortage})
		}
	}
	for seat, e := range earned {
		if e.Total() == 0 {
			continue
		}
		t.s.Supply = t.s.Supply.Minus(e)
		t.player(seat).Hand = t.player(seat).Hand.Plus(e)
		t.emit(Event{Type: EvProduced, Seat: ptr(seat), Cards: e.Counts()})
	}
}

// discard applies one pending seat's discard of exactly ⌊hand/2⌋ cards it holds (GAME-RULES §5).
func (t *tx) discard(seat int, cards Counts) error {
	p := t.player(seat)
	h, ok := handOf(cards, false)
	if !ok || h.Total() != p.MustDiscard || !p.Hand.Covers(h) {
		return fail(CodeInvalidDiscard, "seat %d must discard %d held cards", seat, p.MustDiscard)
	}
	p.Hand = p.Hand.Minus(h)
	p.MustDiscard = 0
	t.s.Supply = t.s.Supply.Plus(h)
	t.emit(Event{Type: EvDiscarded, Seat: ptr(seat), Cards: h.Counts()})
	if len(t.s.DiscardPending()) == 0 {
		t.s.Phase = PhaseMoveRobber
	}
	return nil
}

// robberVictims lists the opponents of seat with a building touching hex, in seat order (GAME-RULES §5).
func (s State) robberVictims(seat, hex int) []int {
	var out []int
	for p := range s.Players {
		if p == seat {
			continue
		}
		for _, v := range isle.Hexes[hex].Vertices {
			if s.owns(p, v) {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// moveRobber moves the robber and steals the victim's card at stealIndex in canonical order (GAME-RULES §5).
func (t *tx) moveRobber(hex, victim, stealIndex int) error {
	if hex < 0 || hex >= NumHexes || hex == t.s.Robber {
		return fail(CodeInvalidRobberHex, "hex %d (robber on %d)", hex, t.s.Robber)
	}
	seat := t.s.CurrentSeat
	victims := t.s.robberVictims(seat, hex)
	if (len(victims) == 0 && victim != noSeat) || (len(victims) > 0 && !slices.Contains(victims, victim)) {
		return fail(CodeInvalidVictim, "victim %d, eligible %v", victim, victims)
	}
	k := 0
	if victim != noSeat {
		k = t.s.Players[victim].Hand.Total()
	}
	if (k == 0 && stealIndex != 0) || (k > 0 && (stealIndex < 0 || stealIndex >= k)) {
		return fail(CodeInvalidRandom, "steal index %d of %d cards", stealIndex, k)
	}
	t.s.Robber = hex
	t.emit(Event{Type: EvRobberMoved, Seat: ptr(seat), Hex: ptr(hex)})
	if k > 0 {
		r := cardAt(t.s.Players[victim].Hand, stealIndex)
		t.player(victim).Hand = t.player(victim).Hand.Minus(one(r, 1))
		t.player(seat).Hand = t.player(seat).Hand.Plus(one(r, 1))
		t.emit(Event{Type: EvStolen, Seat: ptr(victim), ToSeat: ptr(seat), Resource: r, Count: ptr(1)})
	}
	t.s.Phase = t.s.ResumePhase
	t.s.ResumePhase = ""
	return nil
}

// cardAt is the resource of the i-th card when h is listed in canonical resource order.
func cardAt(h Hand, i int) Resource {
	for k, n := range h {
		if i < n {
			return Resources[k]
		}
		i -= n
	}
	return ""
}

// endTurn passes the turn on (GAME-RULES §3) or ends the game at the round cap (§10).
func (t *tx) endTurn() {
	for i := range t.s.Players {
		for k := range t.s.Players[i].DevCards {
			t.s.Players[i].DevCards[k].BoughtThisTurn = false
		}
	}
	t.s.DevPlayed, t.s.ProposalsMade = false, 0
	next := (t.s.Turn + 1) % len(t.s.TurnOrder)
	if next == 0 {
		if t.s.Round == t.s.Config.MaxRounds {
			t.finish(t.roundCapWinner(), ReasonRoundLimit)
			return
		}
		t.s.Round++
	}
	t.s.Turn = next
	t.startTurn(t.s.TurnOrder[next])
}

func (t *tx) startTurn(seat int) {
	t.s.CurrentSeat = seat
	t.s.Phase = PhasePreRoll
	t.emit(Event{Type: EvTurnStarted, Seat: ptr(seat), Count: ptr(t.s.Round)})
}

// roundCapWinner is the seat with the most VP, ties to the earliest in turn order (GAME-RULES §10).
func (t *tx) roundCapWinner() int {
	best := t.s.TurnOrder[0]
	for _, seat := range t.s.TurnOrder[1:] {
		if t.s.VP(seat) > t.s.VP(best) {
			best = seat
		}
	}
	return best
}

// checkWin ends the game when the current player has ≥10 VP after any action, including at the start of their
// turn (GAME-RULES §10). VP gained during someone else's turn waits for the holder's own turn.
func (t *tx) checkWin() {
	if t.s.Phase != PhaseGameOver && t.s.VP(t.s.CurrentSeat) >= winVP {
		t.finish(t.s.CurrentSeat, ReasonVictory)
	}
}

func (t *tx) finish(winner int, reason string) {
	t.s.Phase = PhaseGameOver
	t.s.Winner = winner
	t.s.Trade = nil
	t.emit(Event{Type: EvGameOver, Seat: ptr(winner), Reason: reason})
}
