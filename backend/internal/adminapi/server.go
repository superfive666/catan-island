// Package adminapi is the HTTP surface of the admin listener (docs/ADMIN-DESIGN.md §4.3, §8): the
// /api/admin/v1 routes and the admin SPA, behind (outermost first) access logging, the TCP-peer CIDR gate,
// security headers and the Origin check on writes. Every route except the login requires an admin session from
// the Authorization header. It depends on the admin service only, never on the store.
package adminapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/superfive666/catan-island/backend/internal/admin"
	"github.com/superfive666/catan-island/backend/internal/config"
)

// Per-session limits (§4.3): reads 20/s burst 60, writes 1/s burst 10.
const (
	readRate   = 20
	readBurst  = 60
	writeRate  = 1
	writeBurst = 10
)

// Deps are the handler's collaborators.
type Deps struct {
	Config  config.Config
	Service *admin.Service
	Log     *slog.Logger
}

type server struct {
	cfg      config.Config
	svc      *admin.Service
	log      *slog.Logger
	readLim  *admin.Limiter
	writeLim *admin.Limiter
	peers    peerWarner
}

// NewHandler builds the admin listener's handler.
func NewHandler(d Deps) http.Handler {
	s := &server{cfg: d.Config, svc: d.Service, log: d.Log,
		readLim: admin.NewLimiter(readRate, readBurst, nil), writeLim: admin.NewLimiter(writeRate, writeBurst, nil),
		peers: peerWarner{last: map[string]time.Time{}}}
	mux := http.NewServeMux()
	s.routes(mux)
	return s.observe(s.peerGate(securityHeaders(originCheck(mux))))
}

func (s *server) routes(mux *http.ServeMux) {
	const v1 = "/api/admin/v1"
	read := func(h http.HandlerFunc) http.HandlerFunc { return s.requireAdmin(false, h) }
	write := func(h http.HandlerFunc) http.HandlerFunc { return s.requireAdmin(true, h) }

	mux.HandleFunc("POST "+v1+"/session", s.login)
	mux.HandleFunc("GET "+v1+"/session", read(s.sessionInfo))
	mux.HandleFunc("DELETE "+v1+"/session", read(s.logout))
	mux.HandleFunc("GET "+v1+"/overview", read(s.overview))
	mux.HandleFunc("GET "+v1+"/analytics/{report}", read(s.analytics))
	mux.HandleFunc("GET "+v1+"/users", read(s.listUsers))
	mux.HandleFunc("GET "+v1+"/users/{id}", read(s.getUser))
	mux.HandleFunc("POST "+v1+"/users/{id}/ban", write(s.ban))
	mux.HandleFunc("POST "+v1+"/users/{id}/unban", write(s.unban))
	mux.HandleFunc("POST "+v1+"/users/{id}/revoke-sessions", write(s.revokeSessions))
	mux.HandleFunc("POST "+v1+"/users/{id}/remove-from-room", write(s.removeFromRoom))
	mux.HandleFunc("POST "+v1+"/users/{id}/reset-nickname", write(s.resetNickname))
	mux.HandleFunc("GET "+v1+"/rooms/live", read(s.liveRooms))
	mux.HandleFunc("POST "+v1+"/rooms/{number}/quarantine", write(s.quarantine))
	mux.HandleFunc("GET "+v1+"/games", read(s.listGames))
	mux.HandleFunc("GET "+v1+"/games/{id}", read(s.getGame))
	mux.HandleFunc("GET "+v1+"/audit", read(s.listAudit))
	mux.HandleFunc("GET "+v1+"/system", read(s.system))
	// Unknown API paths get a JSON 404 instead of falling through to the SPA.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { writeError(w, r, nil, errNotFound) })
	mux.Handle("/", spa(s.cfg.Admin.WebDir))
}
