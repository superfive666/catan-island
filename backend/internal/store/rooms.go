package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Room statuses (ARCHITECTURE §7).
const (
	RoomOpen     = "open"
	RoomPlaying  = "playing"
	RoomFinished = "finished"
	RoomClosed   = "closed"
)

// Seat kinds.
const (
	SeatHuman = "human"
	SeatBot   = "bot"
)

// Room is a room row with its seats: every active seat, plus in a running game the seats of humans who left it
// (LeftGame), which stay bot-played for good (GAME-RULES §10).
type Room struct {
	ID           int64
	Number       string
	OwnerID      int64
	Status       string
	PasswordHash string // empty when the room has no password
	MaxPlayers   int
	MaxRounds    int
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Seats        []Seat
}

// Seat is one seat. Humans have UserID and Nickname, bots a BotName. LeftGame marks a human who left the running
// game: the row is inactive (they may join elsewhere) but kept, so their loss is recorded at game end.
type Seat struct {
	Seat     int
	Kind     string
	UserID   int64
	Nickname string
	BotName  string
	LeftGame bool
}

// CreateRoom inserts an open room with the owner in seat 0 and returns its id. It fails with ErrAlreadyInRoom if
// the owner already holds an active seat or owns an active room, or ErrNumberTaken if another active room uses the
// number (both enforced by partial unique indexes).
func (s *Store) CreateRoom(ctx context.Context, r Room) (int64, error) {
	now := time.Now().Unix()
	var id int64
	err := s.tx(ctx, func(tx conn) error {
		if err := tx.queryRow(ctx, `INSERT INTO rooms (number, owner_id, status, password_hash, max_players,
			max_rounds, created_at, updated_at) VALUES (?, ?, 'open', NULLIF(?, ''), ?, ?, ?, ?) RETURNING id`,
			r.Number, r.OwnerID, r.PasswordHash, r.MaxPlayers, r.MaxRounds, now, now).Scan(&id); err != nil {
			return tx.d.uniqueViolation(err)
		}
		return insertSeat(ctx, tx, id, Seat{Seat: 0, Kind: SeatHuman, UserID: r.OwnerID}, now)
	})
	if err != nil {
		return 0, fmt.Errorf("create room: %w", err)
	}
	return id, nil
}

func insertSeat(ctx context.Context, tx conn, roomID int64, st Seat, now int64) error {
	var userID, botName any
	if st.Kind == SeatHuman {
		userID = st.UserID
	} else {
		botName = st.BotName
	}
	if _, err := tx.exec(ctx, `INSERT INTO room_seats (room_id, seat, kind, user_id, bot_name, active, joined_at)
		VALUES (?, ?, ?, ?, ?, 1, ?)`, roomID, st.Seat, st.Kind, userID, botName, now); err != nil {
		return tx.d.uniqueViolation(err)
	}
	return touch(ctx, tx, roomID, now)
}

func touch(ctx context.Context, tx conn, roomID, now int64) error {
	_, err := tx.exec(ctx, `UPDATE rooms SET updated_at = ? WHERE id = ?`, now, roomID)
	return err
}

// AddSeat fills a lobby seat. It fails with ErrAlreadyInRoom if a human already holds another active seat, or
// ErrSeatTaken if the seat is filled.
func (s *Store) AddSeat(ctx context.Context, roomID int64, st Seat) error {
	if err := s.tx(ctx, func(tx conn) error { return insertSeat(ctx, tx, roomID, st, time.Now().Unix()) }); err != nil {
		return fmt.Errorf("add seat: %w", err)
	}
	return nil
}

// RemoveSeat empties a lobby seat so it can be refilled.
func (s *Store) RemoveSeat(ctx context.Context, roomID int64, seat int) error {
	err := s.tx(ctx, func(tx conn) error {
		if _, err := tx.exec(ctx, `DELETE FROM room_seats WHERE room_id = ? AND seat = ?`, roomID, seat); err != nil {
			return err
		}
		return touch(ctx, tx, roomID, time.Now().Unix())
	})
	if err != nil {
		return fmt.Errorf("remove seat: %w", err)
	}
	return nil
}

