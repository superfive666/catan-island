package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/room"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

// Room defaults and bounds (contracts CreateRoomRequest, GAME-RULES §1).
const (
	defaultMaxPlayers = 4
	defaultMaxRounds  = 60
)

// passwordRE is ASCII-only: RE2's [0-9] never matches other Unicode digits (e.g. fullwidth).
var passwordRE = regexp.MustCompile(`^[0-9]{6}$`)

// withRoom validates the {number} path value and writes fn's result: 200 with a body, or 204 when it has none.
// A malformed number is answered like a room the caller cannot see (404), as the contract lists for every
// room-scoped route.
func (s *server) withRoom(w http.ResponseWriter, r *http.Request, fn func(number string) (any, error)) {
	number := r.PathValue("number")
	if !room.ValidNumber(number) {
		writeError(w, r, s.log, errNotFound)
		return
	}
	out, err := fn(number)
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	if out == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createRoom(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password   *string `json:"password"`
		MaxPlayers *int    `json:"max_players"`
		MaxRounds  *int    `json:"max_rounds"`
	}
	if err := decodeJSON(w, r, &req, true); err != nil {
		writeError(w, r, s.log, err)
		return
	}
	p := room.CreateParams{MaxPlayers: defaultMaxPlayers, MaxRounds: defaultMaxRounds}
	if req.Password != nil {
		if !passwordRE.MatchString(*req.Password) {
			writeError(w, r, s.log, badRequest("password must be exactly 6 digits"))
			return
		}
		p.Password = *req.Password
	}
	if req.MaxPlayers != nil {
		p.MaxPlayers = *req.MaxPlayers
	}
	if req.MaxRounds != nil {
		p.MaxRounds = *req.MaxRounds
	}
	if p.MaxPlayers < 3 || p.MaxPlayers > 4 || p.MaxRounds < 20 || p.MaxRounds > 100 {
		writeError(w, r, s.log, badRequest("max_players must be 3-4 and max_rounds 20-100"))
		return
	}
	out, err := s.rooms.Create(r.Context(), userFrom(r), p)
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *server) currentRoom(w http.ResponseWriter, r *http.Request) {
	out, err := s.rooms.Current(r.Context(), userFrom(r).ID)
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getRoom(w http.ResponseWriter, r *http.Request) {
	s.withRoom(w, r, func(n string) (any, error) { return s.rooms.Get(r.Context(), userFrom(r).ID, n) })
}

func (s *server) joinRoom(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password *string `json:"password"`
	}
	if err := decodeJSON(w, r, &req, true); err != nil {
		writeError(w, r, s.log, err)
		return
	}
	password := ""
	if req.Password != nil {
		if !passwordRE.MatchString(*req.Password) {
			writeError(w, r, s.log, badRequest("password must be exactly 6 digits"))
			return
		}
		password = *req.Password
	}
	s.withRoom(w, r, func(n string) (any, error) { return s.rooms.Join(r.Context(), userFrom(r), n, password) })
}

func (s *server) leaveRoom(w http.ResponseWriter, r *http.Request) {
	s.withRoom(w, r, func(n string) (any, error) { return nil, s.rooms.Leave(r.Context(), userFrom(r).ID, n) })
}

func (s *server) addBot(w http.ResponseWriter, r *http.Request) {
	s.withRoom(w, r, func(n string) (any, error) { return s.rooms.AddBot(r.Context(), userFrom(r).ID, n) })
}

func (s *server) removeBot(w http.ResponseWriter, r *http.Request) {
	seat, err := strconv.Atoi(r.PathValue("seat"))
	if err != nil || seat < 0 || seat > 3 {
		writeError(w, r, s.log, badRequest("seat must be 0-3"))
		return
	}
	s.withRoom(w, r, func(n string) (any, error) { return s.rooms.RemoveBot(r.Context(), userFrom(r).ID, n, seat) })
}

// startGame starts the game with the owner's optional turn clock (contracts StartGameRequest). Only the body's
// shape is checked here; the room checks ownership first and the server's bounds after, so a non-member still gets
// 404 and a non-owner 403 whatever the value.
func (s *server) startGame(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TurnSeconds *int `json:"turn_seconds"`
	}
	if err := decodeJSON(w, r, &req, true); err != nil {
		writeError(w, r, s.log, err)
		return
	}
	var p room.StartParams
	if req.TurnSeconds != nil {
		if *req.TurnSeconds < 1 {
			writeError(w, r, s.log, badRequest("turn_seconds must be a positive number of seconds"))
			return
		}
		p.TurnSeconds = *req.TurnSeconds
	}
	s.withRoom(w, r, func(n string) (any, error) {
		out, err := s.rooms.Start(r.Context(), userFrom(r).ID, n, p)
		if errors.Is(err, room.ErrTurnClock) {
			lo, hi := s.rooms.TurnClockBounds()
			return nil, badRequest("turn_seconds must be %d-%d", wire.Seconds(lo), int(hi/time.Second))
		}
		return out, err
	})
}

func (s *server) getGame(w http.ResponseWriter, r *http.Request) {
	s.withRoom(w, r, func(n string) (any, error) { return s.rooms.Game(r.Context(), userFrom(r).ID, n) })
}

// submitAction applies {expected_version, action}. The body is read here but decoded only after the room has
// checked membership, so the contract's error order holds (404, 400, 409, 403, 422): the seat comes from the
// session, and a body naming a seat, dice or a steal index is 400 (wire.DecodeActionRequest).
func (s *server) submitAction(w http.ResponseWriter, r *http.Request) {
	body, bodyErr := readBody(w, r)
	s.withRoom(w, r, func(n string) (any, error) {
		return s.rooms.Act(r.Context(), userFrom(r).ID, n, func(seat int) (int, game.Action, error) {
			if bodyErr != nil {
				return 0, game.Action{}, bodyErr
			}
			return wire.DecodeActionRequest(body, seat)
		})
	})
}
