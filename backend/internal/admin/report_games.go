package admin

import (
	"cmp"
	"slices"

	"github.com/superfive666/catan-island/backend/internal/store"
)

// Game-level reports (§7.2 R2 games, R4 wins) and the game summary shared by the lists.

// seatPlayedBy is how a seat played: a human who left a running game is bot-played for good (GAME-RULES §10).
func seatPlayedBy(s store.SeatRow) string {
	if s.Kind == store.SeatHuman && !s.LeftGame {
		return store.SeatHuman
	}
	return store.SeatBot
}

func countHumans(seats []store.SeatRow) int {
	n := 0
	for _, s := range seats {
		if s.Kind == store.SeatHuman {
			n++
		}
	}
	return n
}

func seatAt(seats []store.SeatRow, seat int) (store.SeatRow, bool) {
	i := slices.IndexFunc(seats, func(s store.SeatRow) bool { return s.Seat == seat })
	if i < 0 {
		return store.SeatRow{}, false
	}
	return seats[i], true
}

func winnerView(g store.GameRow, seats []store.SeatRow) *WinnerView {
	if g.WinnerSeat == nil {
		return nil
	}
	w := &WinnerView{Seat: *g.WinnerSeat, Kind: store.SeatBot}
	if s, ok := seatAt(seats, *g.WinnerSeat); ok {
		w.Kind, w.UserID, w.Nickname, w.BotName = seatPlayedBy(s), s.UserID, s.Nickname, s.BotName
	}
	return w
}

func durationSeconds(g store.GameRow, now int64) int64 {
	end := now
	if g.FinishedAt != nil {
		end = *g.FinishedAt
	}
	return max(0, end-g.StartedAt)
}

func playersOf(g store.GameRow, st publicState) int {
	if st.Config.Players > 0 {
		return st.Config.Players
	}
	return g.MaxPlayers
}

// Summarize builds the AdminGameSummary of a game; a running game's duration runs until now.
func Summarize(g store.GameRow, seats []store.SeatRow, now int64) GameSummary {
	st, _ := decodePublic(g.State)
	players := playersOf(g, st)
	humans := countHumans(seats)
	return GameSummary{ID: g.ID, RoomNumber: g.RoomNumber, Status: g.Status, StartedAt: unixStamp(g.StartedAt),
		FinishedAt: optStamp(g.FinishedAt), DurationSeconds: durationSeconds(g, now), Rounds: st.Round, Players: players,
		Humans: humans, Bots: max(0, players-humans), Actions: g.Version, Winner: winnerView(g, seats)}
}

// DurationBucket is one bar of the duration histogram (minutes; ToMinutes nil = open-ended).
type DurationBucket struct {
	Label       string `json:"label"`
	FromMinutes int    `json:"from_minutes"`
	ToMinutes   *int   `json:"to_minutes"`
	Count       int64  `json:"count"`
}

// RoundBucket is one bar of the rounds histogram.
type RoundBucket struct {
	Label string `json:"label"`
	From  int    `json:"from"`
	To    int    `json:"to"`
	Count int64  `json:"count"`
}

var (
	durationEdges  = []int{0, 10, 20, 30, 45, 60, 90}
	durationLabels = []string{"<10m", "10–20m", "20–30m", "30–45m", "45–60m", "60–90m", "90m+"}
	roundEdges     = [][2]int{{1, 10}, {11, 20}, {21, 30}, {31, 40}, {41, 60}, {61, 100}}
	roundLabels    = []string{"1–10", "11–20", "21–30", "31–40", "41–60", "61–100"}
)

// DurationBucketIndex is the histogram bucket of a duration in seconds: [0,10) [10,20) … [90,∞) minutes.
func DurationBucketIndex(seconds int64) int {
	for i := len(durationEdges) - 1; i > 0; i-- {
		if seconds >= int64(durationEdges[i])*60 {
			return i
		}
	}
	return 0
}

// RoundBucketIndex is the histogram bucket of a round count (≤10 in the first, >60 in the last).
func RoundBucketIndex(round int) int {
	for i, e := range roundEdges {
		if round <= e[1] {
			return i
		}
	}
	return len(roundEdges) - 1
}

// Outcomes counts games by status.
type Outcomes struct {
	Finished  int64 `json:"finished"`
	Abandoned int64 `json:"abandoned"`
	Playing   int64 `json:"playing"`
}

// DurationStats is the duration histogram with its statistics (seconds).
type DurationStats struct {
	Buckets       []DurationBucket `json:"buckets"`
	MedianSeconds *float64         `json:"median_seconds"`
	P90Seconds    *float64         `json:"p90_seconds"`
	MeanSeconds   *float64         `json:"mean_seconds"`
}

// RoundStats is the rounds histogram with its statistics.
type RoundStats struct {
	Buckets []RoundBucket `json:"buckets"`
	Median  *float64      `json:"median"`
	Mean    *float64      `json:"mean"`
}

// EndReasons splits finished games by how they ended.
type EndReasons struct {
	Victory  int64 `json:"victory"`
	RoundCap int64 `json:"round_cap"`
}

// PlayersCount is one table size bar.
type PlayersCount struct {
	Players int   `json:"players"`
	Count   int64 `json:"count"`
}

