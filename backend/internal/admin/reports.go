package admin

import (
	"encoding/json"
	"math"
	"slices"
	"time"

	"github.com/superfive666/catan-island/backend/internal/store"
)

// Pure report math (docs/ADMIN-DESIGN.md §7): day buckets, zero-fill, medians, χ² and the dice verdict, and the
// narrow decoders of stored engine JSON. Nothing here touches I/O or the clock.

const daySeconds = 86400

// Range is a validated report range: whole local days [From, To] at a fixed UTC offset (minutes).
type Range struct {
	From     time.Time // local midnight of the first day, as a UTC date
	To       time.Time // local midnight of the last day, as a UTC date
	TZOffset int
}

// NewRange builds a range from two dates (00:00 UTC values) and an offset in minutes.
func NewRange(from, to time.Time, tzOffset int) Range {
	return Range{From: from, To: to, TZOffset: tzOffset}
}

// Days is the number of days in the range.
func (r Range) Days() int { return int(r.To.Sub(r.From)/(daySeconds*time.Second)) + 1 }

// Span is the range as unix seconds [a, b) with the day-bucket offset.
func (r Range) Span() store.Span {
	off := int64(r.TZOffset) * 60
	return store.Span{From: r.From.Unix() - off, To: r.To.Unix() + daySeconds - off, Offset: off}
}

// View is the AdminRange form.
func (r Range) View() RangeView {
	return RangeView{From: date(r.From), To: date(r.To), TZOffset: r.TZOffset, Days: r.Days()}
}

// firstDay is the day bucket ((t + off) / 86400) of the first day.
func (r Range) firstDay() int64 { return r.From.Unix() / daySeconds }

// Date is the YYYY-MM-DD of day i of the range.
func (r Range) Date(i int) string { return date(r.From.AddDate(0, 0, i)) }

