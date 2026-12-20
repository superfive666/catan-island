package admin

import (
	"context"
	"runtime"
	"strconv"
	"time"

	"github.com/superfive666/catan-island/backend/internal/store"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// maxConcurrencyPoints bounds the concurrency series; samples are downsampled by the max per bucket.
const maxConcurrencyPoints = 500

// Health thresholds (§7.1 W9).
const (
	degradedPingMS    = 200
	degradedFallbacks = 5
	recentGamesLimit  = 8
	recentAuditLimit  = 6
	overviewDays      = 14
)

// OpsPoint is one concurrency sample.
type OpsPoint struct {
	At           string `json:"at"`
	Online       int64  `json:"online"`
	RoomsOpen    int64  `json:"rooms_open"`
	RoomsPlaying int64  `json:"rooms_playing"`
}

// Downsample keeps at most n points, each the max of its bucket (so peaks survive); input is oldest first.
func Downsample(samples []store.OpsSample, n int) []OpsPoint {
	out := []OpsPoint{}
	if len(samples) == 0 || n <= 0 {
		return out
	}
	per := (len(samples) + n - 1) / n
	for i := 0; i < len(samples); i += per {
		b := samples[i:min(i+per, len(samples))]
		p := OpsPoint{At: unixStamp(b[0].At)}
		for _, s := range b {
			p.Online, p.RoomsOpen, p.RoomsPlaying = max(p.Online, s.Online), max(p.RoomsOpen, s.RoomsOpen),
				max(p.RoomsPlaying, s.RoomsPlaying)
		}
		out = append(out, p)
	}
	return out
}

// ActivityTotals is the totals strip of the activity report.
type ActivityTotals struct {
	NewUsers         int64 `json:"new_users"`
	PlayersSeated    int64 `json:"players_seated"`
	ReturningPlayers int64 `json:"returning_players"`
	RoomsCreated     int64 `json:"rooms_created"`
	GamesStarted     int64 `json:"games_started"`
	GamesFinished    int64 `json:"games_finished"`
	GamesAbandoned   int64 `json:"games_abandoned"`
}

// ActivityDay is one day of the activity report.
type ActivityDay struct {
	Date           string `json:"date"`
	NewUsers       int64  `json:"new_users"`
	PlayersSeated  int64  `json:"players_seated"`
	RoomsCreated   int64  `json:"rooms_created"`
	GamesStarted   int64  `json:"games_started"`
	GamesFinished  int64  `json:"games_finished"`
	GamesAbandoned int64  `json:"games_abandoned"`
	GamesPlaying   int64  `json:"games_playing"`
}

// Concurrency is the sampled concurrency series.
type Concurrency struct {
	SamplingSince *string    `json:"sampling_since"`
	Points        []OpsPoint `json:"points"`
}

// ActivityReport is AdminActivityReport.
type ActivityReport struct {
	ReportMeta
	Totals      ActivityTotals `json:"totals"`
	Days        []ActivityDay  `json:"days"`
	Concurrency Concurrency    `json:"concurrency"`
}

// Activity is report R1.
func (s *Service) Activity(ctx context.Context, r Range) (ActivityReport, error) {
	rep, age, err := cached(s, rangeKey("activity", r), reportTTL, func() (ActivityReport, error) {
		return s.activity(ctx, r)
	})
	rep.CacheAgeSeconds = age
	return rep, err
}

func (s *Service) activity(ctx context.Context, r Range) (ActivityReport, error) {
	sp := r.Span()
	users, err := s.an.NewUsersByDay(ctx, sp)
	if err != nil {
		return ActivityReport{}, err
	}
	seated, err := s.an.SeatedByDay(ctx, sp)
	if err != nil {
		return ActivityReport{}, err
	}
	rooms, err := s.an.RoomsByDay(ctx, sp)
	if err != nil {
		return ActivityReport{}, err
	}
	games, err := s.an.GamesByDay(ctx, sp)
	if err != nil {
		return ActivityReport{}, err
	}
	rep := ActivityReport{ReportMeta: s.meta(r, 0), Days: make([]ActivityDay, r.Days())}
	cols := []struct {
		rows  []store.DayCount
		key   string
		set   func(*ActivityDay, int64)
		total *int64
	}{
		{users, "", func(d *ActivityDay, n int64) { d.NewUsers = n }, &rep.Totals.NewUsers},
		{seated, "", func(d *ActivityDay, n int64) { d.PlayersSeated = n }, nil},
		{rooms, "", func(d *ActivityDay, n int64) { d.RoomsCreated = n }, &rep.Totals.RoomsCreated},
		{games, store.GameFinished, func(d *ActivityDay, n int64) { d.GamesFinished = n }, &rep.Totals.GamesFinished},
		{games, store.GameAbandoned, func(d *ActivityDay, n int64) { d.GamesAbandoned = n },
			&rep.Totals.GamesAbandoned},
		{games, store.GamePlaying, func(d *ActivityDay, n int64) { d.GamesPlaying = n }, nil},
		{games, "", func(d *ActivityDay, n int64) { d.GamesStarted = n }, &rep.Totals.GamesStarted},
	}
	for i := range rep.Days {
		rep.Days[i].Date = r.Date(i)
	}
	for _, c := range cols {
		series := ZeroFill(r, c.rows, c.key)
		for i, n := range series {
			c.set(&rep.Days[i], n)
		}
		if c.total != nil {
			*c.total = sum(series)
		}
	}
	if rep.Totals.PlayersSeated, err = s.an.DistinctSeated(ctx, sp.From, sp.To); err != nil {
		return ActivityReport{}, err
	}
	if rep.Totals.ReturningPlayers, err = s.an.ReturningPlayers(ctx, sp.From, sp.To); err != nil {
		return ActivityReport{}, err
	}
	rep.Concurrency, err = s.concurrency(ctx, sp.From, sp.To)
	return rep, err
}

func (s *Service) concurrency(ctx context.Context, from, to int64) (Concurrency, error) {
	samples, err := s.an.OpsSamples(ctx, from, to)
	if err != nil {
		return Concurrency{}, err
	}
	first, err := s.an.FirstSample(ctx)
	if err != nil {
		return Concurrency{}, err
	}
	return Concurrency{SamplingSince: optStamp(first), Points: Downsample(samples, maxConcurrencyPoints)}, nil
}

// Games is report R2.
func (s *Service) Games(ctx context.Context, r Range) (GamesReport, error) {
	rep, age, err := cached(s, rangeKey("games", r), reportTTL, func() (GamesReport, error) {
		acc := NewGamesAcc()
		res, err := s.scanGamesWithSeats(ctx, r, false, acc.Add)
		if err != nil {
			return GamesReport{}, err
		}
		rep := acc.Report()
		rep.ReportMeta, rep.ScanMeta = s.meta(r, 0), ScanMeta{Truncated: res.Truncated, Scanned: res.Scanned}
		return rep, nil
	})
	rep.CacheAgeSeconds = age
	return rep, err
}

// Wins is report R4.
func (s *Service) Wins(ctx context.Context, r Range) (WinsReport, error) {
	rep, age, err := cached(s, rangeKey("wins", r), reportTTL, func() (WinsReport, error) {
		acc := NewWinsAcc()
		res, err := s.scanGamesWithSeats(ctx, r, true, acc.Add)
		if err != nil {
			return WinsReport{}, err
		}
		rep := acc.Report()
		rep.ReportMeta, rep.ScanMeta = s.meta(r, 0), ScanMeta{Truncated: res.Truncated, Scanned: res.Scanned}
		return rep, nil
	})
	rep.CacheAgeSeconds = age
	return rep, err
}

// scanGamesWithSeats loads the range's seats, then streams its games (newest first, capped) with their seats.
func (s *Service) scanGamesWithSeats(ctx context.Context, r Range, finishedOnly bool,
	add func(store.GameRow, []store.SeatRow)) (store.ScanResult, error) {
	sp := r.Span()
	seats, err := s.an.SeatsInRange(ctx, sp.From, sp.To, finishedOnly)
	if err != nil {
		return store.ScanResult{}, err
	}
	byGame := map[int64][]store.SeatRow{}
	for _, st := range seats {
		byGame[st.GameID] = append(byGame[st.GameID], st)
	}
	return s.an.ScanGames(ctx, sp.From, sp.To, finishedOnly, func(g store.GameRow) { add(g, byGame[g.ID]) })
}

// Dice is report R3.
func (s *Service) Dice(ctx context.Context, r Range) (DiceReport, error) {
	rep, age, err := cached(s, rangeKey("dice", r), reportTTL, func() (DiceReport, error) {
		var acc DiceAcc
		sp := r.Span()
		res, err := s.an.ScanActions(ctx, sp.From, sp.To, `{"type":"roll",`, acc.Add)
		if err != nil {
			return DiceReport{}, err
		}
		rep := acc.Report()
		rep.ReportMeta, rep.ScanMeta = s.meta(r, 0), ScanMeta{Truncated: res.Truncated, Scanned: res.Scanned}
		return rep, nil
	})
	rep.CacheAgeSeconds = age
	return rep, err
}

// Economy is report R5.
func (s *Service) Economy(ctx context.Context, r Range) (EconomyReport, error) {
	rep, age, err := cached(s, rangeKey("economy", r), reportTTL, func() (EconomyReport, error) {
		var acc EconomyAcc
		sp := r.Span()
		res, err := s.an.ScanActions(ctx, sp.From, sp.To, "", acc.Add)
		if err != nil {
			return EconomyReport{}, err
		}
		rep := acc.Report()
		rep.ReportMeta, rep.ScanMeta = s.meta(r, 0), ScanMeta{Truncated: res.Truncated, Scanned: res.Scanned}
		return rep, nil
	})
	rep.CacheAgeSeconds = age
	return rep, err
}

// ActorDay is one day of the actors report.
type ActorDay struct {
	Date string `json:"date"`
	ActorCounts
}

// FallbackGameView is one row of the fallback table.
type FallbackGameView struct {
	GameID     int64  `json:"game_id"`
	RoomNumber string `json:"room_number"`
	StartedAt  string `json:"started_at"`
	Fallbacks  int64  `json:"fallbacks"`
}

// ActorsReport is AdminActorsReport.
type ActorsReport struct {
	ReportMeta
	Totals         ActorCounts        `json:"totals"`
	Days           []ActorDay         `json:"days"`
	TimeoutShare   float64            `json:"timeout_share"`
	FallbackGames  []FallbackGameView `json:"fallback_games"`
	Seats          KindCounts         `json:"seats"`
	Games          int64              `json:"games"`
	ActionsPerGame float64            `json:"actions_per_game"`
}

// Actors is report R6 (bots and pace).
func (s *Service) Actors(ctx context.Context, r Range) (ActorsReport, error) {
	rep, age, err := cached(s, rangeKey("actors", r), reportTTL, func() (ActorsReport, error) {
		return s.actors(ctx, r)
	})
	rep.CacheAgeSeconds = age
	return rep, err
}

func (s *Service) actors(ctx context.Context, r Range) (ActorsReport, error) {
	sp := r.Span()
	rows, err := s.an.ActionsByDay(ctx, sp)
	if err != nil {
		return ActorsReport{}, err
	}
	rep := ActorsReport{ReportMeta: s.meta(r, 0), Days: make([]ActorDay, r.Days()), FallbackGames: []FallbackGameView{}}
	for i := range rep.Days {
		rep.Days[i].Date = r.Date(i)
	}
	for _, actor := range []string{store.ActorHuman, store.ActorBot, store.ActorTimeout, store.ActorFallback} {
		for i, n := range ZeroFill(r, rows, actor) {
			rep.Days[i].add(actor, n)
			rep.Totals.add(actor, n)
		}
	}
	rep.TimeoutShare = Rate(rep.Totals.Timeout, rep.Totals.Human+rep.Totals.Timeout)
	fb, err := s.an.FallbackGames(ctx, sp.From, sp.To)
	if err != nil {
		return ActorsReport{}, err
	}
	for _, f := range fb {
		rep.FallbackGames = append(rep.FallbackGames, FallbackGameView{GameID: f.GameID, RoomNumber: f.RoomNumber,
			StartedAt: unixStamp(f.StartedAt), Fallbacks: f.Fallbacks})
	}
	seats, err := s.an.SeatsInRange(ctx, sp.From, sp.To, false)
	if err != nil {
		return ActorsReport{}, err
	}
	for _, st := range seats {
		if st.Kind == store.SeatHuman {
			rep.Seats.Human++
		} else {
			rep.Seats.Bot++
		}
	}
	games, actions, err := s.an.GamesAndActions(ctx, sp.From, sp.To)
	if err != nil {
		return ActorsReport{}, err
	}
	rep.Games = games
	rep.ActionsPerGame = Rate(actions, games)
	return rep, nil
}

// LiveCounts is the live block of the overview.
type LiveCounts struct {
	OnlinePlayers int `json:"online_players"`
	RoomsOpen     int `json:"rooms_open"`
	RoomsPlaying  int `json:"rooms_playing"`
	HumansSeated  int `json:"humans_seated"`
	BotsSeated    int `json:"bots_seated"`
}

// DayTotalsView is AdminDayTotals.
type DayTotalsView struct {
	Date           string `json:"date"`
	NewUsers       int64  `json:"new_users"`
	PlayersSeated  int64  `json:"players_seated"`
	GamesStarted   int64  `json:"games_started"`
	GamesFinished  int64  `json:"games_finished"`
	GamesAbandoned int64  `json:"games_abandoned"`
}

// OverviewTotals are the lifetime totals.
type OverviewTotals struct {
	Users          int64 `json:"users"`
	BannedUsers    int64 `json:"banned_users"`
	GamesFinished  int64 `json:"games_finished"`
	GamesAbandoned int64 `json:"games_abandoned"`
	Actions        int64 `json:"actions"`
}

// SeriesDay is one day of the 14-day series.
type SeriesDay struct {
	Date          string `json:"date"`
	GamesStarted  int64  `json:"games_started"`
	GamesFinished int64  `json:"games_finished"`
	NewUsers      int64  `json:"new_users"`
	PlayersSeated int64  `json:"players_seated"`
}

// Health is the health widget.
type Health struct {
	Status        string  `json:"status"`
	UptimeSeconds int64   `json:"uptime_seconds"`
	DBPingMS      float64 `json:"db_ping_ms"`
	Goroutines    int     `json:"goroutines"`
	HeapBytes     uint64  `json:"heap_bytes"`
	Fallbacks24h  int64   `json:"fallbacks_24h"`
	Abandoned24h  int64   `json:"abandoned_24h"`
}

// Overview is AdminOverview.
type Overview struct {
	GeneratedAt    string         `json:"generated_at"`
	TZOffset       int            `json:"tz_offset"`
	Live           LiveCounts     `json:"live"`
	Today          DayTotalsView  `json:"today"`
	Yesterday      DayTotalsView  `json:"yesterday"`
	Totals         OverviewTotals `json:"totals"`
	Series14d      []SeriesDay    `json:"series_14d"`
	Concurrency24h []OpsPoint     `json:"concurrency_24h"`
	Health         Health         `json:"health"`
	RecentGames    []GameSummary  `json:"recent_games"`
	RecentAudit    []AuditView    `json:"recent_audit"`
}

// Overview is the dashboard (§7.1): live counts are always fresh, the rest cached 10 s per offset.
func (s *Service) Overview(ctx context.Context, tzOffset int) (Overview, error) {
	ov, _, err := cached(s, "overview|"+itoa(int64(tzOffset)), overviewTTL, func() (Overview, error) {
		return s.overview(ctx, tzOffset)
	})
	if err != nil {
		return Overview{}, err
	}
	c := s.rooms.AdminCounts(ctx)
	ov.Live = LiveCounts{OnlinePlayers: s.hub.Count(), RoomsOpen: c.Open, RoomsPlaying: c.Playing,
		HumansSeated: c.HumansSeated, BotsSeated: c.BotsSeated}
	return ov, nil
}

// LocalDate is the local midnight (as a UTC date value) of t at offset tz minutes.
func LocalDate(t time.Time, tzOffset int) time.Time {
	l := t.UTC().Add(time.Duration(tzOffset) * time.Minute)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *Service) overview(ctx context.Context, tz int) (Overview, error) {
	now := s.now()
	today := LocalDate(now, tz)
	ov := Overview{GeneratedAt: stamp(now), TZOffset: tz}
	var err error
	if ov.Today, err = s.dayTotals(ctx, NewRange(today, today, tz)); err != nil {
		return Overview{}, err
	}
	yesterday := today.AddDate(0, 0, -1)
	if ov.Yesterday, err = s.dayTotals(ctx, NewRange(yesterday, yesterday, tz)); err != nil {
		return Overview{}, err
	}
	if ov.Series14d, err = s.series(ctx, NewRange(today.AddDate(0, 0, 1-overviewDays), today, tz)); err != nil {
		return Overview{}, err
	}
	if ov.Totals, err = s.allTime(ctx); err != nil {
		return Overview{}, err
	}
	samples, err := s.an.OpsSamples(ctx, now.Add(-24*time.Hour).Unix(), now.Unix()+1)
	if err != nil {
		return Overview{}, err
	}
	ov.Concurrency24h = Downsample(samples, maxConcurrencyPoints)
	if ov.Health, err = s.health(ctx, now); err != nil {
		return Overview{}, err
	}
	if ov.RecentGames, err = s.recentGames(ctx, now); err != nil {
		return Overview{}, err
	}
	entries, _, err := s.st.ListAudit(ctx, store.AuditFilter{}, recentAuditLimit, 0)
	if err != nil {
		return Overview{}, err
	}
	ov.RecentAudit = auditViews(entries)
	return ov, nil
}

func (s *Service) dayTotals(ctx context.Context, r Range) (DayTotalsView, error) {
	sp := r.Span()
	t, err := s.an.Totals(ctx, sp.From, sp.To)
	return DayTotalsView{Date: date(r.From), NewUsers: t.NewUsers, PlayersSeated: t.PlayersSeated,
		GamesStarted: t.GamesStarted, GamesFinished: t.GamesFinished, GamesAbandoned: t.GamesAbandoned}, err
}

func (s *Service) series(ctx context.Context, r Range) ([]SeriesDay, error) {
	sp := r.Span()
	games, err := s.an.GamesByDay(ctx, sp)
	if err != nil {
		return nil, err
	}
	users, err := s.an.NewUsersByDay(ctx, sp)
	if err != nil {
		return nil, err
	}
	seated, err := s.an.SeatedByDay(ctx, sp)
	if err != nil {
		return nil, err
	}
	started, finished := ZeroFill(r, games, ""), ZeroFill(r, games, store.GameFinished)
	newUsers, seats := ZeroFill(r, users, ""), ZeroFill(r, seated, "")
	out := make([]SeriesDay, r.Days())
	for i := range out {
		out[i] = SeriesDay{Date: r.Date(i), GamesStarted: started[i], GamesFinished: finished[i],
			NewUsers: newUsers[i], PlayersSeated: seats[i]}
	}
	return out, nil
}

func (s *Service) allTime(ctx context.Context) (OverviewTotals, error) {
	t, err := s.an.AllTimeTotals(ctx)
	return OverviewTotals{Users: t.Users, BannedUsers: t.BannedUsers, GamesFinished: t.GamesFinished,
		GamesAbandoned: t.GamesAbandoned, Actions: t.Actions}, err
}

func (s *Service) health(ctx context.Context, now time.Time) (Health, error) {
	h := Health{Status: "ok", UptimeSeconds: int64(now.Sub(s.started) / time.Second),
		Goroutines: runtime.NumGoroutine()}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	h.HeapBytes = ms.HeapAlloc
	h.DBPingMS = s.pingMS(ctx)
	since := now.Add(-24 * time.Hour).Unix()
	var err error
	if h.Fallbacks24h, err = s.an.FallbacksSince(ctx, since); err != nil {
		return Health{}, err
	}
	if h.Abandoned24h, err = s.an.AbandonedSince(ctx, since); err != nil {
		return Health{}, err
	}
	if h.DBPingMS < 0 || h.DBPingMS > degradedPingMS || h.Fallbacks24h >= degradedFallbacks {
		h.Status = "degraded"
	}
	h.DBPingMS = max(h.DBPingMS, 0)
	return h, nil
}

// pingMS times a ping of the main handle; -1 when the database does not answer.
func (s *Service) pingMS(ctx context.Context) float64 {
	start := time.Now()
	if err := s.st.Ping(ctx); err != nil {
		return -1
	}
	return Round4(float64(time.Since(start).Microseconds()) / 1000)
}

func (s *Service) recentGames(ctx context.Context, now time.Time) ([]GameSummary, error) {
	games, err := s.an.RecentGames(ctx, recentGamesLimit)
	if err != nil {
		return nil, err
	}
	return s.summaries(ctx, games, now)
}

func (s *Service) summaries(ctx context.Context, games []store.GameRow, now time.Time) ([]GameSummary, error) {
	out := make([]GameSummary, 0, len(games))
	for _, g := range games {
		seats, err := s.an.GameSeats(ctx, g.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, Summarize(g, seats, now.Unix()))
	}
	return out, nil
}