// HumansCount is one humans-per-game bar.
type HumansCount struct {
	Humans int   `json:"humans"`
	Count  int64 `json:"count"`
}

// MaxRoundsCount is one max-rounds setting bar.
type MaxRoundsCount struct {
	MaxRounds int   `json:"max_rounds"`
	Count     int64 `json:"count"`
}

// Leavers is the leavers tile.
type Leavers struct {
	HumanSeats int64   `json:"human_seats"`
	LeftGame   int64   `json:"left_game"`
	Rate       float64 `json:"rate"`
}

// GamesReport is AdminGamesReport.
type GamesReport struct {
	ReportMeta
	ScanMeta
	Outcomes         Outcomes         `json:"outcomes"`
	Duration         DurationStats    `json:"duration"`
	Rounds           RoundStats       `json:"rounds"`
	EndReasons       EndReasons       `json:"end_reasons"`
	TableSize        []PlayersCount   `json:"table_size"`
	HumansPerGame    []HumansCount    `json:"humans_per_game"`
	MaxRoundsSetting []MaxRoundsCount `json:"max_rounds_setting"`
	Leavers          Leavers          `json:"leavers"`
}

// GamesAcc accumulates the games report.
type GamesAcc struct {
	rep        GamesReport
	durations  []float64
	rounds     []float64
	durBuckets [7]int64
	rndBuckets [6]int64
	tables     [2]int64 // 3, 4 players
	humans     [4]int64 // 1..4 humans
	maxRounds  map[int]int64
}

// NewGamesAcc returns an empty accumulator.
func NewGamesAcc() *GamesAcc { return &GamesAcc{maxRounds: map[int]int64{}} }

// Add counts one game with its seats.
func (a *GamesAcc) Add(g store.GameRow, seats []store.SeatRow) {
	st, _ := decodePublic(g.State)
	switch g.Status {
	case store.GameFinished:
		a.rep.Outcomes.Finished++
		a.addFinished(g, st)
	case store.GameAbandoned:
		a.rep.Outcomes.Abandoned++
	default:
		a.rep.Outcomes.Playing++
	}
	if p := playersOf(g, st); p == 3 || p == 4 {
		a.tables[p-3]++
	}
	if h := countHumans(seats); h >= 1 && h <= 4 {
		a.humans[h-1]++
	}
	a.maxRounds[g.MaxRounds]++
	for _, s := range seats {
		if s.Kind == store.SeatHuman {
			a.rep.Leavers.HumanSeats++
			if s.LeftGame {
				a.rep.Leavers.LeftGame++
			}
		}
	}
}

func (a *GamesAcc) addFinished(g store.GameRow, st publicState) {
	if g.FinishedAt != nil {
		d := max(0, *g.FinishedAt-g.StartedAt)
		a.durations = append(a.durations, float64(d))
		a.durBuckets[DurationBucketIndex(d)]++
	}
	a.rounds = append(a.rounds, float64(st.Round))
	a.rndBuckets[RoundBucketIndex(st.Round)]++
	if st.roundCapped() {
		a.rep.EndReasons.RoundCap++
	} else {
		a.rep.EndReasons.Victory++
	}
}

// Report builds the games report body (meta set by the caller).
func (a *GamesAcc) Report() GamesReport {
	r := a.rep
	r.Duration = DurationStats{Buckets: make([]DurationBucket, len(durationEdges)), MedianSeconds: Median(a.durations),
		P90Seconds: P90(a.durations), MeanSeconds: Mean(a.durations)}
	for i := range durationEdges {
		b := DurationBucket{Label: durationLabels[i], FromMinutes: durationEdges[i], Count: a.durBuckets[i]}
		if i+1 < len(durationEdges) {
			to := durationEdges[i+1]
			b.ToMinutes = &to
		}
		r.Duration.Buckets[i] = b
	}
	r.Rounds = RoundStats{Buckets: make([]RoundBucket, len(roundEdges)), Median: Median(a.rounds),
		Mean: Mean(a.rounds)}
	for i, e := range roundEdges {
		r.Rounds.Buckets[i] = RoundBucket{Label: roundLabels[i], From: e[0], To: e[1], Count: a.rndBuckets[i]}
	}
	r.TableSize = []PlayersCount{{Players: 3, Count: a.tables[0]}, {Players: 4, Count: a.tables[1]}}
	r.HumansPerGame = make([]HumansCount, 4)
	for i := range r.HumansPerGame {
		r.HumansPerGame[i] = HumansCount{Humans: i + 1, Count: a.humans[i]}
	}
	r.MaxRoundsSetting = topMaxRounds(a.maxRounds)
	r.Leavers.Rate = Rate(r.Leavers.LeftGame, r.Leavers.HumanSeats)
	return r
}

// topMaxRounds keeps the six most used settings, most used first (ties: the higher setting first).
func topMaxRounds(m map[int]int64) []MaxRoundsCount {
	out := make([]MaxRoundsCount, 0, len(m))
	for k, v := range m {
		out = append(out, MaxRoundsCount{MaxRounds: k, Count: v})
	}
	slices.SortFunc(out, func(x, y MaxRoundsCount) int {
		return cmp.Or(cmp.Compare(y.Count, x.Count), cmp.Compare(y.MaxRounds, x.MaxRounds))
	})
	return out[:min(len(out), 6)]
}
