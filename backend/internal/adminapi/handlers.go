package adminapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/superfive666/catan-island/backend/internal/admin"
)

const maxPasswordBytes = 128

func sessionView(s admin.Session, idle time.Duration, token *string) admin.SessionView {
	return admin.SessionView{Token: token, CreatedAt: s.CreatedAt.UTC().Format(time.RFC3339),
		ExpiresAt: s.ExpiresAt.UTC().Format(time.RFC3339), IdleTimeoutSeconds: int(idle / time.Second), IP: s.IP,
		SessionID8: s.ID8}
}

// login checks, in order (after the peer gate): global lockout, per-IP limit, constant-time password check.
func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeError(w, r, s.log, err)
		return
	}
	if req.Password == "" || len(req.Password) > maxPasswordBytes {
		writeError(w, r, s.log, badRequest("password must be 1-128 bytes"))
		return
	}
	ip := peerIP(r)
	sessions := s.svc.Sessions()
	token, sess, err := sessions.Login(r.Context(), ip, req.Password)
	switch {
	case errors.Is(err, admin.ErrUnauthenticated):
		s.log.Info("admin login failed", "peer", ip) // the password is never logged
		writeError(w, r, s.log, errWrongPassword)
	case err != nil:
		writeError(w, r, s.log, err)
	default:
		s.log.Info("admin login", "peer", ip, "session", sess.ID8)
		writeJSON(w, http.StatusOK, sessionView(sess, sessions.IdleTimeout(), &token))
	}
}

