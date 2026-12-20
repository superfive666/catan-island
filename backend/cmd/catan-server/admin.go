package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/superfive666/catan-island/backend/internal/admin"
	"github.com/superfive666/catan-island/backend/internal/adminapi"
	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/realtime"
	"github.com/superfive666/catan-island/backend/internal/room"
	"github.com/superfive666/catan-island/backend/internal/store"
)

// Admin password rules for -admin-hash (§4.4): a generated hash always has cost 12 and a long password.
const (
	minAdminPasswordRunes = 16
	maxAdminPasswordBytes = 72 // bcrypt's input limit
	adminHashCost         = config.MinAdminBcryptCost
)

// hashAdminPassword reads one line (the password) from in and prints its bcrypt hash. The password is never
// echoed.
func hashAdminPassword(in io.Reader, out, errOut io.Writer) int {
	line, err := bufio.NewReader(io.LimitReader(in, 4096)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		_, _ = fmt.Fprintln(errOut, "admin-hash: cannot read the password from stdin")
		return 1
	}
	pw := strings.TrimRight(line, "\r\n")
	if utf8.RuneCountInString(pw) < minAdminPasswordRunes || len(pw) > maxAdminPasswordBytes {
		_, _ = fmt.Fprintf(errOut, "admin-hash: the password must be at least %d characters and at most %d bytes\n",
			minAdminPasswordRunes, maxAdminPasswordBytes)
		return 1
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), adminHashCost)
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "admin-hash: cannot hash the password")
		return 1
	}
	_, _ = fmt.Fprintln(out, string(hash))
	return 0
}

// adminServer is the running admin listener, or a no-op when the admin is off.
type adminServer struct {
	srv *http.Server
	an  *store.Analytics
}

// startAdmin starts the admin listener when CATAN_ADMIN_ADDR is set. Nothing is opened or bound otherwise. If the
// listener fails after start, stop shuts the whole server down (fail-closed: no half-running admin).
func startAdmin(ctx context.Context, cfg config.Config, log *slog.Logger, st *store.Store, rooms *room.Manager,
	hub *realtime.Hub, stop context.CancelFunc) (*adminServer, error) {
	if !cfg.AdminEnabled() {
		return &adminServer{}, nil
	}
	an, err := store.OpenAnalytics(ctx, dbOptions(cfg))
	if err != nil {
		return nil, fmt.Errorf("admin analytics handle: %w", err)
	}
	ln, err := net.Listen("tcp", cfg.Admin.Addr)
	if err != nil {
		_ = an.Close()
		return nil, fmt.Errorf("admin listener: %w", err)
	}
	svc := admin.NewService(admin.Deps{Config: cfg, Store: st, Analytics: an, Rooms: rooms, Hub: hub, Log: log})
	srv := &http.Server{
		Handler:           adminapi.NewHandler(adminapi.Deps{Config: cfg, Service: svc, Log: log}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	cidrs := make([]string, 0, len(cfg.Admin.AllowedCIDRs))
	for _, p := range cfg.Admin.AllowedCIDRs {
		cidrs = append(cidrs, p.String())
	}
	log.Info("admin listener enabled", "addr", cfg.Admin.Addr, "allowed_cidrs", strings.Join(cidrs, ","),
		"web", cfg.Admin.WebDir != "")
	if cfg.Admin.DevPassword != "" {
		log.Warn("ADMIN DEV PASSWORD IN USE: never expose this server")
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("admin listener failed; shutting down", "err", err)
			stop()
		}
	}()
	return &adminServer{srv: srv, an: an}, nil
}

// shutdown drains the admin listener and closes its database handle.
func (a *adminServer) shutdown(log *slog.Logger) {
	if a.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := a.srv.Shutdown(ctx); err != nil {
		log.Warn("admin drain incomplete, closing remaining connections", "err", err)
		_ = a.srv.Close()
	}
	_ = a.an.Close()
}

// sampler records the concurrency history every 5 minutes (§5.4), whether or not the admin is on, so the history
// exists when it is turned on. Errors are only logged.
type sampler struct {
	st    *store.Store
	rooms *room.Manager
	hub   *realtime.Hub
}

func (s sampler) run(ctx context.Context, log *slog.Logger, now time.Time) {
	c := s.rooms.AdminCounts(ctx)
	if err := s.st.InsertOpsSample(ctx, now.Truncate(time.Minute), s.hub.Count(), c.Open, c.Playing); err != nil {
		log.Warn("ops sample", "err", err)
	}
	if err := s.st.DeleteOpsSamplesBefore(ctx, now.Add(-admin.SampleRetention)); err != nil {
		log.Warn("ops sample retention", "err", err)
	}
}