// LeaveGame marks a human who left a running game: the seat is bot-played for good (left_game = 1) and inactive.
// The row stays for the records (GAME-RULES §10). If the leaver owned the room, ownership passes to the remaining
// human seated earliest (lowest joined_at, ties to the lower seat), so the leaver holds nothing in the room and may
// create or join another one at once. With no human left the owner is kept: the caller abandons the game, which
// frees the room. It returns the room's owner after the leave.
func (s *Store) LeaveGame(ctx context.Context, roomID int64, seat int) (int64, error) {
	var owner int64
	err := s.tx(ctx, func(tx conn) error {
		var leaver int64
		err := tx.queryRow(ctx, `SELECT rs.user_id, r.owner_id FROM room_seats rs JOIN rooms r ON r.id = rs.room_id
			WHERE rs.room_id = ? AND rs.seat = ? AND rs.kind = 'human'`, roomID, seat).Scan(&leaver, &owner)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.exec(ctx, `UPDATE room_seats SET active = 0, left_game = 1 WHERE room_id = ? AND seat = ?`,
			roomID, seat); err != nil {
			return err
		}
		if leaver == owner {
			if owner, err = transferOwner(ctx, tx, roomID, owner); err != nil {
				return err
			}
		}
		return touch(ctx, tx, roomID, time.Now().Unix())
	})
	if err != nil {
		return 0, fmt.Errorf("leave game: %w", err)
	}
	return owner, nil
}

// transferOwner hands the room to the active human seated earliest and returns the new owner, or owner unchanged
// when no human is left.
func transferOwner(ctx context.Context, tx conn, roomID, owner int64) (int64, error) {
	var next int64
	err := tx.queryRow(ctx, `SELECT user_id FROM room_seats WHERE room_id = ? AND kind = 'human' AND active = 1
		ORDER BY joined_at, seat LIMIT 1`, roomID).Scan(&next)
	if errors.Is(err, sql.ErrNoRows) {
		return owner, nil
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.exec(ctx, `UPDATE rooms SET owner_id = ? WHERE id = ?`, next, roomID); err != nil {
		return 0, tx.d.uniqueViolation(err)
	}
	return next, nil
}

// CloseRoom ends a room without a game result (closed) and frees all its seats.
func (s *Store) CloseRoom(ctx context.Context, roomID int64) error {
	if err := s.tx(ctx, func(tx conn) error {
		return endRoom(ctx, tx, roomID, RoomClosed, time.Now().Unix())
	}); err != nil {
		return fmt.Errorf("close room: %w", err)
	}
	return nil
}

// endRoom sets a final status and frees every seat of the room (ARCHITECTURE §7).
func endRoom(ctx context.Context, tx conn, roomID int64, status string, now int64) error {
	if status != RoomClosed && status != RoomFinished {
		return fmt.Errorf("invalid final room status %q", status)
	}
	if _, err := tx.exec(ctx, `UPDATE rooms SET status = ?, updated_at = ? WHERE id = ?`, status, now,
		roomID); err != nil {
		return err
	}
	_, err := tx.exec(ctx, `UPDATE room_seats SET active = 0 WHERE room_id = ?`, roomID)
	return err
}

// ActiveRooms loads every open or playing room with its seats (startup recovery).
func (s *Store) ActiveRooms(ctx context.Context) ([]Room, error) {
	rows, err := s.query(ctx, `SELECT id, number, owner_id, status, COALESCE(password_hash, ''), max_players,
		max_rounds, created_at, updated_at FROM rooms WHERE status IN ('open', 'playing') ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	var rooms []Room
	for rows.Next() {
		var r Room
		var created, updated int64
		if err := rows.Scan(&r.ID, &r.Number, &r.OwnerID, &r.Status, &r.PasswordHash, &r.MaxPlayers, &r.MaxRounds,
			&created, &updated); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan room: %w", err)
		}
		r.CreatedAt, r.UpdatedAt = time.Unix(created, 0), time.Unix(updated, 0)
		rooms = append(rooms, r)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	for i := range rooms {
		if rooms[i].Seats, err = s.roomSeats(ctx, rooms[i].ID); err != nil {
			return nil, err
		}
	}
	return rooms, nil
}

func (s *Store) roomSeats(ctx context.Context, roomID int64) ([]Seat, error) {
	rows, err := s.query(ctx, `SELECT rs.seat, rs.kind, COALESCE(rs.user_id, 0), COALESCE(u.nickname, ''),
		COALESCE(rs.bot_name, ''), rs.left_game FROM room_seats rs LEFT JOIN users u ON u.id = rs.user_id
		WHERE rs.room_id = ? AND (rs.active = 1 OR rs.left_game = 1) ORDER BY rs.seat`, roomID)
	if err != nil {
		return nil, fmt.Errorf("list seats: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var seats []Seat
	for rows.Next() {
		var st Seat
		var left int
		if err := rows.Scan(&st.Seat, &st.Kind, &st.UserID, &st.Nickname, &st.BotName, &left); err != nil {
			return nil, fmt.Errorf("scan seat: %w", err)
		}
		st.LeftGame = left != 0
		seats = append(seats, st)
	}
	return seats, rows.Err()
}