func (s *server) sessionInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, sessionView(sessionFrom(r), s.svc.Sessions().IdleTimeout(), nil))
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	token, _ := bearerToken(r)
	if err := s.svc.Sessions().Logout(r.Context(), token, peerIP(r)); err != nil {
		writeError(w, r, s.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) overview(w http.ResponseWriter, r *http.Request) {
	tz, err := tzOffset(r.URL.Query())
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	respond(w, r, s, func() (any, error) { return s.svc.Overview(r.Context(), tz) })
}

// analytics serves the six reports; any other report name is 404.
func (s *server) analytics(w http.ResponseWriter, r *http.Request) {
	reports := map[string]func(admin.Range) (any, error){
		"activity": func(rg admin.Range) (any, error) { return s.svc.Activity(r.Context(), rg) },
		"games":    func(rg admin.Range) (any, error) { return s.svc.Games(r.Context(), rg) },
		"dice":     func(rg admin.Range) (any, error) { return s.svc.Dice(r.Context(), rg) },
		"wins":     func(rg admin.Range) (any, error) { return s.svc.Wins(r.Context(), rg) },
		"economy":  func(rg admin.Range) (any, error) { return s.svc.Economy(r.Context(), rg) },
		"actors":   func(rg admin.Range) (any, error) { return s.svc.Actors(r.Context(), rg) },
	}
	report, ok := reports[r.PathValue("report")]
	if !ok {
		writeError(w, r, s.log, errNotFound)
		return
	}
	rg, err := parseRange(r.URL.Query(), s.svc.Now())
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	respond(w, r, s, func() (any, error) { return report(rg) })
}

// respond writes fn's value as 200 JSON or its error.
func respond(w http.ResponseWriter, r *http.Request, s *server, fn func() (any, error)) {
	v, err := fn()
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	q, err := userQuery(r.URL.Query())
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	respond(w, r, s, func() (any, error) { return s.svc.ListUsers(r.Context(), q) })
}

// withID runs fn with a valid {id}; a malformed id is 404 like an unknown one.
func (s *server) withID(w http.ResponseWriter, r *http.Request, fn func(int64) (any, error)) {
	id, ok := pathID(r.PathValue("id"))
	if !ok {
		writeError(w, r, s.log, errNotFound)
		return
	}
	respond(w, r, s, func() (any, error) { return fn(id) })
}

func (s *server) getUser(w http.ResponseWriter, r *http.Request) {
	s.withID(w, r, func(id int64) (any, error) { return s.svc.UserDetail(r.Context(), id) })
}

type reasonBody struct {
	Reason *string `json:"reason"`
}

// readReason decodes an optional or required {reason} body.
func readReason(w http.ResponseWriter, r *http.Request, required bool) (string, error) {
	var b reasonBody
	if err := decodeJSON(w, r, &b, !required); err != nil {
		return "", err
	}
	if b.Reason == nil {
		if required {
			return "", badRequest("reason is required")
		}
		return "", nil
	}
	return *b.Reason, nil
}

// moderate runs a moderation write after checking the id (404 first, as the path is the resource).
func (s *server) moderate(w http.ResponseWriter, r *http.Request, needReason bool,
	fn func(admin.Actor, int64, string) (admin.ModerationResult, error)) {
	s.withID(w, r, func(id int64) (any, error) {
		reason, err := readReason(w, r, needReason)
		if err != nil {
			return nil, err
		}
		return fn(actorFrom(r), id, reason)
	})
}

func (s *server) ban(w http.ResponseWriter, r *http.Request) {
	s.moderate(w, r, true, func(a admin.Actor, id int64, reason string) (admin.ModerationResult, error) {
		return s.svc.Ban(r.Context(), a, id, reason)
	})
}

func (s *server) unban(w http.ResponseWriter, r *http.Request) {
	s.moderate(w, r, false, func(a admin.Actor, id int64, reason string) (admin.ModerationResult, error) {
		return s.svc.Unban(r.Context(), a, id, reason)
	})
}

// noBody accepts an empty body or {} (the closed AdminEmptyRequest).
func noBody(w http.ResponseWriter, r *http.Request) error {
	var b struct{}
	return decodeJSON(w, r, &b, true)
}

func (s *server) simpleAction(w http.ResponseWriter, r *http.Request,
	fn func(admin.Actor, int64) (admin.ModerationResult, error)) {
	s.withID(w, r, func(id int64) (any, error) {
		if err := noBody(w, r); err != nil {
			return nil, err
		}
		return fn(actorFrom(r), id)
	})
}

func (s *server) revokeSessions(w http.ResponseWriter, r *http.Request) {
	s.simpleAction(w, r, func(a admin.Actor, id int64) (admin.ModerationResult, error) {
		return s.svc.RevokeSessions(r.Context(), a, id)
	})
}

func (s *server) removeFromRoom(w http.ResponseWriter, r *http.Request) {
	s.simpleAction(w, r, func(a admin.Actor, id int64) (admin.ModerationResult, error) {
		return s.svc.RemoveFromRoom(r.Context(), a, id)
	})
}

func (s *server) resetNickname(w http.ResponseWriter, r *http.Request) {
	s.simpleAction(w, r, func(a admin.Actor, id int64) (admin.ModerationResult, error) {
		return s.svc.ResetNickname(r.Context(), a, id)
	})
}

func (s *server) liveRooms(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.LiveRooms(r.Context()))
}

func (s *server) quarantine(w http.ResponseWriter, r *http.Request) {
	number := r.PathValue("number")
	if !validNumber(number) {
		writeError(w, r, s.log, errNotFound)
		return
	}
	reason, err := readReason(w, r, true)
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	respond(w, r, s, func() (any, error) { return s.svc.Quarantine(r.Context(), actorFrom(r), number, reason) })
}

func (s *server) listGames(w http.ResponseWriter, r *http.Request) {
	q, err := gameQuery(r.URL.Query(), s.svc.Now())
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	respond(w, r, s, func() (any, error) { return s.svc.ListGames(r.Context(), q) })
}

func (s *server) getGame(w http.ResponseWriter, r *http.Request) {
	s.withID(w, r, func(id int64) (any, error) { return s.svc.GameDetail(r.Context(), id) })
}

func (s *server) listAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f, err := auditFilter(q)
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	limit, offset, err := page(q)
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	respond(w, r, s, func() (any, error) { return s.svc.ListAudit(r.Context(), f, limit, offset) })
}

func (s *server) system(w http.ResponseWriter, r *http.Request) {
	respond(w, r, s, func() (any, error) { return s.svc.System(r.Context()) })
}
