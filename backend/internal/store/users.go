package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// User is a player account with its record. Only the Google subject (never stored here) or the dev username
// identifies it; email is never kept (ARCHITECTURE §3).
type User struct {
	ID          int64
	Nickname    string
	Gender      string
	GamesPlayed int
	Wins        int
	Losses      int
	// BannedAt is set while an operator ban is in force (docs/ADMIN-DESIGN.md §7.3): no session resolves and no
	// login succeeds.
	BannedAt *time.Time
}

const userCols = `id, nickname, gender, games_played, wins, losses, banned_at`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var banned sql.NullInt64
	err := row.Scan(&u.ID, &u.Nickname, &u.Gender, &u.GamesPlayed, &u.Wins, &u.Losses, &banned)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if banned.Valid {
		t := time.Unix(banned.Int64, 0).UTC()
		u.BannedAt = &t
	}
	return u, err
}

// Upsert statements per identity kind; the key column is fixed by the statement, never taken from input.
const (
	insertGoogleUser = `INSERT INTO users (google_sub, nickname, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (google_sub) DO NOTHING`
	selectGoogleUser = `SELECT ` + userCols + ` FROM users WHERE google_sub = ?`
	insertDevUser    = `INSERT INTO users (dev_username, nickname, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (dev_username) DO NOTHING`
	selectDevUser = `SELECT ` + userCols + ` FROM users WHERE dev_username = ?`
)

// UpsertGoogleUser returns the user with Google subject sub, creating it with nickname if new.
func (s *Store) UpsertGoogleUser(ctx context.Context, sub, nickname string) (User, error) {
	return s.upsertUser(ctx, insertGoogleUser, selectGoogleUser, sub, nickname)
}

// UpsertDevUser returns the dev-login user named username, creating it if new.
func (s *Store) UpsertDevUser(ctx context.Context, username string) (User, error) {
	return s.upsertUser(ctx, insertDevUser, selectDevUser, username, username)
}

func (s *Store) upsertUser(ctx context.Context, insert, sel, key, nickname string) (User, error) {
	now := time.Now().Unix()
	var u User
	err := s.tx(ctx, func(tx conn) error {
		if _, err := tx.exec(ctx, insert, key, nickname, now, now); err != nil {
			return err
		}
		var err error
		u, err = scanUser(tx.queryRow(ctx, sel, key))
		return err
	})
	if err != nil {
		return User{}, fmt.Errorf("upsert user: %w", err)
	}
	return u, nil
}

// GetUser loads a user by id.
func (s *Store) GetUser(ctx context.Context, id int64) (User, error) {
	u, err := scanUser(s.queryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
	if err != nil {
		return User{}, fmt.Errorf("get user %d: %w", id, err)
	}
	return u, nil
}

// UpdateProfile changes the non-nil fields of a user's profile and returns the updated user.
func (s *Store) UpdateProfile(ctx context.Context, id int64, nickname, gender *string) (User, error) {
	_, err := s.exec(ctx, `UPDATE users SET nickname = COALESCE(?, nickname), gender = COALESCE(?, gender),
		updated_at = ? WHERE id = ?`, nickname, gender, time.Now().Unix(), id)
	if err != nil {
		return User{}, fmt.Errorf("update profile %d: %w", id, err)
	}
	return s.GetUser(ctx, id)
}

// CreateSession stores the SHA-256 of a new session token; the token itself is never stored.
func (s *Store) CreateSession(ctx context.Context, tokenHash []byte, userID int64, now, expires time.Time) error {
	_, err := s.exec(ctx, `INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		tokenHash, userID, now.Unix(), expires.Unix())
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// SessionUser returns the owner of an unexpired session, or ErrNotFound. A banned user's sessions never resolve,
// even one created before the ban.
func (s *Store) SessionUser(ctx context.Context, tokenHash []byte, now time.Time) (User, error) {
	u, err := scanUser(s.queryRow(ctx, `SELECT u.id, u.nickname, u.gender, u.games_played, u.wins, u.losses,
		u.banned_at FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND u.banned_at IS NULL`, tokenHash, now.Unix()))
	if err != nil {
		return User{}, fmt.Errorf("session lookup: %w", err)
	}
	return u, nil
}

// TouchLogin records a successful sign-in (users.last_login_at); called once per login, never per request.
func (s *Store) TouchLogin(ctx context.Context, userID int64, now time.Time) error {
	if _, err := s.exec(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, now.Unix(), userID); err != nil {
		return fmt.Errorf("touch login %d: %w", userID, err)
	}
	return nil
}

// DeleteSession revokes a session.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := s.exec(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteExpiredSessions removes sessions that expired at or before now.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	if _, err := s.exec(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.Unix()); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}
