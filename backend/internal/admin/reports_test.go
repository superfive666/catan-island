package admin

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/superfive666/catan-island/backend/internal/store"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// A-27: day buckets follow the browser's fixed offset.
func TestDayBucket(t *testing.T) {
	ts := time.Date(2026, 12, 19, 23, 30, 0, 0, time.UTC).Unix()
	for _, tc := range []struct {
		tz   int
		want string
	}{{480, "2026-12-20"}, {-720, "2026-12-19"}, {0, "2026-12-19"}, {29, "2026-12-19"}, {30, "2026-12-20"}} {
		if got := DayBucket(ts, tc.tz); got != tc.want {
			t.Errorf("tz %d: %s, want %s", tc.tz, got, tc.want)
		}
	}
	r := NewRange(day("2026-12-20"), day("2026-12-20"), 480)
	sp := r.Span()
	if ts < sp.From || ts >= sp.To || (ts+sp.Offset)/86400 != r.firstDay() {
		t.Errorf("span %+v does not hold the local day of %d", sp, ts)
	}
}

// A-28: zero-fill gives one entry per day, never nil.
func TestZeroFill(t *testing.T) {
	r := NewRange(day("2026-11-21"), day("2026-12-20"), 480)
	if r.Days() != 30 {
		t.Fatalf("days = %d", r.Days())
	}
	got := ZeroFill(r, nil, "")
	if got == nil || len(got) != 30 || sum(got) != 0 {
		t.Fatalf("empty fill = %v", got)
	}
	first := r.firstDay()
	rows := []store.DayCount{{Day: first, Key: "finished", N: 2}, {Day: first + 29, Key: "abandoned", N: 3},
		{Day: first + 29, Key: "finished", N: 4}, {Day: first + 30, N: 99}, {Day: first - 1, N: 99}}
	got = ZeroFill(r, rows, "finished")
	if got[0] != 2 || got[29] != 4 || sum(got) != 6 {
		t.Errorf("keyed fill = %v", got)
	}
	if all := ZeroFill(r, rows, ""); all[29] != 7 || sum(all) != 9 {
		t.Errorf("unkeyed fill = %v", all)
	}
	if r.Date(0) != "2026-11-21" || r.Date(29) != "2026-12-20" {
		t.Errorf("dates %s %s", r.Date(0), r.Date(29))
	}
}

// A-29: χ² on hand-computed fixtures, verdict thresholds, insufficient data.
func TestChiSquareAndVerdict(t *testing.T) {
	var d DiceAcc
	for a := 1; a <= 6; a++ {
		for b := 1; b <= 6; b++ {
			for range 5 { // 180 rolls, exactly expected
				d.Add(store.ActionRow{Actor: "bot", Action: fmt.Sprintf(`{"type":"roll","seat":0,"dice":[%d,%d]}`,
					a, b)})
			}
		}
	}
	rep := d.Report()
	if rep.Rolls != 180 || rep.ChiSquare.Sums.Statistic != 0 || rep.ChiSquare.Faces.Statistic != 0 {
		t.Fatalf("perfect fixture: %+v", rep.ChiSquare)
	}
	if rep.Verdict != VerdictOK || rep.Sevens.Observed != 30 || rep.Sevens.Rate != 0.1667 {
		t.Errorf("verdict %s sevens %+v", rep.Verdict, rep.Sevens)
	}
	// Known skew: observed {10, 20, 30} against expected 20 each → (100+0+100)/20 = 10.
	if x := ChiSquare([]int64{10, 20, 30}, []float64{20, 20, 20}); math.Abs(x-10) > 1e-4 {
		t.Errorf("chi-square = %v", x)
	}
	for _, tc := range []struct {
		rolls        int64
		sums, faces  float64
		wantVerdicts string
	}{
		{179, 100, 100, VerdictInsufficient},
		{180, 18.306, 11.069, VerdictOK},
		{180, 18.308, 0, VerdictWatch},
		{180, 0, 11.071, VerdictWatch},
		{180, 23.208, 15.085, VerdictWatch},
		{180, 23.21, 0, VerdictSuspicious},
		{180, 0, 15.087, VerdictSuspicious},
	} {
		if got := Verdict(tc.rolls, tc.sums, tc.faces); got != tc.wantVerdicts {
			t.Errorf("Verdict(%d, %v, %v) = %s, want %s", tc.rolls, tc.sums, tc.faces, got, tc.wantVerdicts)
		}
	}
}

