package game

// Build costs (GAME-RULES §7), in canonical order brick, lumber, wool, grain, ore.
var (
	costRoad       = Hand{1, 1, 0, 0, 0}
	costSettlement = Hand{1, 1, 1, 1, 0}
	costCity       = Hand{0, 0, 0, 2, 3}
	costDevCard    = Hand{0, 0, 1, 1, 1}
)

// pay moves cost from the current player to the supply, or fails with insufficient_resources.
func (t *tx) pay(cost Hand) error {
	p := t.player(t.s.CurrentSeat)
	if !p.Hand.Covers(cost) {
		return fail(CodeInsufficientResources, "seat %d cannot pay %v", p.Seat, cost.Counts())
	}
	p.Hand = p.Hand.Minus(cost)
	t.s.Supply = t.s.Supply.Plus(cost)
	return nil
}

// settlementSpotFree: an empty vertex whose neighbours are all empty (the distance rule, GAME-RULES §7).
func (s State) settlementSpotFree(v int) bool {
	if v < 0 || v >= NumVertices || s.Buildings[v].Kind != "" {
		return false
	}
	for _, n := range isle.Vertices[v].Vertices {
		if s.Buildings[n].Kind != "" {
			return false
		}
	}
	return true
}

// canSettle adds the main-game requirement to the distance rule: v touches one of seat's roads (GAME-RULES §7).
func (s State) canSettle(seat, v int) bool {
	if !s.settlementSpotFree(v) {
		return false
	}
	for _, e := range isle.Vertices[v].Edges {
		if s.Roads[e] == seat {
			return true
		}
	}
	return false
}

// canRoad: e is empty and one end is seat's building, or touches seat's road without an opponent building there
// (GAME-RULES §7).
func (s State) canRoad(seat, e int) bool {
	if e < 0 || e >= NumEdges || s.Roads[e] != noSeat {
		return false
	}
	for _, v := range isle.Edges[e].Vertices {
		if s.owns(seat, v) {
			return true
		}
		if s.opponentAt(seat, v) {
			continue
		}
		for _, other := range isle.Vertices[v].Edges {
			if s.Roads[other] == seat {
				return true
			}
		}
	}
	return false
}

// roadEdges lists every edge where seat may build a road now.
func (s State) roadEdges(seat int) []int {
	var out []int
	for e := range NumEdges {
		if s.canRoad(seat, e) {
			out = append(out, e)
		}
	}
	return out
}

// buildRoad builds a road, paid in main and free in road_building (GAME-RULES §7, §8).
func (t *tx) buildRoad(e int) error {
	seat := t.s.CurrentSeat
	p := t.player(seat)
	if p.RoadsLeft == 0 {
		return fail(CodeNoPieces, "no road pieces left")
	}
	if !t.s.canRoad(seat, e) {
		return fail(CodeInvalidPlacement, "edge %d", e)
	}
	free := t.s.Phase == PhaseRoadBuilding
	if !free {
		if err := t.pay(costRoad); err != nil {
			return err
		}
	}
	t.s.Roads[e] = seat
	p.RoadsLeft--
	t.emit(Event{Type: EvRoadBuilt, Seat: ptr(seat), Edge: ptr(e)})
	t.updateLongestRoute()
	if free {
		t.s.FreeRoads--
		t.maybeEndRoadBuilding()
	}
	return nil
}

// buildSettlement builds a settlement on a connected vertex obeying the distance rule (GAME-RULES §7).
func (t *tx) buildSettlement(v int) error {
	seat := t.s.CurrentSeat
	p := t.player(seat)
	if p.SettlementsLeft == 0 {
		return fail(CodeNoPieces, "no settlement pieces left")
	}
	if !t.s.canSettle(seat, v) {
		return fail(CodeInvalidPlacement, "vertex %d", v)
	}
	if err := t.pay(costSettlement); err != nil {
		return err
	}
	t.s.Buildings[v] = Building{Seat: seat, Kind: Settlement}
	p.SettlementsLeft--
	t.emit(Event{Type: EvSettlementBuilt, Seat: ptr(seat), Vertex: ptr(v)})
	t.updateLongestRoute()
	return nil
}

// buildCity replaces the player's own settlement; the settlement piece returns to them (GAME-RULES §7).
func (t *tx) buildCity(v int) error {
	seat := t.s.CurrentSeat
	p := t.player(seat)
	if p.CitiesLeft == 0 {
		return fail(CodeNoPieces, "no city pieces left")
	}
	if v < 0 || v >= NumVertices || t.s.Buildings[v] != (Building{Seat: seat, Kind: Settlement}) {
		return fail(CodeInvalidPlacement, "vertex %d holds no settlement of seat %d", v, seat)
	}
	if err := t.pay(costCity); err != nil {
		return err
	}
	t.s.Buildings[v].Kind = City
	p.CitiesLeft--
	p.SettlementsLeft++
	t.emit(Event{Type: EvCityBuilt, Seat: ptr(seat), Vertex: ptr(v)})
	return nil
}

// buyDevCard takes the front card of the deck into the buyer's hidden hand (GAME-RULES §7, §8).
func (t *tx) buyDevCard() error {
	if len(t.s.DevDeck) == 0 {
		return fail(CodeDeckEmpty, "development deck is empty")
	}
	if err := t.pay(costDevCard); err != nil {
		return err
	}
	seat := t.s.CurrentSeat
	card := t.s.DevDeck[0]
	t.s.DevDeck = t.s.DevDeck[1:]
	p := t.player(seat)
	p.DevCards = append(p.DevCards, HeldCard{Card: card, BoughtThisTurn: true})
	t.emit(Event{Type: EvDevCardBought, Seat: ptr(seat), Card: card})
	return nil
}

// routeLength is the longest trail through seat's roads: no edge reused, never passing through a vertex that holds
// an opponent's building, though it may end there (GAME-RULES §9).
func (s State) routeLength(seat int) int {
	var used [NumEdges]bool
	best := 0
	for v := range NumVertices {
		best = max(best, s.trail(seat, v, true, &used))
	}
	return best
}

func (s State) trail(seat, v int, start bool, used *[NumEdges]bool) int {
	if !start && s.opponentAt(seat, v) {
		return 0
	}
	best := 0
	for _, e := range isle.Vertices[v].Edges {
		if s.Roads[e] != seat || used[e] {
			continue
		}
		used[e] = true
		best = max(best, 1+s.trail(seat, isle.otherEnd(e, v), false, used))
		used[e] = false
	}
	return best
}

// updateLongestRoute recomputes every route and moves the award (GAME-RULES §9): the holder keeps it while ≥5 and
// not exceeded; otherwise a unique longest route of ≥5 takes it, or it returns to the supply.
func (t *tx) updateLongestRoute() {
	best, count := 0, 0
	for i := range t.s.Players {
		l := t.s.routeLength(i)
		t.player(i).RouteLength = l
		switch {
		case l > best:
			best, count = l, 1
		case l == best:
			count++
		}
	}
	h := t.s.LongestRoute
	if h != noSeat && t.s.Players[h].RouteLength >= longestMin && t.s.Players[h].RouteLength == best {
		return
	}
	holder := noSeat
	if best >= longestMin && count == 1 {
		for i, p := range t.s.Players {
			if p.RouteLength == best {
				holder = i
			}
		}
	}
	if holder == h {
		return
	}
	t.s.LongestRoute = holder
	ev := Event{Type: EvLongestRouteChanged, Count: ptr(best)}
	if holder != noSeat {
		ev.Seat = ptr(holder)
	}
	t.emit(ev)
}
