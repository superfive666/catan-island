// Package httpapi is the public HTTP surface (contracts/openapi.yaml, docs/ARCHITECTURE.md §5): JSON API, the APK
// download and the landing page, all from one origin.
//
// The scaffold serves the routes that need no session: probes, auth config, island data, APK metadata/download and
// the static landing page. Authenticated routes (auth, me, rooms, game, ws) are added by wp/backend behind the auth
// middleware; until then they fall through to the JSON 404 (deny by default).
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/game"
)

// APKRoute is where the APK is served; AppRelease.url always points here.
const APKRoute = "/download/catan-island.apk"

// Deps are the handler's collaborators.
type Deps struct {
	Config config.Config
	// Ready reports whether the server can take traffic (database reachable, not draining).
	Ready func(ctx context.Context) error
	Log   *slog.Logger
}

// NewHandler builds the routed, header-hardened handler.
func NewHandler(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := d.Ready(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "not ready")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/auth/config", func(w http.ResponseWriter, _ *http.Request) {
		clientID := ""
		if d.Config.GoogleLoginEnabled() {
			clientID = d.Config.OIDCClientIDs[0]
		}
		writeJSON(w, http.StatusOK, map[string]any{"google_client_id": clientID, "dev_login_enabled": d.Config.DevLogin})
	})
	island := game.IslandJSON()
	mux.HandleFunc("GET /api/v1/island", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(island)
	})
	mux.HandleFunc("GET /api/v1/app/latest", appLatest(d.Config.APKPath, d.Log))
	mux.HandleFunc("GET "+APKRoute, downloadAPK(d.Config.APKPath))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "not found")
	})
	// Method-less like "/api/" (a "GET /" pattern would conflict with it); landing rejects other methods itself.
	mux.Handle("/", landing(d.Config.WebDir))
	return securityHeaders(mux)
}

// securityHeaders sets the headers of docs/SECURITY.md §3 on every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError writes the contract's {"error":{"code","message"}}; messages are fixed strings, never internals.
func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

// apkMeta is the `<apk>.json` file written by `make apk`.
type apkMeta struct {
	VersionName string `json:"version_name"`
	VersionCode int    `json:"version_code"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
}

func appLatest(apkPath string, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if apkPath == "" {
			writeError(w, http.StatusNotFound, "not_found", "no app release")
			return
		}
		raw, err := os.ReadFile(apkPath + ".json") // #nosec G304 -- operator-configured path, never from the request
		var m apkMeta
		if err == nil {
			err = json.Unmarshal(raw, &m)
		}
		if err != nil || m.VersionCode < 1 || m.SizeBytes < 1 || len(m.SHA256) != 64 {
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				log.Warn("apk metadata unreadable", "err", err)
			}
			writeError(w, http.StatusNotFound, "not_found", "no app release")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"version_name": m.VersionName, "version_code": m.VersionCode,
			"sha256": m.SHA256, "size_bytes": m.SizeBytes, "url": APKRoute})
	}
}

func downloadAPK(apkPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if apkPath == "" {
			writeError(w, http.StatusNotFound, "not_found", "no app release")
			return
		}
		f, err := os.Open(apkPath) // #nosec G304 -- operator-configured path, never from the request
		if err != nil {
			writeError(w, http.StatusNotFound, "not_found", "no app release")
			return
		}
		defer func() { _ = f.Close() }()
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			writeError(w, http.StatusNotFound, "not_found", "no app release")
			return
		}
		w.Header().Set("Content-Type", "application/vnd.android.package-archive")
		w.Header().Set("Content-Disposition", `attachment; filename="catan-island.apk"`)
		http.ServeContent(w, r, "catan-island.apk", st.ModTime(), f)
	}
}

// landing serves the static landing page (GET/HEAD only). Directories without index.html are 404: no listings are
// ever rendered.
func landing(dir string) http.Handler {
	var files http.Handler
	if dir != "" {
		files = http.FileServerFS(noListingFS{os.DirFS(dir)})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method != http.MethodGet && r.Method != http.MethodHead:
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "invalid_argument", "method not allowed")
		case files == nil:
			writeError(w, http.StatusNotFound, "not_found", "not found")
		default:
			files.ServeHTTP(w, r)
		}
	})
}

// noListingFS hides directories that have no index.html, so http.FileServerFS never lists them.
type noListingFS struct{ fs.FS }

func (n noListingFS) Open(name string) (fs.File, error) {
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
		idx, err := n.FS.Open(path.Join(strings.TrimSuffix(name, "/"), "index.html"))
		if err != nil {
			_ = f.Close()
			return nil, fs.ErrNotExist
		}
		_ = idx.Close()
	}
	return f, nil
}
