package admin

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/room"
	"github.com/superfive666/catan-island/backend/internal/store"
)

// Rooms is the room manager surface the admin uses (*room.Manager).
type Rooms interface {
	AdminSnapshot(ctx context.Context) []room.AdminRoom
	AdminCounts(ctx context.Context) room.AdminCounts
	AdminQuarantine(ctx context.Context, number string, cause error) (int64, error)
	AdminLeave(ctx context.Context, userID int64) (string, string, error)
	AdminLeaveEffect(ctx context.Context, userID int64) (string, string)
	UserRoomNumber(userID int64) (string, bool)
	ProfileChanged(userID int64, nickname string)
}

// Hub is the realtime surface the admin uses (*realtime.Hub).
type Hub interface {
	Count() int
	Connected(userID int64) bool
	Disconnect(userID int64)
}

// Deps are the service's collaborators.
type Deps struct {
	Config    config.Config
	Store     *store.Store     // main handle: moderation writes and audit
	Analytics *store.Analytics // read-only handle: every report and list
	Rooms     Rooms
	Hub       Hub
	Log       *slog.Logger
	Now       func() time.Time // nil: the wall clock
	StartedAt time.Time        // process start, for uptime
}

// Cache lifetimes (§7).
const (
	reportTTL   = 60 * time.Second
	overviewTTL = 10 * time.Second
	systemTTL   = 15 * time.Second
)

// Service is the admin service layer.
type Service struct {
	cfg      config.Config
	st       *store.Store
	an       *store.Analytics
	rooms    Rooms
	hub      Hub
	log      *slog.Logger
	now      func() time.Time
	started  time.Time
	cache    *Cache
	sessions *Sessions
}

// NewService builds the service and its session store from the configured credential.
func NewService(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.StartedAt.IsZero() {
		d.StartedAt = d.Now()
	}
	s := &Service{cfg: d.Config, st: d.Store, an: d.Analytics, rooms: d.Rooms, hub: d.Hub, log: d.Log, now: d.Now,
		started: d.StartedAt, cache: NewCache(d.Now)}
	cred := NewCredential(d.Config.Admin.PasswordHash, d.Config.Admin.DevPassword)
	s.sessions = NewSessions(cred, d.Config.Admin.SessionTTL, d.Config.Admin.IdleTimeout, s.appendAudit, d.Now)
	return s
}

// Sessions is the admin session store.
func (s *Service) Sessions() *Sessions { return s.sessions }

// Now is the service clock (the HTTP layer validates ranges against it).
func (s *Service) Now() time.Time { return s.now() }

// appendAudit writes an audit row, logging (never failing the caller) on error.
func (s *Service) appendAudit(ctx context.Context, e store.AuditEntry) error {
	if err := s.st.AppendAudit(ctx, e); err != nil {
		s.log.Error("admin audit write failed", "action", e.Action, "err", err)
		return err
	}
	return nil
}

// classify maps store and context errors to service errors: timeouts are ErrUnavailable, a missing row
// ErrNotFound.
func classify(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.DeadlineExceeded):
		return errors.Join(ErrUnavailable, err)
	case errors.Is(err, store.ErrNotFound), errors.Is(err, room.ErrNotFound):
		return errors.Join(ErrNotFound, err)
	}
	return err
}

// cached runs fn through the cache under key and stamps the age.
func cached[T any](s *Service, key string, ttl time.Duration, fn func() (T, error)) (T, int, error) {
	v, age, err := s.cache.Get(key, ttl, func() (any, error) { return fn() })
	if err != nil {
		var zero T
		return zero, 0, classify(err)
	}
	return v.(T), int(age / time.Second), nil
}

func (s *Service) meta(r Range, age int) ReportMeta {
	return ReportMeta{Range: r.View(), GeneratedAt: stamp(s.now().Add(-time.Duration(age) * time.Second)),
		CacheAgeSeconds: age}
}

func rangeKey(report string, r Range) string {
	return report + "|" + date(r.From) + "|" + date(r.To) + "|" + itoa(int64(r.TZOffset))
}
