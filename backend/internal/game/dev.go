package game

// devCardOf maps a play action to the card it spends.
var devCardOf = map[ActionType]DevCard{
	ActPlayKnight: Knight, ActPlayMonopoly: MonopolyCard, ActPlayRoadBuilding: RoadBuilding, ActPlayInvention: Invention,
}

// playableIndex is the index of a card of type c that seat may play now (held, not bought this turn), or -1.
func (s State) playableIndex(seat int, c DevCard) int {
	for i, h := range s.Players[seat].DevCards {
		if h.Card == c && !h.BoughtThisTurn {
			return i
		}
	}
	return -1
}

// playDev checks the timing rules shared by every playable card, then applies its effect (GAME-RULES §8). The
// card is spent only when the effect succeeds.
func (t *tx) playDev(a Action) error {
	if t.s.DevPlayed {
		return fail(CodeDevLimit, "a development card was already played this turn")
	}
	card := devCardOf[a.Type]
	i := t.s.playableIndex(a.Seat, card)
	if i < 0 {
		return fail(CodeIllegalAction, "no playable %s (not held, or bought this turn)", card)
	}
	var err error
	switch card {
	case Knight:
		t.playKnight()
	case MonopolyCard:
		err = t.playMonopoly(a.Resource)
	case RoadBuilding:
		t.playRoadBuilding()
	case Invention:
		err = t.playInvention(a.A, a.B)
	}
	if err != nil {
		return err
	}
	p := t.player(a.Seat)
	p.DevCards = append(p.DevCards[:i:i], p.DevCards[i+1:]...)
	t.s.DevPlayed = true
	return nil
}

// playKnight: knights +1, the largest army check, then the robber move without discard (GAME-RULES §8, §9).
func (t *tx) playKnight() {
	seat := t.s.CurrentSeat
	p := t.player(seat)
	p.Knights++
	t.emit(Event{Type: EvKnightPlayed, Seat: ptr(seat), Count: ptr(p.Knights)})
	if h := t.s.LargestArmy; h != seat && p.Knights >= armyMin && (h == noSeat || p.Knights > t.s.Players[h].Knights) {
		t.s.LargestArmy = seat
		t.emit(Event{Type: EvLargestArmyChanged, Seat: ptr(seat), Count: ptr(p.Knights)})
	}
	t.s.ResumePhase = t.s.Phase
	t.s.Phase = PhaseMoveRobber
}

// playMonopoly takes every card of r from every other player (GAME-RULES §8).
func (t *tx) playMonopoly(r Resource) error {
	if r.index() < 0 {
		return fail(CodeIllegalAction, "unknown resource %q", r)
	}
	seat := t.s.CurrentSeat
	total := 0
	for i := range t.s.Players {
		if i == seat {
			continue
		}
		n := t.s.Players[i].Hand.Of(r)
		t.player(i).Hand = t.player(i).Hand.Minus(one(r, n))
		total += n
	}
	t.player(seat).Hand = t.player(seat).Hand.Plus(one(r, total))
	t.emit(Event{Type: EvMonopolyPlayed, Seat: ptr(seat), Resource: r, Count: ptr(total)})
	return nil
}

// playRoadBuilding enters road_building with 2 free roads; it ends at once if none can be placed (GAME-RULES §8).
func (t *tx) playRoadBuilding() {
	t.emit(Event{Type: EvRoadBuildingPlayed, Seat: ptr(t.s.CurrentSeat)})
	t.s.ResumePhase = t.s.Phase
	t.s.Phase = PhaseRoadBuilding
	t.s.FreeRoads = freeRoadCount
	t.maybeEndRoadBuilding()
}

// maybeEndRoadBuilding returns to the phase the card was played in once no free road is left to place.
func (t *tx) maybeEndRoadBuilding() {
	seat := t.s.CurrentSeat
	if t.s.FreeRoads > 0 && t.s.Players[seat].RoadsLeft > 0 && len(t.s.roadEdges(seat)) > 0 {
		return
	}
	t.s.Phase = t.s.ResumePhase
	t.s.ResumePhase = ""
	t.s.FreeRoads = 0
}

// playInvention takes a and b (a = b allowed) from the supply, or fails with supply_empty (GAME-RULES §8).
func (t *tx) playInvention(a, b Resource) error {
	if a.index() < 0 || b.index() < 0 {
		return fail(CodeIllegalAction, "unknown resource %q or %q", a, b)
	}
	got := one(a, 1).Plus(one(b, 1))
	if !t.s.Supply.Covers(got) {
		return fail(CodeSupplyEmpty, "supply lacks %v", got.Counts())
	}
	seat := t.s.CurrentSeat
	t.s.Supply = t.s.Supply.Minus(got)
	t.player(seat).Hand = t.player(seat).Hand.Plus(got)
	t.emit(Event{Type: EvInventionPlayed, Seat: ptr(seat), Cards: got.Counts()})
	return nil
}
