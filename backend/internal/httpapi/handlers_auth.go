package httpapi

import (
	"net/http"
	"time"

	"github.com/superfive666/catan-island/backend/internal/auth"
	"github.com/superfive666/catan-island/backend/internal/store"
)

// maxIDTokenLen bounds a Google ID token (contracts loginGoogle).
const maxIDTokenLen = 8192

// userJSON is the contract's User.
type userJSON struct {
	ID       int64     `json:"id"`
	Nickname string    `json:"nickname"`
	Gender   string    `json:"gender"`
	Stats    statsJSON `json:"stats"`
}

type statsJSON struct {
	GamesPlayed int `json:"games_played"`
	Wins        int `json:"wins"`
	Losses      int `json:"losses"`
}

func toUserJSON(u store.User) userJSON {
	return userJSON{ID: u.ID, Nickname: u.Nickname, Gender: u.Gender,
		Stats: statsJSON{GamesPlayed: u.GamesPlayed, Wins: u.Wins, Losses: u.Losses}}
}

// sessionJSON is the contract's Session. The token is returned once, here, and never logged.
type sessionJSON struct {
	Token     string   `json:"token"`
	ExpiresAt string   `json:"expires_at"`
	User      userJSON `json:"user"`
}

func writeSession(w http.ResponseWriter, sess auth.Session) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, sessionJSON{Token: sess.Token, ExpiresAt: sess.ExpiresAt.UTC().Format(time.RFC3339),
		User: toUserJSON(sess.User)})
}

func (s *server) authConfig(w http.ResponseWriter, _ *http.Request) {
	clientID := ""
	if s.cfg.GoogleLoginEnabled() {
		clientID = s.cfg.OIDCClientIDs[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{"google_client_id": clientID, "dev_login_enabled": s.cfg.DevLogin})
}

func (s *server) loginGoogle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDToken string `json:"id_token"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeError(w, r, s.log, err)
		return
	}
	if req.IDToken == "" || len(req.IDToken) > maxIDTokenLen {
		writeError(w, r, s.log, badRequest("id_token must be 1-%d characters", maxIDTokenLen))
		return
	}
	sess, err := s.auth.LoginGoogle(r.Context(), req.IDToken)
	if err != nil {
		s.log.Info("google login rejected", "ip", s.clientIP(r), "err", err) // err never contains the token
		writeError(w, r, s.log, err)
		return
	}
	writeSession(w, sess)
}

func (s *server) loginDev(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeError(w, r, s.log, err)
		return
	}
	sess, err := s.auth.LoginDev(r.Context(), req.Username)
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	writeSession(w, sess)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	token, _ := bearerToken(r)
	if err := s.auth.Logout(r.Context(), token); err != nil {
		writeError(w, r, s.log, err)
		return
	}
	s.hub.Disconnect(userFrom(r).ID) // a socket opened with the revoked session must not keep receiving pushes
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) getMe(w http.ResponseWriter, r *http.Request) {
	u, err := s.auth.Me(r.Context(), userFrom(r).ID)
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserJSON(u))
}

func (s *server) updateMe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nickname *string `json:"nickname"`
		Gender   *string `json:"gender"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeError(w, r, s.log, err)
		return
	}
	u, err := s.auth.UpdateProfile(r.Context(), userFrom(r).ID, req.Nickname, req.Gender)
	if err != nil {
		writeError(w, r, s.log, err)
		return
	}
	if req.Nickname != nil {
		s.rooms.ProfileChanged(u.ID, u.Nickname)
	}
	writeJSON(w, http.StatusOK, toUserJSON(u))
}
