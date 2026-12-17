package httpapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"regexp"
)

// apkMeta is the `<apk>.json` file written by `make apk`.
type apkMeta struct {
	VersionName string `json:"version_name"`
	VersionCode int    `json:"version_code"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
}

var sha256RE = regexp.MustCompile(`^[0-9a-f]{64}$`)

var errNoRelease = apiError{http.StatusNotFound, "not_found", "no app release"}

func (s *server) appLatest(w http.ResponseWriter, r *http.Request) {
	if s.cfg.APKPath == "" {
		writeError(w, r, nil, errNoRelease)
		return
	}
	raw, err := os.ReadFile(s.cfg.APKPath + ".json") // #nosec G304 -- operator-configured path, never from the request
	var m apkMeta
	if err == nil {
		err = json.Unmarshal(raw, &m)
	}
	if err != nil || m.VersionCode < 1 || m.SizeBytes < 1 || !sha256RE.MatchString(m.SHA256) {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			s.log.Warn("apk metadata unreadable", "err", err)
		}
		writeError(w, r, nil, errNoRelease)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version_name": m.VersionName, "version_code": m.VersionCode,
		"sha256": m.SHA256, "size_bytes": m.SizeBytes, "url": APKRoute})
}

func (s *server) downloadAPK(w http.ResponseWriter, r *http.Request) {
	if s.cfg.APKPath == "" {
		writeError(w, r, nil, errNoRelease)
		return
	}
	f, err := os.Open(s.cfg.APKPath) // #nosec G304 -- operator-configured path, never from the request
	if err != nil {
		writeError(w, r, nil, errNoRelease)
		return
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		writeError(w, r, nil, errNoRelease)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="catan-island.apk"`)
	http.ServeContent(w, r, "catan-island.apk", st.ModTime(), f)
}
