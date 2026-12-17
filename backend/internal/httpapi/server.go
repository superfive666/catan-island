// Package httpapi is the public HTTP surface (contracts/openapi.yaml, docs/ARCHITECTURE.md §5): JSON API, the
// WebSocket upgrade, the APK download and the landing page, all from one origin.
//
// Every route is registered explicitly; authenticated routes go through requireAuth, the only source of the
// caller's identity, and anything else under /api/ is a JSON 404 (deny by default). Handlers depend on services
// (auth, room, realtime) and the wire forms, never on the store.
package httpapi

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/superfive666/catan-island/backend/internal/auth"
	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/realtime"
	"github.com/superfive666/catan-island/backend/internal/room"
)

// APKRoute is where the APK is served; AppRelease.url always points here.
const APKRoute = "/download/catan-island.apk"

const wsRoute = "GET /api/v1/ws"

// Rate limits (SECURITY.md §3): auth endpoints per client IP; game actions and room changes per user; writes that
// cost a bcrypt hash or a new row plus broadcasts (room creation, profile updates) get a stricter per-user budget.
const (
	authRatePerSec   = 1
	authBurst        = 30
	actionRatePerSec = 10
	actionBurst      = 30
	writeRatePerSec  = 0.5
	writeBurst       = 10
)

// Deps are the handler's collaborators.
type Deps struct {
	Config config.Config
	Auth   *auth.Service
	Rooms  *room.Manager
	Hub    *realtime.Hub
	// Ready reports whether the server can take traffic (database reachable, not draining).
	Ready func(ctx context.Context) error
	Log   *slog.Logger
}

type server struct {
	cfg      config.Config
	auth     *auth.Service
	rooms    *room.Manager
	hub      *realtime.Hub
	ready    func(context.Context) error
	log      *slog.Logger
	authLim  *limiter
	actLim   *limiter
	writeLim *limiter
	// proxyWarn logs the shared-bucket misconfiguration once per process (see clientIP).
	proxyWarn sync.Once
}

// NewHandler builds the routed, header-hardened handler.
func NewHandler(d Deps) http.Handler {
	s := &server{cfg: d.Config, auth: d.Auth, rooms: d.Rooms, hub: d.Hub, ready: d.Ready, log: d.Log,
		authLim: newLimiter(authRatePerSec, authBurst), actLim: newLimiter(actionRatePerSec, actionBurst),
		writeLim: newLimiter(writeRatePerSec, writeBurst)}
	mux := http.NewServeMux()
	s.routes(mux)
	return s.observe(securityHeaders(mux))
}

func (s *server) routes(mux *http.ServeMux) {
	authed := s.requireAuth
	perIP := func(h http.HandlerFunc) http.HandlerFunc { return s.limitBy(s.authLim, s.clientIP, h) }
	// perUser and perUserWrite wrap inside authed: they key on the authenticated user.
	perUser := func(h http.HandlerFunc) http.HandlerFunc { return s.limitBy(s.actLim, userKey, h) }
	perUserWrite := func(h http.HandlerFunc) http.HandlerFunc { return s.limitBy(s.writeLim, userKey, h) }

	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /api/v1/auth/config", s.authConfig)
	mux.HandleFunc("POST /api/v1/auth/google", perIP(s.loginGoogle))
	if s.cfg.DevLogin { // never registered otherwise; config refuses dev login outside development
		mux.HandleFunc("POST /api/v1/auth/dev", perIP(s.loginDev))
	}
	mux.HandleFunc("POST /api/v1/auth/logout", authed(s.logout))
	mux.HandleFunc("GET /api/v1/me", authed(s.getMe))
	mux.HandleFunc("PATCH /api/v1/me", authed(perUserWrite(s.updateMe)))
	mux.HandleFunc("GET /api/v1/island", s.island)

	mux.HandleFunc("POST /api/v1/rooms", authed(perUserWrite(s.createRoom)))
	mux.HandleFunc("GET /api/v1/rooms/current", authed(s.currentRoom))
	mux.HandleFunc("GET /api/v1/rooms/{number}", authed(s.getRoom))
	// Join shares the per-user action budget so room numbers cannot be scanned at full speed.
	mux.HandleFunc("POST /api/v1/rooms/{number}/join", authed(perUser(s.joinRoom)))
	mux.HandleFunc("POST /api/v1/rooms/{number}/leave", authed(perUser(s.leaveRoom)))
	mux.HandleFunc("POST /api/v1/rooms/{number}/bots", authed(perUser(s.addBot)))
	mux.HandleFunc("DELETE /api/v1/rooms/{number}/seats/{seat}", authed(perUser(s.removeBot)))
	mux.HandleFunc("POST /api/v1/rooms/{number}/start", authed(perUser(s.startGame)))
	mux.HandleFunc("GET /api/v1/rooms/{number}/game", authed(s.getGame))
	mux.HandleFunc("POST /api/v1/rooms/{number}/game/actions", authed(perUser(s.submitAction)))
	mux.HandleFunc(wsRoute, authed(s.websocket))

	mux.HandleFunc("GET /api/v1/app/latest", s.appLatest)
	mux.HandleFunc("GET "+APKRoute, s.downloadAPK)
	// Unknown API paths get a JSON 404 instead of falling through to the landing page.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { writeError(w, r, s.log, errNotFound) })
	// Method-less like "/api/" (a "GET /" pattern would conflict with it); landing rejects other methods itself.
	mux.Handle("/", landing(s.cfg.WebDir))
}

func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	if err := s.ready(r.Context()); err != nil {
		s.log.Warn("not ready", "err", err)
		writeError(w, r, s.log, errUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) island(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(game.IslandJSON())
}

// websocket upgrades for the authenticated caller; the subscription is the caller's active room, never a room the
// client names (ARCHITECTURE §8).
func (s *server) websocket(w http.ResponseWriter, r *http.Request) {
	s.hub.Serve(w, r, userFrom(r).ID)
}

// Landing-page caching: Vite fingerprints everything under /assets/, so those are immutable; anything else
// (index.html, icons) is revalidated so a deploy shows up at once.
const (
	assetsPrefix    = "/assets/"
	immutableCache  = "public, max-age=31536000, immutable"
	revalidateCache = "no-cache"
)

// landing serves the static landing page (GET/HEAD only). Directories without index.html and dot files are 404:
// no listing is ever rendered.
func landing(dir string) http.Handler {
	var files http.Handler
	if dir != "" {
		files = http.FileServerFS(noListingFS{os.DirFS(dir)})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method != http.MethodGet && r.Method != http.MethodHead:
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, r, nil, apiError{http.StatusMethodNotAllowed, "invalid_argument", "method not allowed"})
		case files == nil:
			writeError(w, r, nil, errNotFound)
		default:
			if strings.HasPrefix(r.URL.Path, assetsPrefix) {
				w.Header().Set("Cache-Control", immutableCache)
			} else {
				w.Header().Set("Cache-Control", revalidateCache)
			}
			files.ServeHTTP(w, r)
		}
	})
}

// noListingFS hides directories that have no index.html, and every dot file or directory (.env, .git), which the
// web build never emits.
type noListingFS struct{ fs.FS }

func (n noListingFS) Open(name string) (fs.File, error) {
	for seg := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(seg, ".") && seg != "." { // fs paths name the root "."
			return nil, fs.ErrNotExist
		}
	}
	f, err := n.FS.Open(name)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if st.IsDir() {
		idx, err := n.FS.Open(path.Join(name, "index.html"))
		if err != nil {
			_ = f.Close()
			return nil, fs.ErrNotExist
		}
		_ = idx.Close()
	}
	return f, nil
}
