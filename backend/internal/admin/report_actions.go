package admin

import "github.com/superfive666/catan-island/backend/internal/store"

// Action-level reports (§7.2 R3 dice, R5 economy): accumulators fed one stored action at a time.

// SumCount is one bar of the sum distribution.
type SumCount struct {
	Sum      int     `json:"sum"`
	Observed int64   `json:"observed"`
	Expected float64 `json:"expected"`
}

// FaceCount is one bar of the face distribution.
type FaceCount struct {
	Face     int     `json:"face"`
	Observed int64   `json:"observed"`
	Expected float64 `json:"expected"`
}

// Sevens is the sevens tile.
type Sevens struct {
	Observed int64   `json:"observed"`
	Expected float64 `json:"expected"`
	Rate     float64 `json:"rate"`
}

// ChiSquareView is one χ² test.
type ChiSquareView struct {
	Statistic  float64 `json:"statistic"`
	DF         int     `json:"df"`
	Critical05 float64 `json:"critical_05"`
	Critical01 float64 `json:"critical_01"`
}

// ChiSquares are both tests.
type ChiSquares struct {
	Sums  ChiSquareView `json:"sums"`
	Faces ChiSquareView `json:"faces"`
}

// DiceReport is AdminDiceReport.
type DiceReport struct {
	ReportMeta
	ScanMeta
	Rolls     int64       `json:"rolls"`
	Skipped   int64       `json:"skipped"`
	Sums      []SumCount  `json:"sums"`
	Faces     []FaceCount `json:"faces"`
	Sevens    Sevens      `json:"sevens"`
	ChiSquare ChiSquares  `json:"chi_square"`
	Verdict   string      `json:"verdict"`
	ByActor   ActorCounts `json:"by_actor"`
}

// DiceAcc accumulates roll actions.
type DiceAcc struct {
	rolls, skipped int64
	sums           [13]int64
	faces          [7]int64
	byActor        ActorCounts
}

// Add counts one stored roll; malformed rows and impossible faces are skipped.
func (d *DiceAcc) Add(r store.ActionRow) {
	a, b, ok := rollFaces(r.Action)
	if !ok {
		d.skipped++
		return
	}
	d.rolls++
	d.sums[a+b]++
	d.faces[a]++
	d.faces[b]++
	d.byActor.add(r.Actor, 1)
}

// Report builds the dice report body (meta set by the caller).
func (d *DiceAcc) Report() DiceReport {
	rep := DiceReport{Rolls: d.rolls, Skipped: d.skipped, ByActor: d.byActor, Sums: []SumCount{},
		Faces: []FaceCount{}}
	sumObs, sumExp := make([]int64, 0, 11), make([]float64, 0, 11)
	for s := 2; s <= 12; s++ {
		e := float64(d.rolls) * float64(SumWays(s)) / 36
		rep.Sums = append(rep.Sums, SumCount{Sum: s, Observed: d.sums[s], Expected: Round4(e)})
		sumObs, sumExp = append(sumObs, d.sums[s]), append(sumExp, e)
	}
	faceExp := 2 * float64(d.rolls) / 6
	faceObs, faceExps := make([]int64, 0, 6), make([]float64, 0, 6)
	for f := 1; f <= 6; f++ {
		rep.Faces = append(rep.Faces, FaceCount{Face: f, Observed: d.faces[f], Expected: Round4(faceExp)})
		faceObs, faceExps = append(faceObs, d.faces[f]), append(faceExps, faceExp)
	}
	rep.Sevens = Sevens{Observed: d.sums[7], Expected: Round4(float64(d.rolls) / 6), Rate: Rate(d.sums[7], d.rolls)}
	xs, xf := ChiSquare(sumObs, sumExp), ChiSquare(faceObs, faceExps)
	rep.ChiSquare = ChiSquares{
		Sums:  ChiSquareView{Statistic: Round4(xs), DF: sumsDF, Critical05: sumsCrit05, Critical01: sumsCrit01},
		Faces: ChiSquareView{Statistic: Round4(xf), DF: facesDF, Critical05: facesCrit05, Critical01: facesCrit01},
	}
	rep.Verdict = Verdict(d.rolls, xs, xf)
	return rep
}

// Builds is the builds tile group.
type Builds struct {
	Roads          int64 `json:"roads"`
	Settlements    int64 `json:"settlements"`
	Cities         int64 `json:"cities"`
	DevCardsBought int64 `json:"dev_cards_bought"`
}

// Setup counts setup placements.
type Setup struct {
	Settlements int64 `json:"settlements"`
	Roads       int64 `json:"roads"`
}

// DevPlayed counts development cards played.
type DevPlayed struct {
	Knight       int64 `json:"knight"`
	RoadBuilding int64 `json:"road_building"`
	Monopoly     int64 `json:"monopoly"`
	Invention    int64 `json:"invention"`
}

// BankTrades is the 5×5 matrix[give][get].
type BankTrades struct {
	Total  int64       `json:"total"`
	Matrix [][]int64   `json:"matrix"`
	matrix [5][5]int64 // accumulation
}