// A-30 (pure part): malformed rows and impossible faces are skipped; faces total twice the rolls.
func TestDiceSkips(t *testing.T) {
	var d DiceAcc
	for _, raw := range []string{`{"type":"roll","dice":[3,4]}`, `{"type":"roll","dice":[7,1]}`, `not json`,
		`{"type":"roll","dice":[2]}`, `{"type":"roll","dice":[6,6]}`} {
		d.Add(store.ActionRow{Actor: "human", Action: raw})
	}
	rep := d.Report()
	var faces int64
	for _, f := range rep.Faces {
		faces += f.Observed
	}
	if rep.Rolls != 2 || rep.Skipped != 3 || faces != 4 || len(rep.Sums) != 11 || len(rep.Faces) != 6 {
		t.Fatalf("rolls %d skipped %d faces %d", rep.Rolls, rep.Skipped, faces)
	}
	if rep.Verdict != VerdictInsufficient || rep.ByActor.Human != 2 {
		t.Errorf("verdict %s by actor %+v", rep.Verdict, rep.ByActor)
	}
}

// A-31: economy decoding.
func TestEconomy(t *testing.T) {
	var e EconomyAcc
	for _, raw := range []string{
		`{"type":"bank_trade","seat":2,"give_one":"wool","get_one":"grain"}`,
		`{"type":"bank_trade","seat":2,"give_one":"wool","get_one":"grain"}`,
		`{"type":"bank_trade","seat":2,"give_one":"gold","get_one":"grain"}`,
		`{"type":"discard","seat":3,"cards":{"grain":1,"lumber":1,"wool":2}}`,
		`{"type":"respond_trade","seat":3,"response":"reject"}`,
		`{"type":"respond_trade","seat":3,"response":"maybe"}`,
		`{"type":"move_robber","seat":0}`, // hex 0, victim 0 zero-omitted
		`{"type":"move_robber","seat":0,"hex":7,"victim":2}`,
		`{"type":"play_monopoly","seat":1,"resource":"ore"}`,
		`{"type":"play_invention","seat":1,"a":"brick","b":"brick"}`,
		`{"type":"propose_trade","seat":1,"give":{"ore":1},"get":{"wool":1}}`,
		`{"type":"confirm_trade","seat":1,"target":2}`,
		`{"type":"build_city","seat":1}`, `{"type":"place_road","seat":1}`, `{"type":"end_turn","seat":1}`,
		`{]`,
	} {
		e.Add(store.ActionRow{Action: raw})
	}
	r := e.Report()
	if r.BankTrades.Total != 2 || r.BankTrades.Matrix[2][3] != 2 || r.Skipped != 2 {
		t.Errorf("bank trades %+v skipped %d", r.BankTrades, r.Skipped)
	}
	if r.Discards.Events != 1 || fmt.Sprint(r.Discards.Cards) != "[0 1 2 1 0]" {
		t.Errorf("discards %+v", r.Discards)
	}
	if r.PlayerTrades.Responses.Reject != 1 || r.PlayerTrades.Responses.Other != 1 ||
		r.PlayerTrades.AcceptanceRate != 1 {
		t.Errorf("trades %+v", r.PlayerTrades)
	}
	if r.RobberMoves != 2 || fmt.Sprint(r.Monopoly) != "[0 0 0 0 1]" || fmt.Sprint(r.Invention) != "[2 0 0 0 0]" {
		t.Errorf("robber %d monopoly %v invention %v", r.RobberMoves, r.Monopoly, r.Invention)
	}
	if r.Builds.Cities != 1 || r.Setup.Roads != 1 || len(r.Resources) != 5 {
		t.Errorf("builds %+v setup %+v", r.Builds, r.Setup)
	}
}

func finishedGame(id int64, dur int64, state string, winner int) store.GameRow {
	end := int64(1_000_000) + dur
	return store.GameRow{ID: id, Status: store.GameFinished, WinnerSeat: &winner, StartedAt: 1_000_000,
		FinishedAt: &end, MaxPlayers: 4, MaxRounds: 60, State: state}
}

