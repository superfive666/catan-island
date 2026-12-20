package admin

import (
	"cmp"
	"slices"

	"github.com/superfive666/catan-island/backend/internal/store"
)

// KindCounts splits by seat kind.
type KindCounts struct {
	Human int64 `json:"human"`
	Bot   int64 `json:"bot"`
}

// KindRates are win rates by seat kind.
type KindRates struct {
	Human float64 `json:"human"`
	Bot   float64 `json:"bot"`
}

// PositionStat is the win rate of one turn position.
type PositionStat struct {
	Position int     `json:"position"`
	Games    int64   `json:"games"`
	Wins     int64   `json:"wins"`
	Rate     float64 `json:"rate"`
}

// HumansStat is one table mix group.
type HumansStat struct {
	Humans    int   `json:"humans"`
	Games     int64 `json:"games"`
	HumanWins int64 `json:"human_wins"`
	BotWins   int64 `json:"bot_wins"`
}

// TopPlayer is one leaderboard row.
type TopPlayer struct {
	UserID   int64   `json:"user_id"`
	Nickname string  `json:"nickname"`
	Games    int64   `json:"games"`
	Wins     int64   `json:"wins"`
	WinRate  float64 `json:"win_rate"`
}

// WinsReport is AdminWinsReport.
type WinsReport struct {
	ReportMeta
	ScanMeta
	FinishedGames  int64          `json:"finished_games"`
	WinnerKind     KindCounts     `json:"winner_kind"`
	SeatWinRates   KindRates      `json:"seat_win_rates"`
	ByTurnPosition []PositionStat `json:"by_turn_position"`
	ByHumans       []HumansStat   `json:"by_humans"`
	RoundCapWins   int64          `json:"round_cap_wins"`
	TopPlayers     []TopPlayer    `json:"top_players"`
}

// WinsAcc accumulates finished games with a winner.
type WinsAcc struct {
	rep       WinsReport
	seats     KindCounts // seats per kind over finished games
	seatWins  KindCounts
	positions [4]PositionStat
	humans    [4]HumansStat
	players   map[int64]*TopPlayer
}

// NewWinsAcc returns an empty accumulator.
func NewWinsAcc() *WinsAcc {
	w := &WinsAcc{players: map[int64]*TopPlayer{}}
	for i := range w.positions {
		w.positions[i].Position = i + 1
		w.humans[i].Humans = i + 1
	}
	return w
}

// Add counts one finished game with its seats; games without a winner are ignored.
func (w *WinsAcc) Add(g store.GameRow, seats []store.SeatRow) {
	if g.Status != store.GameFinished || g.WinnerSeat == nil {
		return
	}
	winner := *g.WinnerSeat
	st, _ := decodePublic(g.State)
	w.rep.FinishedGames++
	if st.roundCapped() {
		w.rep.RoundCapWins++
	}
	winKind := store.SeatBot
	for _, s := range seats {
		kind := seatPlayedBy(s)
		won := s.Seat == winner
		w.countSeat(kind, won)
		if won {
			winKind = kind
		}
		if s.Kind == store.SeatHuman && s.UserID != nil {
			w.countPlayer(s, won && kind == store.SeatHuman)
		}
	}
	if winKind == store.SeatHuman {
		w.rep.WinnerKind.Human++
	} else {
		w.rep.WinnerKind.Bot++
	}
	for i := range min(len(st.TurnOrder), 4) {
		w.positions[i].Games++
		if st.TurnOrder[i] == winner {
			w.positions[i].Wins++
		}
	}
	if h := countHumans(seats); h >= 1 && h <= 4 {
		w.humans[h-1].Games++
		if winKind == store.SeatHuman {
			w.humans[h-1].HumanWins++
		} else {
			w.humans[h-1].BotWins++
		}
	}
}

func (w *WinsAcc) countSeat(kind string, won bool) {
	if kind == store.SeatHuman {
		w.seats.Human++
		if won {
			w.seatWins.Human++
		}
		return
	}
	w.seats.Bot++
	if won {
		w.seatWins.Bot++
	}
}

func (w *WinsAcc) countPlayer(s store.SeatRow, won bool) {
	p := w.players[*s.UserID]
	if p == nil {
		p = &TopPlayer{UserID: *s.UserID}
		w.players[*s.UserID] = p
	}
	if s.Nickname != nil {
		p.Nickname = *s.Nickname
	}
	p.Games++
	if won {
		p.Wins++
	}
}

// Report builds the wins report body (meta set by the caller).
func (w *WinsAcc) Report() WinsReport {
	r := w.rep
	r.SeatWinRates = KindRates{Human: Rate(w.seatWins.Human, w.seats.Human), Bot: Rate(w.seatWins.Bot, w.seats.Bot)}
	r.ByTurnPosition = make([]PositionStat, 4)
	for i, p := range w.positions {
		p.Rate = Rate(p.Wins, p.Games)
		r.ByTurnPosition[i] = p
	}
	r.ByHumans = append([]HumansStat{}, w.humans[:]...)
	r.TopPlayers = topPlayers(w.players)
	return r
}

// topPlayers ranks users with at least one win: most wins, then more games, then the lower id; ten at most.
func topPlayers(m map[int64]*TopPlayer) []TopPlayer {
	out := []TopPlayer{}
	for _, p := range m {
		if p.Wins > 0 {
			q := *p
			q.WinRate = Rate(q.Wins, q.Games)
			out = append(out, q)
		}
	}
	slices.SortFunc(out, func(a, b TopPlayer) int {
		return cmp.Or(cmp.Compare(b.Wins, a.Wins), cmp.Compare(b.Games, a.Games), cmp.Compare(a.UserID, b.UserID))
	})
	return out[:min(len(out), 10)]
}
