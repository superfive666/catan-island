package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"
)

// Admin writes on the main handle (docs/ADMIN-DESIGN.md §5.2). Every moderation change and its admin_audit row
// commit in one transaction, so there is no unaudited change.

// Audit target types (admin_audit.target_type).
const (
	AuditUser    = "user"
	AuditRoom    = "room"
	AuditSession = "session"
	AuditSystem  = "system"
)

// Audit outcomes (admin_audit.outcome).
const (
	OutcomeOK     = "ok"
	OutcomeDenied = "denied"
	OutcomeError  = "error"
)

// maxAuditDetailBytes bounds admin_audit.detail_json.
const maxAuditDetailBytes = 2048

// ErrAuditDetailTooLarge is returned when an audit detail would exceed 2 KiB.
var ErrAuditDetailTooLarge = errors.New("audit detail too large")

// AuditEntry is one admin_audit row. Detail holds fixed keys only (reason, old_nickname, new_nickname, room_number,
// room_effect, sessions_revoked, changed, game_id), never a password, token or hash.
type AuditEntry struct {
	ID         int64
	At         time.Time
	Action     string
	TargetType string
	TargetID   string // empty: NULL
	Outcome    string
	IP         string
	SessionID8 string // empty: NULL
	Detail     map[string]any
}

// AuditFilter narrows ListAudit; empty fields match everything.
type AuditFilter struct {
	Action     string
	TargetType string
	TargetID   string
}

func insertAudit(ctx context.Context, c conn, e AuditEntry) error {
	detail := e.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("audit detail: %w", err)
	}
	if len(raw) > maxAuditDetailBytes {
		return ErrAuditDetailTooLarge
	}
	_, err = c.exec(ctx, `INSERT INTO admin_audit (at, action, target_type, target_id, outcome, ip, session_id8,
		detail_json) VALUES (?, ?, ?, NULLIF(?, ''), ?, ?, NULLIF(?, ''), ?)`, e.At.Unix(), e.Action, e.TargetType,
		e.TargetID, e.Outcome, e.IP, e.SessionID8, string(raw))
	if err != nil {
		return fmt.Errorf("insert audit: %w", err)
	}
	return nil
}

// AppendAudit writes one audit row on its own (logins, logouts, room operations).
func (s *Store) AppendAudit(ctx context.Context, e AuditEntry) error {
	return insertAudit(ctx, s.conn, e)
}

// withDetail returns e with extra detail keys; the caller's map is never modified.
func withDetail(e AuditEntry, extra map[string]any) AuditEntry {
	d := make(map[string]any, len(e.Detail)+len(extra))
	maps.Copy(d, e.Detail)
	maps.Copy(d, extra)
	e.Detail = d
	return e
}