func seatsOf(kinds ...string) []store.SeatRow {
	out := make([]store.SeatRow, 0, len(kinds))
	for i, k := range kinds {
		s := store.SeatRow{Seat: i, Kind: store.SeatBot}
		if k == "h" || k == "l" {
			uid := int64(100 + i)
			nick := fmt.Sprintf("p%d", i)
			s.Kind, s.UserID, s.Nickname, s.LeftGame = store.SeatHuman, &uid, &nick, k == "l"
		}
		out = append(out, s)
	}
	return out
}

// A-32: games report bucket edges, medians and end reasons.
func TestGamesReport(t *testing.T) {
	for _, tc := range []struct {
		s    int64
		want int
	}{{0, 0}, {599, 0}, {600, 1}, {2699, 3}, {2700, 4}, {5399, 5}, {5400, 6}, {99999, 6}} {
		if got := DurationBucketIndex(tc.s); got != tc.want {
			t.Errorf("duration %d → %d, want %d", tc.s, got, tc.want)
		}
	}
	for _, tc := range []struct{ r, want int }{{0, 0}, {10, 0}, {11, 1}, {40, 3}, {41, 4}, {61, 5}, {150, 5}} {
		if got := RoundBucketIndex(tc.r); got != tc.want {
			t.Errorf("round %d → %d, want %d", tc.r, got, tc.want)
		}
	}
	empty := NewGamesAcc().Report()
	if empty.Duration.MedianSeconds != nil || empty.Rounds.Median != nil || len(empty.Duration.Buckets) != 7 ||
		len(empty.Rounds.Buckets) != 6 || len(empty.HumansPerGame) != 4 || empty.MaxRoundsSetting == nil {
		t.Fatalf("empty report %+v", empty)
	}
	acc := NewGamesAcc()
	acc.Add(finishedGame(1, 599, `{"round":60,"config":{"players":4,"max_rounds":60}}`, 0), seatsOf("h", "b", "b"))
	acc.Add(finishedGame(2, 600, `{"round":21,"config":{"players":3,"max_rounds":60}}`, 1), seatsOf("h", "l", "b"))
	acc.Add(finishedGame(3, 1800, `{"round":30,"config":{"players":4,"max_rounds":60}}`, 2), seatsOf("h", "h"))
	acc.Add(store.GameRow{ID: 4, Status: store.GameAbandoned, MaxRounds: 30, State: `{}`, MaxPlayers: 4}, nil)
	r := acc.Report()
	if r.Outcomes != (Outcomes{Finished: 3, Abandoned: 1}) || r.EndReasons != (EndReasons{Victory: 2, RoundCap: 1}) {
		t.Errorf("outcomes %+v end %+v", r.Outcomes, r.EndReasons)
	}
	if r.Duration.Buckets[0].Count != 1 || r.Duration.Buckets[1].Count != 1 || r.Duration.Buckets[3].Count != 1 {
		t.Errorf("duration buckets %+v", r.Duration.Buckets)
	}
	if *r.Duration.MedianSeconds != 600 || *r.Duration.P90Seconds != 1800 || *r.Duration.MeanSeconds != 999.6667 {
		t.Errorf("median %v p90 %v mean %v", *r.Duration.MedianSeconds, *r.Duration.P90Seconds,
			*r.Duration.MeanSeconds)
	}
	if *r.Rounds.Median != 30 {
		t.Errorf("rounds median %v", *r.Rounds.Median)
	}
	if r.TableSize[0].Count != 1 || r.TableSize[1].Count != 3 || r.HumansPerGame[1].Count != 2 {
		t.Errorf("table %+v humans %+v", r.TableSize, r.HumansPerGame)
	}
	if r.Leavers != (Leavers{HumanSeats: 5, LeftGame: 1, Rate: 0.2}) {
		t.Errorf("leavers %+v", r.Leavers)
	}
	if r.MaxRoundsSetting[0] != (MaxRoundsCount{MaxRounds: 60, Count: 3}) || len(r.MaxRoundsSetting) != 2 {
		t.Errorf("max rounds %+v", r.MaxRoundsSetting)
	}
	if m := Median([]float64{1, 2, 3, 4}); *m != 2.5 {
		t.Errorf("even median %v", *m)
	}
}

