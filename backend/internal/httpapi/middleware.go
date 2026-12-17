package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/store"
)

type userKeyCtx struct{}

// userFrom returns the authenticated caller; only requireAuth puts it there.
func userFrom(r *http.Request) store.User {
	u, _ := r.Context().Value(userKeyCtx{}).(store.User)
	return u
}

// requireAuth authenticates the bearer token (Authorization header only, never the query string) and stores the
// user in the request context. It is the only source of the caller's identity (SECURITY.md §3).
func (s *server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			writeError(w, r, s.log, errUnauthenticated)
			return
		}
		u, err := s.auth.Authenticate(r.Context(), token)
		if err != nil {
			writeError(w, r, s.log, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKeyCtx{}, u)))
	}
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}

// limitBy rejects requests over the per-key token bucket with 429 rate_limited.
func (s *server) limitBy(l *limiter, key func(*http.Request) string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(key(r)) {
			writeError(w, r, s.log, errRateLimited)
			return
		}
		next(w, r)
	}
}

func userKey(r *http.Request) string {
	return "u" + strconv.FormatInt(userFrom(r).ID, 10)
}

// clientIP returns the address used for per-IP limits: the TCP peer, unless the peer is a configured trusted
// proxy, in which case the right-most X-Forwarded-For entry that is not itself a trusted proxy. Entries further
// left are client-controlled and never used.
func (s *server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !s.trusted(host) {
		s.warnUntrustedPrivatePeer(host)
		return host
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		if _, err := netip.ParseAddr(hop); err != nil {
			return host // malformed chain: fall back to the proxy itself
		}
		if !s.trusted(hop) {
			return hop
		}
	}
	return host
}

// warnUntrustedPrivatePeer logs once when production traffic comes from a private or loopback peer that is not a
// trusted proxy: probably the ingress, so every client would share one per-IP bucket (DEPLOYMENT.md §1.1).
func (s *server) warnUntrustedPrivatePeer(peer string) {
	if s.cfg.Env != config.EnvProduction {
		return
	}
	addr, err := netip.ParseAddr(peer)
	if err != nil {
		return
	}
	addr = addr.Unmap()
	if !addr.IsPrivate() && !addr.IsLoopback() {
		return
	}
	s.proxyWarn.Do(func() {
		s.log.Warn("request from a private peer that is not a trusted proxy: per-IP rate limits treat every client "+
			"behind it as one; set CATAN_TRUSTED_PROXIES to the ingress CIDR", "peer", addr.String())
	})
}

func (s *server) trusted(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range s.cfg.TrustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// contentSecurityPolicy is the landing page's policy plus frame-ancestors, which only works as a header.
const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; " +
	"form-action 'self'; frame-ancestors 'none'"

// securityHeaders sets the headers of SECURITY.md §3 on every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		next.ServeHTTP(w, r)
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

// Unwrap lets http.ResponseController (used by the WebSocket upgrade) reach the underlying writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

type requestIDKey struct{}

// requestIDRE bounds inbound ids (from the ingress or a client) to a log-safe charset and length.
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

// quietRoutes are probed constantly and logged at debug level only.
var quietRoutes = map[string]bool{"GET /healthz": true, "GET /readyz": true}

// observe assigns a request id (echoed as X-Request-ID), recovers panics and logs one access line per request.
// The route is the matched pattern, never the raw path with ids; headers (Authorization), query strings and bodies
// are never logged.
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
				s.log.Error("panic", "request_id", id, "method", r.Method, "route", r.Pattern, "panic", v,
					"stack", string(debug.Stack()))
				writeError(rec, r, nil, errInternal)
			}
			route := r.Pattern
			if route == "" {
				route = "unmatched"
			}
			level := slog.LevelInfo
			if quietRoutes[route] {
				level = slog.LevelDebug
			}
			s.log.Log(r.Context(), level, "http", "request_id", id, "method", r.Method, "route", route,
				"status", rec.status, "bytes", rec.bytes, "ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

// limiter is a keyed token bucket: rate tokens per second, up to burst.
type limiter struct {
	rate  float64
	burst float64

	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

// limiterMaxKeys bounds the bucket map; full buckets carry no state and are pruned first.
const limiterMaxKeys = 10000

func newLimiter(rate, burst float64) *limiter {
	return &limiter{rate: rate, burst: burst, buckets: map[string]*bucket{}}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= limiterMaxKeys {
			l.prune(now)
		}
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (l *limiter) prune(now time.Time) {
	for k, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.rate >= l.burst {
			delete(l.buckets, k)
		}
	}
}
