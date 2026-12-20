// Package admin is the service layer of the operator console (docs/ADMIN-DESIGN.md §3, §4, §7): admin sessions
// and login lockout, moderation that reuses the player lifecycle, report aggregation (pure functions in
// reports.go), a result cache and the system snapshot. It reads through the read-only analytics handle and writes
// only moderation changes and audit rows through the main store. It never reads games.init_json, and no hand,
// development card or deck order leaves it.
package admin

import (
	"sync"
	"time"
)

// Limiter is a keyed token bucket: rate tokens per second up to burst. The key map is bounded.
type Limiter struct {
	rate  float64
	burst float64
	now   func() time.Time

	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

// limiterMaxKeys bounds the bucket map; full buckets carry no state and are pruned first.
const limiterMaxKeys = 10000

// NewLimiter returns a limiter; now nil means the wall clock.
func NewLimiter(rate, burst float64, now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{rate: rate, burst: burst, now: now, buckets: map[string]*bucket{}}
}

// Allow takes one token for key, reporting false when none is left.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= limiterMaxKeys {
			l.prune(now)
		}
		if len(l.buckets) >= limiterMaxKeys {
			return false // every bucket is in use: fail closed rather than grow without bound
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

func (l *Limiter) prune(now time.Time) {
	for k, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.rate >= l.burst {
			delete(l.buckets, k)
		}
	}
}
