package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/superfive666/catan-island/backend/internal/room"
	"github.com/superfive666/catan-island/backend/internal/store"
)

// Actor is the authenticated operator request: where it came from and which admin session made it (audit).
type Actor struct {
	IP         string
	SessionID8 string
}

// maxReasonRunes bounds ban, unban and quarantine reasons.
const maxReasonRunes = 200

// ValidateReason trims a reason and checks it is 1-200 runes without control characters. With optional set, an
// empty reason is allowed and returned as "".
func ValidateReason(reason string, optional bool) (string, error) {
	r := strings.TrimSpace(reason)
	if r == "" && optional {
		return "", nil
	}
	if !utf8.ValidString(r) || r == "" || utf8.RuneCountInString(r) > maxReasonRunes {
		return "", fmt.Errorf("%w: reason must be 1-%d characters", ErrInvalidArgument, maxReasonRunes)
	}
	for _, c := range r {
		if unicode.IsControl(c) {
			return "", fmt.Errorf("%w: reason must not contain control characters", ErrInvalidArgument)
		}
	}
	return r, nil
}

func (s *Service) summary(u store.UserRow) UserSummary {
	sum := UserSummary{ID: u.ID, Nickname: u.Nickname, Kind: u.Kind, Gender: u.Gender,
		CreatedAt: unixStamp(u.CreatedAt), LastLoginAt: optStamp(u.LastLoginAt),
		Stats: UserStats{GamesPlayed: u.GamesPlayed, Wins: u.Wins, Losses: u.Losses,
			WinRate: Rate(u.Wins, u.GamesPlayed)},
		Status: "active", Online: s.hub.Connected(u.ID)}
	if u.BannedAt != nil {
		sum.Status = "banned"
	}
	if n, ok := s.rooms.UserRoomNumber(u.ID); ok {
		sum.InRoom = &n
	}
	return sum
}

// ListUsers is the user list (§7.3); q has been validated and lowercased, the sort whitelisted, by the caller.
func (s *Service) ListUsers(ctx context.Context, q store.UserQuery) (UserList, error) {
	rows, total, err := s.an.ListUsers(ctx, q)
	if errors.Is(err, store.ErrBadSort) {
		return UserList{}, fmt.Errorf("%w: unknown sort", ErrInvalidArgument)
	}
	if err != nil {
		return UserList{}, classify(err)
	}
	out := UserList{Total: total, Limit: q.Limit, Offset: q.Offset, Users: make([]UserSummary, 0, len(rows))}
	for _, u := range rows {
		out.Users = append(out.Users, s.summary(u))
	}
	return out, nil
}

func (s *Service) user(ctx context.Context, id int64) (UserSummary, error) {
	u, err := s.an.UserByID(ctx, id)
	if err != nil {
		return UserSummary{}, classify(err)
	}
	return s.summary(u), nil
}

// gameOutcome is a seat's outcome: playing / abandoned for unfinished games, left for a human who left, then
// won or lost.
func gameOutcome(status string, winner *int, seat int, left bool) string {
	switch {
	case status == store.GamePlaying:
		return "playing"
	case status == store.GameAbandoned:
		return "abandoned"
	case left:
		return "left"
	case winner != nil && *winner == seat:
		return "won"
	}
	return "lost"
}

// UserDetail is the user page (§7.3).
func (s *Service) UserDetail(ctx context.Context, id int64) (UserDetail, error) {
	u, err := s.an.UserByID(ctx, id)
	if err != nil {
		return UserDetail{}, classify(err)
	}
	now := s.now().Unix()
	d := UserDetail{UserSummary: s.summary(u), UpdatedAt: unixStamp(u.UpdatedAt), RecentGames: []UserGameView{}}
	if u.BannedAt != nil {
		reason := ""
		if u.BanReason != nil {
			reason = *u.BanReason
		}
		d.Ban = &BanView{At: unixStamp(*u.BannedAt), Reason: reason}
	}
	if d.SessionsActive, err = s.an.ActiveSessions(ctx, id, now); err != nil {
		return UserDetail{}, classify(err)
	}
	games, err := s.an.UserRecentGames(ctx, id)
	if err != nil {
		return UserDetail{}, classify(err)
	}
	for _, g := range games {
		row := store.GameRow{StartedAt: g.StartedAt, FinishedAt: g.FinishedAt}
		d.RecentGames = append(d.RecentGames, UserGameView{GameID: g.GameID, RoomNumber: g.RoomNumber,
			Status: g.Status, Seat: g.Seat, Outcome: gameOutcome(g.Status, g.WinnerSeat, g.Seat, g.LeftGame),
			StartedAt: unixStamp(g.StartedAt), DurationSeconds: durationSeconds(row, now)})
	}
	mix, err := s.an.UserActionMix(ctx, id)
	if err != nil {
		return UserDetail{}, classify(err)
	}
	for _, k := range mix {
		d.ActionMix.add(k.Key, k.N)
	}
	entries, _, err := s.st.ListAudit(ctx, store.AuditFilter{TargetType: store.AuditUser, TargetID: itoa(id)}, 20, 0)
	if err != nil {
		return UserDetail{}, classify(err)
	}
	d.Audit = auditViews(entries)
	return d, nil
}

func (s *Service) audit(a Actor, action, targetType, targetID string, detail map[string]any) store.AuditEntry {
	return store.AuditEntry{At: s.now(), Action: action, TargetType: targetType, TargetID: targetID,
		Outcome: store.OutcomeOK, IP: a.IP, SessionID8: a.SessionID8, Detail: detail}
}

// disconnect closes the user's socket, reporting whether one was open.
func (s *Service) disconnect(id int64) bool {
	was := s.hub.Connected(id)
	s.hub.Disconnect(id)
	return was
}