// DayBucket is the local date of unix time t at offset tz (minutes): (t + tz*60) / 86400, as YYYY-MM-DD.
func DayBucket(t int64, tzOffset int) string {
	return date(time.Unix(floorDiv(t+int64(tzOffset)*60, daySeconds)*daySeconds, 0))
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func date(t time.Time) string { return t.UTC().Format("2006-01-02") }

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func unixStamp(t int64) string { return stamp(time.Unix(t, 0)) }

func optStamp(t *int64) *string {
	if t == nil {
		return nil
	}
	s := unixStamp(*t)
	return &s
}

// ZeroFill spreads day counts over the range: one entry per day, zero where a day has no row. Rows outside the
// range (cannot happen for well-formed queries) are ignored. key filters keyed rows ("" keeps every row).
func ZeroFill(r Range, rows []store.DayCount, key string) []int64 {
	out := make([]int64, r.Days())
	first := r.firstDay()
	for _, d := range rows {
		if key != "" && d.Key != key {
			continue
		}
		if i := d.Day - first; i >= 0 && i < int64(len(out)) {
			out[i] += d.N
		}
	}
	return out
}

func sum(xs []int64) int64 {
	var n int64
	for _, x := range xs {
		n += x
	}
	return n
}

// Round4 rounds a rate to 4 decimals (§8.1); NaN and infinities become 0.
func Round4(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return math.Round(x*1e4) / 1e4
}

// Rate is n/d rounded to 4 decimals, 0 when d is 0.
func Rate(n, d int64) float64 {
	if d == 0 {
		return 0
	}
	return Round4(float64(n) / float64(d))
}

// Median of xs (average of the middle two for an even count); nil when empty.
func Median(xs []float64) *float64 {
	if len(xs) == 0 {
		return nil
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	m := s[len(s)/2]
	if len(s)%2 == 0 {
		m = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	m = Round4(m)
	return &m
}

// P90 is the nearest-rank 90th percentile; nil when empty.
func P90(xs []float64) *float64 {
	if len(xs) == 0 {
		return nil
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	i := int(math.Ceil(0.9*float64(len(s)))) - 1
	v := s[max(i, 0)]
	return &v
}

// Mean of xs rounded to 4 decimals; nil when empty.
func Mean(xs []float64) *float64 {
	if len(xs) == 0 {
		return nil
	}
	var t float64
	for _, x := range xs {
		t += x
	}
	m := Round4(t / float64(len(xs)))
	return &m
}

// Chi-square critical values (§7.2 R3).
const (
	sumsDF      = 10
	sumsCrit05  = 18.307
	sumsCrit01  = 23.209
	facesDF     = 5
	facesCrit05 = 11.070
	facesCrit01 = 15.086
	minRolls    = 180
)

// Dice verdicts.
const (
	VerdictInsufficient = "insufficient_data"
	VerdictOK           = "ok"
	VerdictWatch        = "watch"
	VerdictSuspicious   = "suspicious"
)

// SumWays is the number of two-dice combinations giving sum s (2..12).
func SumWays(s int) int {
	if s < 2 || s > 12 {
		return 0
	}
	return 6 - abs(s-7)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// ChiSquare is Σ (observed − expected)² / expected over the cells with a positive expectation.
func ChiSquare(observed []int64, expected []float64) float64 {
	var x float64
	for i, o := range observed {
		if e := expected[i]; e > 0 {
			d := float64(o) - e
			x += d * d / e
		}
	}
	return x
}

// Verdict grades the two χ² statistics: too few rolls is insufficient_data, either above the .01 critical value
// suspicious, either above the .05 value watch, else ok.
func Verdict(rolls int64, sums, faces float64) string {
	switch {
	case rolls < minRolls:
		return VerdictInsufficient
	case sums > sumsCrit01 || faces > facesCrit01:
		return VerdictSuspicious
	case sums > sumsCrit05 || faces > facesCrit05:
		return VerdictWatch
	}
	return VerdictOK
}

// publicState is the only part of games.state_json the admin decodes for lists and reports: public fields. Hands,
// development cards and the deck are not even declared, so they are skipped by the decoder.
type publicState struct {
	Phase  string `json:"phase"`
	Round  int    `json:"round"`
	Config struct {
		Players   int `json:"players"`
		MaxRounds int `json:"max_rounds"`
	} `json:"config"`
	TurnOrder    []int `json:"turn_order"`
	Winner       int   `json:"winner"`
	LongestRoute int   `json:"longest_route"`
	LargestArmy  int   `json:"largest_army"`
	Players      []struct {
		Knights     int `json:"knights"`
		RouteLength int `json:"route_length"`
	} `json:"players"`
}

// decodePublic decodes the public fields of a stored state; a row that does not decode yields the zero value.
func decodePublic(raw string) (publicState, bool) {
	var s publicState
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return publicState{}, false
	}
	return s, true
}

// turnPosition is the 1-based position of seat in the turn order, or 0 when absent.
func (s publicState) turnPosition(seat int) int {
	if i := slices.Index(s.TurnOrder, seat); i >= 0 {
		return i + 1
	}
	return 0
}

// roundCapped reports a finished game that ended by the round cap rather than a victory (§7.2 R2).
func (s publicState) roundCapped() bool {
	return s.Config.MaxRounds > 0 && s.Round >= s.Config.MaxRounds
}

// actionDoc is the stored engine action, narrowed to the fields the reports read. Zero-valued fields are omitted
// by the engine, so a missing key never means "absent" (§6.1).
type actionDoc struct {
	Type     string         `json:"type"`
	Dice     []int          `json:"dice"`
	Resource string         `json:"resource"`
	A        string         `json:"a"`
	B        string         `json:"b"`
	GiveOne  string         `json:"give_one"`
	GetOne   string         `json:"get_one"`
	Cards    map[string]int `json:"cards"`
	Response string         `json:"response"`
}

func decodeAction(raw string) (actionDoc, bool) {
	var a actionDoc
	if err := json.Unmarshal([]byte(raw), &a); err != nil || a.Type == "" {
		return actionDoc{}, false
	}
	return a, true
}

// Resources is the order of every per-resource array.
var Resources = []string{"brick", "lumber", "wool", "grain", "ore"}

func resourceIndex(r string) int { return slices.Index(Resources, r) }

// rollFaces returns the two faces of a roll action, or false when the row is malformed or a face is outside 1..6.
func rollFaces(raw string) (int, int, bool) {
	a, ok := decodeAction(raw)
	if !ok || a.Type != "roll" || len(a.Dice) != 2 {
		return 0, 0, false
	}
	d1, d2 := a.Dice[0], a.Dice[1]
	if d1 < 1 || d1 > 6 || d2 < 1 || d2 > 6 {
		return 0, 0, false
	}
	return d1, d2, true
}
