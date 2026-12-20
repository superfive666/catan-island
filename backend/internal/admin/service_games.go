package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/room"
	"github.com/superfive666/catan-island/backend/internal/store"
)

// maxGameLogRows bounds the per-game action log read for the game detail.
const maxGameLogRows = 5000

// errOperatorQuarantine is the logged cause of an operator force-close.
var errOperatorQuarantine = errors.New("quarantined by the operator")

// LiveRooms lists every live table (§7.4), newest activity first.
func (s *Service) LiveRooms(ctx context.Context) LiveRooms {
	now := s.now()
	out := LiveRooms{GeneratedAt: stamp(now), Rooms: []LiveRoom{}}
	for _, r := range s.rooms.AdminSnapshot(ctx) {
		lr := LiveRoom{Number: r.Number, Status: r.Status, HasPassword: r.HasPassword, MaxPlayers: r.MaxPlayers,
			MaxRounds: r.MaxRounds, Owner: LiveOwner{UserID: r.OwnerID, Nickname: r.OwnerNickname},
			CreatedAt: stamp(r.CreatedAt), UpdatedAt: stamp(r.UpdatedAt),
			IdleSeconds: max(0, int64(now.Sub(r.UpdatedAt).Seconds())), Seats: make([]LiveSeat, 0, len(r.Seats))}
		for _, st := range r.Seats {
			lr.Seats = append(lr.Seats, liveSeat(st))
		}
		if g := r.Game; g != nil {
			lr.Game = &LiveGame{ID: g.ID, Phase: g.Phase, Round: g.Round, CurrentSeat: g.CurrentSeat,
				Version: g.Version, PublicVP: append([]int{}, g.PublicVP...)}
		}
		out.Rooms = append(out.Rooms, lr)
	}
	return out
}

func liveSeat(st room.AdminSeat) LiveSeat {
	ls := LiveSeat{Seat: st.Seat, Kind: st.Kind, LeftGame: st.LeftGame}
	if st.Kind == store.SeatHuman {
		uid, nick := st.UserID, st.Nickname
		ls.UserID, ls.Nickname = &uid, &nick
		if !st.LeftGame {
			online := st.Online
			ls.Online = &online
		}
		return ls
	}
	ls.BotName = optString(st.BotName)
	return ls
}

// Quarantine force-closes a live room through the quarantine path and audits it.
func (s *Service) Quarantine(ctx context.Context, a Actor, number, reason string) (RoomActionResult, error) {
	reason, err := ValidateReason(reason, false)
	if err != nil {
		return RoomActionResult{}, err
	}
	gameID, err := s.rooms.AdminQuarantine(ctx, number, errOperatorQuarantine)
	if err != nil {
		return RoomActionResult{}, classify(err)
	}
	res := RoomActionResult{RoomNumber: number, Effect: "quarantined"}
	detail := map[string]any{"reason": reason, "room_number": number}
	if gameID > 0 {
		res.GameID = &gameID
		detail["game_id"] = gameID
	}
	if err := s.st.AppendAudit(ctx, s.audit(a, ActQuarantineRoom, store.AuditRoom, number, detail)); err != nil {
		s.log.Error("admin: audit quarantine failed", "room", number, "err", err)
	}
	s.cache.Clear()
	return res, nil
}

// ListGames is the game history (§7.4).
func (s *Service) ListGames(ctx context.Context, q store.GameQuery) (GameList, error) {
	q.Now = s.now().Unix()
	rows, total, err := s.an.ListGames(ctx, q)
	if errors.Is(err, store.ErrBadSort) {
		return GameList{}, fmt.Errorf("%w: unknown sort", ErrInvalidArgument)
	}
	if err != nil {
		return GameList{}, classify(err)
	}
	games, err := s.summaries(ctx, rows, s.now())
	if err != nil {
		return GameList{}, classify(err)
	}
	return GameList{Total: total, Limit: q.Limit, Offset: q.Offset, Games: games}, nil
}