// A-33: turn position from turn_order; 3-player games never count for position 4; bot winners; leavers play as
// bots.
func TestWinsReport(t *testing.T) {
	acc := NewWinsAcc()
	acc.Add(finishedGame(1, 60, `{"turn_order":[2,0,1],"round":20,"config":{"max_rounds":20}}`, 0),
		seatsOf("h", "b", "b"))
	acc.Add(finishedGame(2, 60, `{"turn_order":[3,1,0,2],"round":5,"config":{"max_rounds":60}}`, 2),
		seatsOf("h", "h", "b", "b"))
	acc.Add(finishedGame(3, 60, `{"turn_order":[0,1,2,3],"round":5,"config":{"max_rounds":60}}`, 1),
		seatsOf("h", "l", "b", "b"))
	acc.Add(store.GameRow{Status: store.GameAbandoned}, nil)
	r := acc.Report()
	if r.FinishedGames != 3 || r.WinnerKind != (KindCounts{Human: 1, Bot: 2}) || r.RoundCapWins != 1 {
		t.Fatalf("report %+v", r)
	}
	wantPos := []PositionStat{{1, 3, 0, 0}, {2, 3, 2, 0.6667}, {3, 3, 0, 0}, {4, 2, 1, 0.5}}
	for i, w := range wantPos {
		if r.ByTurnPosition[i] != w {
			t.Errorf("position %d = %+v, want %+v", i+1, r.ByTurnPosition[i], w)
		}
	}
	if r.SeatWinRates != (KindRates{Human: 0.25, Bot: 0.2857}) {
		t.Errorf("seat rates %+v", r.SeatWinRates)
	}
	if r.ByHumans[0] != (HumansStat{Humans: 1, Games: 1, HumanWins: 1}) ||
		r.ByHumans[1] != (HumansStat{Humans: 2, Games: 2, BotWins: 2}) {
		t.Errorf("by humans %+v", r.ByHumans)
	}
	if len(r.TopPlayers) != 1 || r.TopPlayers[0] != (TopPlayer{UserID: 100, Nickname: "p0", Games: 3, Wins: 1,
		WinRate: 0.3333}) {
		t.Errorf("top players %+v", r.TopPlayers)
	}
}

func TestDownsampleKeepsPeaks(t *testing.T) {
	var samples []store.OpsSample
	for i := range 1000 {
		samples = append(samples, store.OpsSample{At: int64(i * 300), Online: int64(i % 7)})
	}
	samples[501].Online = 99
	pts := Downsample(samples, 500)
	if len(pts) != 500 || pts[250].Online != 99 {
		t.Fatalf("%d points, peak %d", len(pts), pts[250].Online)
	}
	if got := Downsample(nil, 500); got == nil || len(got) != 0 {
		t.Error("empty input must give []")
	}
}

// A-62: two identical calls within the TTL compute once, a different key twice, concurrent callers once.
func TestCache(t *testing.T) {
	c := newClock()
	cache := NewCache(c.now)
	var calls atomic.Int32
	fn := func() (any, error) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		return "v", nil
	}
	_, _, _ = cache.Get("dice|480", time.Minute, fn)
	c.advance(59 * time.Second)
	if _, age, _ := cache.Get("dice|480", time.Minute, fn); calls.Load() != 1 || age != 59*time.Second {
		t.Fatalf("calls %d age %v", calls.Load(), age)
	}
	_, _, _ = cache.Get("dice|0", time.Minute, fn)
	if calls.Load() != 2 {
		t.Fatalf("other key: calls %d", calls.Load())
	}
	c.advance(time.Second)
	calls.Store(0)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _, _, _ = cache.Get("dice|480", time.Minute, fn) })
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("single flight: %d calls", calls.Load())
	}
	for i := range cacheMaxEntries + 10 {
		_, _, _ = cache.Get(fmt.Sprint("k", i), time.Minute, func() (any, error) { return i, nil })
	}
	if len(cache.entries) > cacheMaxEntries {
		t.Errorf("%d entries", len(cache.entries))
	}
}
