package adminapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/superfive666/catan-island/backend/internal/admin"
)

// observe assigns a request id, recovers panics and logs one access line per request with the matched route
// pattern (never the raw path, headers, query or body), as the public listener does.
func (s *server) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("X-Request-ID")
		if !requestIDRE.MatchString(id) {
			id = newRequestID()
		}
		w.Header().Set("X-Request-ID", id)
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if v := recover(); v != nil {
				s.log.Error("admin panic", "request_id", id, "method", r.Method, "route", r.Pattern, "panic", v,
					"stack", string(debug.Stack()))
				writeError(rec, r, nil, errInternal)
			}
			route := r.Pattern
			if route == "" {
				route = "unmatched"
			}
			s.log.Info("admin http", "request_id", id, "method", r.Method, "route", route, "status", rec.status,
				"bytes", rec.bytes, "ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

type requestIDKey struct{}

var requestIDRE = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

func requestID(r *http.Request) string {
	id, _ := r.Context().Value(requestIDKey{}).(string)
	return id
}

func newRequestID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b) // crypto/rand does not fail on supported platforms
	return hex.EncodeToString(b)
}

// peerIP is the TCP peer address. X-Forwarded-For is never consulted on the admin listener.
func peerIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// peerWarnEvery bounds the refused-peer warnings: one per distinct IP per 10 minutes, at most peerWarnMax IPs.
const (
	peerWarnEvery = 10 * time.Minute
	peerWarnMax   = 1024
)

// peerGate refuses every request from a TCP peer outside the allowed CIDRs with 403, before anything else runs.
func (s *server) peerGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := peerIP(r)
		addr, err := netip.ParseAddr(ip)
		if err != nil || !s.allowed(addr.Unmap()) {
			s.warnPeer(ip)
			writeError(w, r, nil, errPeerForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) allowed(addr netip.Addr) bool {
	for _, p := range s.cfg.Admin.AllowedCIDRs {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

type peerWarner struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func (s *server) warnPeer(ip string) {
	s.peers.mu.Lock()
	now := time.Now()
	last, seen := s.peers.last[ip]
	warn := !seen || now.Sub(last) >= peerWarnEvery
	if warn {
		if len(s.peers.last) >= peerWarnMax {
			clear(s.peers.last)
		}
		s.peers.last[ip] = now
	}
	s.peers.mu.Unlock()
	if warn {
		s.log.Warn("admin request refused: peer not in CATAN_ADMIN_ALLOWED_CIDRS", "peer", ip)
	}
}

// contentSecurityPolicy is the admin SPA's policy (§4.3): same-origin everything, no inline code.
const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; font-src 'self'; style-src 'self'; " +
	"script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; " +
	"frame-ancestors 'none'"

const apiPrefix = "/api/admin/"

// securityHeaders sets the headers of §4.3 on every response; API responses are never cached.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		if strings.HasPrefix(r.URL.Path, apiPrefix) {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// originCheck refuses POST and DELETE whose Origin names another host:port than the request (a second layer: there
// are no cookies, so no ambient credential to abuse). A missing Origin is allowed (curl, e2e).
func originCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodDelete {
			if o := r.Header.Get("Origin"); o != "" {
				u, err := url.Parse(o)
				if err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
					writeError(w, r, nil, errCrossOrigin)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

type sessionKey struct{}

func sessionFrom(r *http.Request) admin.Session {
	s, _ := r.Context().Value(sessionKey{}).(admin.Session)
	return s
}

func actorFrom(r *http.Request) admin.Actor {
	return admin.Actor{IP: peerIP(r), SessionID8: sessionFrom(r).ID8}
}

// bearerToken reads the token from the Authorization header only; a ?token= query parameter is ignored.
func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}

// requireAdmin authenticates the admin bearer token and applies the per-session read or write limit.
func (s *server) requireAdmin(write bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			writeError(w, r, nil, errUnauthenticated)
			return
		}
		sess, err := s.svc.Sessions().Authenticate(token)
		if err != nil {
			writeError(w, r, nil, errUnauthenticated)
			return
		}
		lim := s.readLim
		if write {
			lim = s.writeLim
		}
		if !lim.Allow(sess.ID8) {
			writeError(w, r, nil, errRateLimited)
			return
		}
		// r.URL.Query() silently drops pairs it cannot parse (a raw ';', a bad escape), which would turn
		// "sort=id;DROP TABLE users" into "no sort". Refuse the whole query instead (fail closed).
		if _, err := url.ParseQuery(r.URL.RawQuery); err != nil {
			writeError(w, r, nil, badRequest("malformed query string"))
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, sess)))
	}
}
