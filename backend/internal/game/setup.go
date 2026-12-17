package game

// setupSeat is the seat placing at snake-draft step i: turn order, then reversed (GAME-RULES §1).
func (s State) setupSeat(step int) int {
	n := len(s.TurnOrder)
	if step < n {
		return s.TurnOrder[step]
	}
	return s.TurnOrder[2*n-1-step]
}

// secondRound reports whether the setup step is in round 2, whose settlement earns resources.
func (s State) secondRound() bool {
	return s.SetupStep >= len(s.TurnOrder)
}

// placeSetupSettlement: any empty vertex obeying the distance rule; no road needed (GAME-RULES §1, §7).
func (t *tx) placeSetupSettlement(v int) error {
	seat := t.s.CurrentSeat
	if !t.s.settlementSpotFree(v) {
		return fail(CodeInvalidPlacement, "vertex %d is taken or breaks the distance rule", v)
	}
	t.s.Buildings[v] = Building{Seat: seat, Kind: Settlement}
	t.player(seat).SettlementsLeft--
	t.s.LastSettlement = v
	t.s.Phase = PhaseSetupRoad
	t.emit(Event{Type: EvSettlementPlaced, Seat: ptr(seat), Vertex: ptr(v)})
	if t.s.secondRound() {
		t.grantSetupResources(seat, v)
	}
	t.updateLongestRoute()
	return nil
}

// grantSetupResources gives 1 card per terrain hex touching the round-2 settlement (GAME-RULES §1).
func (t *tx) grantSetupResources(seat, v int) {
	var got Hand
	for _, h := range isle.Vertices[v].Hexes {
		if r, ok := terrainResource[t.s.Layout.Terrain[h]]; ok && t.s.Supply.Of(r) > got.Of(r) {
			got = got.Plus(one(r, 1))
		}
	}
	t.s.Supply = t.s.Supply.Minus(got)
	t.player(seat).Hand = t.player(seat).Hand.Plus(got)
	t.emit(Event{Type: EvSetupResources, Seat: ptr(seat), Cards: got.Counts()})
}

// placeSetupRoad: an empty edge touching the settlement just placed. The last one starts turn 1 (GAME-RULES §1).
func (t *tx) placeSetupRoad(e int) error {
	seat := t.s.CurrentSeat
	if e < 0 || e >= NumEdges || t.s.Roads[e] != noSeat || !edgeTouches(e, t.s.LastSettlement) {
		return fail(CodeInvalidPlacement, "edge %d must be empty and touch vertex %d", e, t.s.LastSettlement)
	}
	t.s.Roads[e] = seat
	t.player(seat).RoadsLeft--
	t.emit(Event{Type: EvRoadPlaced, Seat: ptr(seat), Edge: ptr(e)})
	t.updateLongestRoute()
	t.s.SetupStep++
	t.s.LastSettlement = -1
	if t.s.SetupStep == 2*len(t.s.TurnOrder) {
		t.s.Round, t.s.Turn = 1, 0
		t.startTurn(t.s.TurnOrder[0])
		return nil
	}
	t.s.CurrentSeat = t.s.setupSeat(t.s.SetupStep)
	t.s.Phase = PhaseSetupSettlement
	return nil
}

func edgeTouches(e, v int) bool {
	ends := isle.Edges[e].Vertices
	return ends[0] == v || ends[1] == v
}
