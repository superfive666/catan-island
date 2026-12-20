package adminapi

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// SPA caching, as on the landing page: Vite fingerprints /assets/*, so those are immutable; everything else is
// revalidated so a deploy shows up at once.
const (
	assetsPrefix    = "/assets/"
	immutableCache  = "public, max-age=31536000, immutable"
	revalidateCache = "no-cache"
)

// spa serves the built admin SPA from dir (GET/HEAD only). Directories without index.html and dot files are 404;
// no listing is ever rendered. With no dir configured every path is a JSON 404 (API only).
func spa(dir string) http.Handler {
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

// noListingFS hides directories without index.html and every dot file or directory.
type noListingFS struct{ fs.FS }

func (n noListingFS) Open(name string) (fs.File, error) {
	for seg := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(seg, ".") && seg != "." {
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