// GameDetail is one game (§7.4). Full VP is shown only for a finished game at game_over, when every player sees
// it too; the state is decoded here and only integers leave.
func (s *Service) GameDetail(ctx context.Context, id int64) (GameDetail, error) {
	g, err := s.an.GameByID(ctx, id)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	seats, err := s.an.GameSeats(ctx, id)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	sum := Summarize(g, seats, s.now().Unix())
	pub, _ := decodePublic(g.State)
	d := GameDetail{ID: g.ID, RoomNumber: g.RoomNumber, Status: g.Status, StartedAt: sum.StartedAt,
		FinishedAt: sum.FinishedAt, DurationSeconds: sum.DurationSeconds, Rounds: sum.Rounds,
		MaxRounds: g.MaxRounds, Players: sum.Players, Humans: sum.Humans, Bots: sum.Bots, Actions: sum.Actions,
		Phase: pub.Phase, Winner: sum.Winner, Seats: []GameSeatView{}, ActionTypes: map[string]int64{},
		Awards: Awards{LongestRouteSeat: seatOrNil(pub.LongestRoute, pub), LargestArmySeat: seatOrNil(pub.LargestArmy,
			pub)}}
	if pub.Config.MaxRounds > 0 {
		d.MaxRounds = pub.Config.MaxRounds
	}
	if err := s.gameLog(ctx, id, &d); err != nil {
		return GameDetail{}, classify(err)
	}
	actors, err := s.an.GameActorCounts(ctx, id)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	public, full := points(g)
	for _, st := range seats {
		d.Seats = append(d.Seats, seatView(g, st, pub, public, full, actors))
	}
	return d, nil
}

// seatOrNil maps the engine's "no holder" (-1) to null.
func seatOrNil(seat int, s publicState) *int {
	if seat < 0 || seat >= len(s.Players) {
		return nil
	}
	return &seat
}

// points derives public VP per seat and, only for a finished game at game_over, full VP. The decoded state never
// leaves this function.
func points(g store.GameRow) (public []int, full []int) {
	var st game.State
	if err := json.Unmarshal([]byte(g.State), &st); err != nil {
		return nil, nil
	}
	public = make([]int, len(st.Players))
	for i := range st.Players {
		public[i] = st.PublicVP(i)
	}
	if g.Status == store.GameFinished && st.Phase == game.PhaseGameOver {
		full = make([]int, len(st.Players))
		for i := range st.Players {
			full[i] = st.VP(i)
		}
	}
	return public, full
}

func seatView(g store.GameRow, st store.SeatRow, pub publicState, public, full []int,
	actors []store.KeyCount) GameSeatView {
	v := GameSeatView{Seat: st.Seat, Kind: st.Kind, UserID: st.UserID, Nickname: st.Nickname, BotName: st.BotName,
		LeftGame: st.LeftGame, TurnPosition: pub.turnPosition(st.Seat),
		Outcome: gameOutcome(g.Status, g.WinnerSeat, st.Seat, st.LeftGame && st.Kind == store.SeatHuman)}
	if st.Seat < len(public) {
		v.PublicVP = public[st.Seat]
	}
	if st.Seat < len(full) {
		vp := full[st.Seat]
		v.VP = &vp
	}
	if st.Seat < len(pub.Players) {
		v.KnightsPlayed, v.RouteLength = pub.Players[st.Seat].Knights, pub.Players[st.Seat].RouteLength
	}
	for _, k := range actors {
		if k.Seat == st.Seat {
			v.Actions.add(k.Key, k.N)
		}
	}
	return v
}

// gameLog counts the game's action types and dice sums from its log (≤ 5000 rows).
func (s *Service) gameLog(ctx context.Context, id int64, d *GameDetail) error {
	sums := make([]int64, 11)
	err := s.an.GameActionLog(ctx, id, maxGameLogRows, func(r store.ActionRow) {
		typ := actionType(r.Action)
		if typ == "" {
			return
		}
		d.ActionTypes[typ]++
		if a, b, ok := rollFaces(r.Action); ok {
			d.Dice.Rolls++
			sums[a+b-2]++
		}
	})
	d.Dice.Sums = sums
	return err
}

// actionType returns the action's type when it is a plain identifier (bounds the map's keys).
func actionType(raw string) string {
	a, ok := decodeAction(raw)
	if !ok || len(a.Type) > 32 || strings.Trim(a.Type, "abcdefghijklmnopqrstuvwxyz_") != "" {
		return ""
	}
	return a.Type
}