// Discards counts discard events and cards per resource.
type Discards struct {
	Events int64   `json:"events"`
	Cards  []int64 `json:"cards"`
}

// TradeResponses counts responses to player offers.
type TradeResponses struct {
	Accept  int64 `json:"accept"`
	Reject  int64 `json:"reject"`
	Counter int64 `json:"counter"`
	Other   int64 `json:"other"`
}

// PlayerTrades is the player trade funnel.
type PlayerTrades struct {
	Proposed       int64          `json:"proposed"`
	Responses      TradeResponses `json:"responses"`
	Confirmed      int64          `json:"confirmed"`
	Cancelled      int64          `json:"cancelled"`
	AcceptanceRate float64        `json:"acceptance_rate"`
}

// EconomyReport is AdminEconomyReport.
type EconomyReport struct {
	ReportMeta
	ScanMeta
	Skipped        int64        `json:"skipped"`
	Resources      []string     `json:"resources"`
	Builds         Builds       `json:"builds"`
	Setup          Setup        `json:"setup"`
	DevCardsPlayed DevPlayed    `json:"dev_cards_played"`
	BankTrades     BankTrades   `json:"bank_trades"`
	Discards       Discards     `json:"discards"`
	Monopoly       []int64      `json:"monopoly"`
	Invention      []int64      `json:"invention"`
	PlayerTrades   PlayerTrades `json:"player_trades"`
	RobberMoves    int64        `json:"robber_moves"`
}

// EconomyAcc accumulates every action type the economy report shows.
type EconomyAcc struct {
	rep                EconomyReport
	discards, monopoly [5]int64
	invention          [5]int64
}

// Add counts one stored action. Rows that do not decode, and rows naming an unknown resource, are skipped.
func (e *EconomyAcc) Add(r store.ActionRow) {
	a, ok := decodeAction(r.Action)
	if !ok || !e.count(a) {
		e.rep.Skipped++
	}
}

// count tallies one decoded action, reporting false for an unknown resource.
func (e *EconomyAcc) count(a actionDoc) bool {
	r := &e.rep
	switch a.Type {
	case "build_road":
		r.Builds.Roads++
	case "build_settlement":
		r.Builds.Settlements++
	case "build_city":
		r.Builds.Cities++
	case "buy_dev_card":
		r.Builds.DevCardsBought++
	case "place_settlement":
		r.Setup.Settlements++
	case "place_road":
		r.Setup.Roads++
	case "play_knight":
		r.DevCardsPlayed.Knight++
	case "play_road_building":
		r.DevCardsPlayed.RoadBuilding++
	case "move_robber":
		r.RobberMoves++
	case "propose_trade":
		r.PlayerTrades.Proposed++
	case "confirm_trade":
		r.PlayerTrades.Confirmed++
	case "cancel_trade":
		r.PlayerTrades.Cancelled++
	case "respond_trade":
		e.countResponse(a.Response)
	default:
		return e.countResources(a)
	}
	return true
}

func (e *EconomyAcc) countResponse(resp string) {
	t := &e.rep.PlayerTrades.Responses
	switch resp {
	case "accept":
		t.Accept++
	case "reject":
		t.Reject++
	case "counter":
		t.Counter++
	default:
		t.Other++
	}
}

// countResources handles the resource-carrying actions; other types (roll, end_turn, …) are simply not shown.
func (e *EconomyAcc) countResources(a actionDoc) bool {
	switch a.Type {
	case "bank_trade":
		g, t := resourceIndex(a.GiveOne), resourceIndex(a.GetOne)
		if g < 0 || t < 0 {
			return false
		}
		e.rep.BankTrades.matrix[g][t]++
		e.rep.BankTrades.Total++
	case "discard":
		var add [5]int64
		for res, n := range a.Cards {
			i := resourceIndex(res)
			if i < 0 || n < 0 {
				return false
			}
			add[i] += int64(n)
		}
		e.rep.Discards.Events++
		for i := range add {
			e.discards[i] += add[i]
		}
	case "play_monopoly":
		i := resourceIndex(a.Resource)
		if i < 0 {
			return false
		}
		e.rep.DevCardsPlayed.Monopoly++
		e.monopoly[i]++
	case "play_invention":
		i, j := resourceIndex(a.A), resourceIndex(a.B)
		if i < 0 || j < 0 {
			return false
		}
		e.rep.DevCardsPlayed.Invention++
		e.invention[i]++
		e.invention[j]++
	}
	return true
}

// Report builds the economy report body (meta set by the caller).
func (e *EconomyAcc) Report() EconomyReport {
	r := e.rep
	r.Resources = Resources
	r.BankTrades.Matrix = make([][]int64, 5)
	for i := range r.BankTrades.Matrix {
		r.BankTrades.Matrix[i] = append([]int64{}, e.rep.BankTrades.matrix[i][:]...)
	}
	r.Discards.Cards = append([]int64{}, e.discards[:]...)
	r.Monopoly = append([]int64{}, e.monopoly[:]...)
	r.Invention = append([]int64{}, e.invention[:]...)
	r.PlayerTrades.AcceptanceRate = Rate(r.PlayerTrades.Confirmed, r.PlayerTrades.Proposed)
	return r
}