func optString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// Ban bans a user (§7.3): ban, purge sessions and audit in one transaction, close the socket, then leave their
// room with player semantics. A failure of the room step is logged and reported as room_effect "error"; the ban
// stands.
func (s *Service) Ban(ctx context.Context, a Actor, id int64, reason string) (ModerationResult, error) {
	reason, err := ValidateReason(reason, false)
	if err != nil {
		return ModerationResult{}, err
	}
	if _, err := s.an.UserByID(ctx, id); err != nil {
		return ModerationResult{}, classify(err)
	}
	number, predicted := s.rooms.AdminLeaveEffect(ctx, id)
	detail := map[string]any{"reason": reason, "room_effect": predicted}
	if number != "" {
		detail["room_number"] = number
	}
	changed, revoked, err := s.st.BanUser(ctx, id, reason, s.audit(a, ActBan, store.AuditUser, itoa(id), detail))
	if err != nil {
		return ModerationResult{}, classify(err)
	}
	eff := Effects{SessionsRevoked: revoked, Disconnected: s.disconnect(id), RoomEffect: room.EffectNone}
	eff.RoomNumber, eff.RoomEffect = s.leaveRoom(ctx, id)
	return s.result(ctx, id, changed, eff)
}

// leaveRoom runs the player leave for id and reports the room and effect.
func (s *Service) leaveRoom(ctx context.Context, id int64) (*string, string) {
	number, effect, err := s.rooms.AdminLeave(ctx, id)
	if err != nil {
		s.log.Error("admin: leave room failed", "user", id, "room", number, "err", err)
		return optString(number), room.EffectError
	}
	return optString(number), effect
}

func (s *Service) result(ctx context.Context, id int64, changed bool, eff Effects) (ModerationResult, error) {
	s.cache.Clear()
	u, err := s.user(ctx, id)
	if err != nil {
		return ModerationResult{}, err
	}
	return ModerationResult{User: u, Changed: changed, Effects: eff}, nil
}

// Unban lifts a ban; sessions are not restored.
func (s *Service) Unban(ctx context.Context, a Actor, id int64, reason string) (ModerationResult, error) {
	reason, err := ValidateReason(reason, true)
	if err != nil {
		return ModerationResult{}, err
	}
	detail := map[string]any{}
	if reason != "" {
		detail["reason"] = reason
	}
	changed, err := s.st.UnbanUser(ctx, id, s.audit(a, ActUnban, store.AuditUser, itoa(id), detail))
	if err != nil {
		return ModerationResult{}, classify(err)
	}
	return s.result(ctx, id, changed, Effects{RoomEffect: room.EffectNone})
}

// RevokeSessions deletes every session of a user and closes the socket; seat and room are untouched.
func (s *Service) RevokeSessions(ctx context.Context, a Actor, id int64) (ModerationResult, error) {
	n, err := s.st.RevokeUserSessions(ctx, id, s.audit(a, ActRevokeSessions, store.AuditUser, itoa(id), nil))
	if err != nil {
		return ModerationResult{}, classify(err)
	}
	eff := Effects{SessionsRevoked: n, Disconnected: s.disconnect(id), RoomEffect: room.EffectNone}
	return s.result(ctx, id, n > 0, eff)
}

// RemoveFromRoom makes the user leave their room with player semantics; not being in a room is a no-op.
func (s *Service) RemoveFromRoom(ctx context.Context, a Actor, id int64) (ModerationResult, error) {
	if _, err := s.an.UserByID(ctx, id); err != nil {
		return ModerationResult{}, classify(err)
	}
	number, effect := s.leaveRoom(ctx, id)
	detail := map[string]any{"room_effect": effect, "changed": effect != room.EffectNone}
	if number != nil {
		detail["room_number"] = *number
	}
	entry := s.audit(a, ActRemoveFromRoom, store.AuditUser, itoa(id), detail)
	if effect == room.EffectError {
		entry.Outcome = store.OutcomeError
	}
	if err := s.st.AppendAudit(ctx, entry); err != nil {
		return ModerationResult{}, classify(err)
	}
	eff := Effects{RoomNumber: number, RoomEffect: effect}
	return s.result(ctx, id, effect != room.EffectNone && effect != room.EffectError, eff)
}

// ResetNickname replaces an offensive nickname with "Player <id>" and refreshes the user's table at once.
func (s *Service) ResetNickname(ctx context.Context, a Actor, id int64) (ModerationResult, error) {
	nick := "Player " + itoa(id)
	old, err := s.st.ResetNickname(ctx, id, nick, s.audit(a, ActResetNickname, store.AuditUser, itoa(id), nil))
	if err != nil {
		return ModerationResult{}, classify(err)
	}
	s.rooms.ProfileChanged(id, nick)
	return s.result(ctx, id, old != nick, Effects{RoomEffect: room.EffectNone})
}

func auditViews(entries []store.AuditEntry) []AuditView {
	out := make([]AuditView, 0, len(entries))
	for _, e := range entries {
		out = append(out, AuditView{ID: e.ID, At: stamp(e.At), Action: e.Action, TargetType: e.TargetType,
			TargetID: optString(e.TargetID), Outcome: e.Outcome, IP: e.IP, SessionID8: optString(e.SessionID8),
			Detail: e.Detail})
	}
	return out
}

// ListAudit is the audit log (§7.5).
func (s *Service) ListAudit(ctx context.Context, f store.AuditFilter, limit, offset int) (AuditList, error) {
	entries, total, err := s.st.ListAudit(ctx, f, limit, offset)
	if err != nil {
		return AuditList{}, classify(err)
	}
	return AuditList{Total: int64(total), Limit: limit, Offset: offset, Entries: auditViews(entries)}, nil
}