// userExists reports ErrNotFound for a missing user.
func userExists(ctx context.Context, c conn, id int64) error {
	var n int
	if err := c.queryRow(ctx, `SELECT COUNT(*) FROM users WHERE id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func deleteUserSessions(ctx context.Context, c conn, id int64) (int, error) {
	res, err := c.exec(ctx, `DELETE FROM sessions WHERE user_id = ?`, id)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// BanUser bans a user at audit.At with reason, deletes every session and writes the audit row (detail gains
// changed and sessions_revoked), in one transaction. An already banned user keeps the original ban (changed false)
// but sessions are still purged. A missing user is ErrNotFound.
func (s *Store) BanUser(ctx context.Context, id int64, reason string, audit AuditEntry) (bool, int, error) {
	var changed bool
	var revoked int
	err := s.tx(ctx, func(c conn) error {
		res, err := c.exec(ctx, `UPDATE users SET banned_at = ?, ban_reason = ?, updated_at = ?
			WHERE id = ? AND banned_at IS NULL`, audit.At.Unix(), reason, audit.At.Unix(), id)
		if err != nil {
			return err
		}
		if changed, err = affected(res); err != nil {
			return err
		}
		if !changed {
			if err := userExists(ctx, c, id); err != nil {
				return err
			}
		}
		if revoked, err = deleteUserSessions(ctx, c, id); err != nil {
			return err
		}
		return insertAudit(ctx, c, withDetail(audit, map[string]any{"changed": changed, "sessions_revoked": revoked}))
	})
	if err != nil {
		return false, 0, fmt.Errorf("ban user %d: %w", id, err)
	}
	return changed, revoked, nil
}

// UnbanUser clears a ban and writes the audit row in one transaction; changed is false when the user was not
// banned. Sessions are not restored: the user signs in again.
func (s *Store) UnbanUser(ctx context.Context, id int64, audit AuditEntry) (bool, error) {
	var changed bool
	err := s.tx(ctx, func(c conn) error {
		res, err := c.exec(ctx, `UPDATE users SET banned_at = NULL, ban_reason = NULL, updated_at = ?
			WHERE id = ? AND banned_at IS NOT NULL`, audit.At.Unix(), id)
		if err != nil {
			return err
		}
		if changed, err = affected(res); err != nil {
			return err
		}
		if !changed {
			if err := userExists(ctx, c, id); err != nil {
				return err
			}
		}
		return insertAudit(ctx, c, withDetail(audit, map[string]any{"changed": changed}))
	})
	if err != nil {
		return false, fmt.Errorf("unban user %d: %w", id, err)
	}
	return changed, nil
}

// RevokeUserSessions deletes every session of a user and writes the audit row in one transaction.
func (s *Store) RevokeUserSessions(ctx context.Context, id int64, audit AuditEntry) (int, error) {
	var n int
	err := s.tx(ctx, func(c conn) error {
		if err := userExists(ctx, c, id); err != nil {
			return err
		}
		var err error
		if n, err = deleteUserSessions(ctx, c, id); err != nil {
			return err
		}
		return insertAudit(ctx, c, withDetail(audit, map[string]any{"sessions_revoked": n}))
	})
	if err != nil {
		return 0, fmt.Errorf("revoke sessions of %d: %w", id, err)
	}
	return n, nil
}

// ResetNickname replaces a user's nickname and writes the audit row (old and new nickname) in one transaction. It
// returns the old nickname.
func (s *Store) ResetNickname(ctx context.Context, id int64, nickname string, audit AuditEntry) (string, error) {
	var old string
	err := s.tx(ctx, func(c conn) error {
		err := c.queryRow(ctx, `SELECT nickname FROM users WHERE id = ?`, id).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := c.exec(ctx, `UPDATE users SET nickname = ?, updated_at = ? WHERE id = ?`, nickname,
			audit.At.Unix(), id); err != nil {
			return err
		}
		return insertAudit(ctx, c, withDetail(audit, map[string]any{"old_nickname": old,
			"new_nickname": nickname, "changed": old != nickname}))
	})
	if err != nil {
		return "", fmt.Errorf("reset nickname of %d: %w", id, err)
	}
	return old, nil
}

func affected(res sql.Result) (bool, error) {
	n, err := res.RowsAffected()
	return n > 0, err
}

// ListAudit returns audit rows newest first, and the number of rows matching the filter.
func (s *Store) ListAudit(ctx context.Context, f AuditFilter, limit, offset int) ([]AuditEntry, int, error) {
	const where = ` FROM admin_audit WHERE (? = '' OR action = ?) AND (? = '' OR target_type = ?)
		AND (? = '' OR target_id = ?)`
	args := []any{f.Action, f.Action, f.TargetType, f.TargetType, f.TargetID, f.TargetID}
	var total int
	if err := s.queryRow(ctx, `SELECT COUNT(*)`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit: %w", err)
	}
	rows, err := s.query(ctx, `SELECT id, at, action, target_type, COALESCE(target_id, ''), outcome, ip,
		COALESCE(session_id8, ''), detail_json`+where+` ORDER BY at DESC, id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var at int64
		var detail string
		if err := rows.Scan(&e.ID, &at, &e.Action, &e.TargetType, &e.TargetID, &e.Outcome, &e.IP, &e.SessionID8,
			&detail); err != nil {
			return nil, 0, fmt.Errorf("scan audit: %w", err)
		}
		e.At = time.Unix(at, 0).UTC()
		if err := json.Unmarshal([]byte(detail), &e.Detail); err != nil || e.Detail == nil {
			e.Detail = map[string]any{}
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

// InsertOpsSample records one concurrency sample; a second sample for the same minute is ignored.
func (s *Store) InsertOpsSample(ctx context.Context, at time.Time, online, open, playing int) error {
	_, err := s.exec(ctx, `INSERT INTO ops_samples (at, online, rooms_open, rooms_playing) VALUES (?, ?, ?, ?)
		ON CONFLICT (at) DO NOTHING`, at.Unix(), online, open, playing)
	if err != nil {
		return fmt.Errorf("insert ops sample: %w", err)
	}
	return nil
}

// DeleteOpsSamplesBefore applies the retention of ops_samples.
func (s *Store) DeleteOpsSamplesBefore(ctx context.Context, t time.Time) error {
	if _, err := s.exec(ctx, `DELETE FROM ops_samples WHERE at < ?`, t.Unix()); err != nil {
		return fmt.Errorf("delete ops samples: %w", err)
	}
	return nil
}
