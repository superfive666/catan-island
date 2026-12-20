// Command catan-server runs the CatIsland game server: API, WebSocket, landing page and APK download in one process
// (docs/ARCHITECTURE.md, docs/DEPLOYMENT.md).
//
// With -healthcheck it instead probes /healthz of a server running in the same container and exits 0 or 1; the
// distroless image has no shell or curl for the compose healthcheck. With -admin-hash it reads the operator password
// from stdin and prints its bcrypt hash for CATAN_ADMIN_PASSWORD_HASH (docs/ADMIN-DESIGN.md §4.4).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/superfive666/catan-island/backend/internal/admin"
	"github.com/superfive666/catan-island/backend/internal/auth"
	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/httpapi"
	"github.com/superfive666/catan-island/backend/internal/realtime"
	"github.com/superfive666/catan-island/backend/internal/room"
	"github.com/superfive666/catan-island/backend/internal/store"
)

const shutdownTimeout = 10 * time.Second // HTTP drain

var errDraining = errors.New("shutting down")

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe the local server's /healthz and exit")
	adminHash := flag.Bool("admin-hash", false, "read the admin password from stdin, print its bcrypt hash and exit")
	flag.Parse()
	if *healthcheck {
		os.Exit(probe())
	}
	if *adminHash {
		os.Exit(hashAdminPassword(os.Stdin, os.Stdout, os.Stderr))
	}
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// probe requests /healthz on the loopback address of CATAN_HTTP_ADDR.
func probe() int {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_, port, err := net.SplitHostPort(cfg.HTTPAddr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthz:", resp.Status)
		return 1
	}
	return 0
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	_ = l.UnmarshalText([]byte(level)) // validated by config.Load
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}

func run() error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	slog.SetDefault(log)
	if cfg.DevLogin {
		log.Warn("DEV LOGIN ENABLED: anyone can sign in as any dev user; never expose this server")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if _, err := game.LoadIsland(); err != nil {
		return err
	}
	st, err := store.Open(ctx, dbOptions(cfg))
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	log.Info("database ready", "driver", st.Driver())

	hub := realtime.NewHub(log)
	rooms := room.NewManager(st, hub, room.Options{Timers: cfg.Timers}, log)
	hub.OnConnect, hub.OnDisconnect = rooms.UserConnected, rooms.UserDisconnected
	if err := rooms.Load(ctx); err != nil {
		return fmt.Errorf("resume rooms: %w", err)
	}
	defer rooms.Shutdown() // after HTTP has drained: in-flight actions finish, then every actor and clock stops
	authSvc := auth.NewService(st, auth.NewGoogleVerifier(ctx, cfg.OIDCIssuer, cfg.OIDCClientIDs), cfg.SessionTTL,
		cfg.DevLogin)
	go housekeeping(ctx, log, rooms, authSvc, sampler{st: st, rooms: rooms, hub: hub})

	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("http listener: %w", err)
	}
	var draining atomic.Bool
	ready := func(ctx context.Context) error {
		if draining.Load() {
			return errDraining
		}
		return st.Ping(ctx)
	}
	srv := &http.Server{
		Handler: httpapi.NewHandler(httpapi.Deps{Config: cfg, Auth: authSvc, Rooms: rooms, Hub: hub, Ready: ready,
			Log: log}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	// Shutdown order: fail readiness, close WebSockets (1001; clients reconnect), drain HTTP, then (deferred) stop
	// the room actors and close the database. HTTP is force-closed if it overruns, so nothing writes after the
	// database closes. Every applied action is already persisted: games resume on the next start.
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		log.Info("shutting down")
		draining.Store(true)
		drainCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := hub.Shutdown(drainCtx); err != nil {
			log.Warn("websocket drain incomplete", "err", err)
		}
		if err := srv.Shutdown(drainCtx); err != nil {
			log.Warn("http drain incomplete, closing remaining connections", "err", err)
			_ = srv.Close()
		}
	}()
	adminSrv, err := startAdmin(ctx, cfg, log, st, rooms, hub, stop)
	if err != nil {
		return err
	}
	log.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env, "google_login", cfg.GoogleLoginEnabled())
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-drained
	adminSrv.shutdown(log)
	log.Info("shutdown complete")
	return nil
}

// Housekeeping intervals: idle open rooms are closed after 30 minutes (SECURITY.md §3), expired sessions purged.
const (
	reapInterval  = time.Minute
	purgeInterval = time.Hour
)

// housekeeping reaps idle rooms, purges expired sessions and records the ops samples until ctx ends.
func housekeeping(ctx context.Context, log *slog.Logger, rooms *room.Manager, authSvc *auth.Service, smp sampler) {
	reap := time.NewTicker(reapInterval)
	defer reap.Stop()
	purge := time.NewTicker(purgeInterval)
	defer purge.Stop()
	sample := time.NewTicker(admin.SampleInterval)
	defer sample.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sample.C:
			smp.run(ctx, log, time.Now())
		case <-reap.C:
			rooms.ReapIdle()
		case <-purge.C:
			if err := authSvc.PurgeExpired(ctx); err != nil {
				log.Warn("purge expired sessions", "err", err)
			}
		}
	}
}

// dbOptions maps configuration to store options: SQLite reads a file path, PostgreSQL a DSN.
func dbOptions(cfg config.Config) store.Options {
	if cfg.DBDriver == config.DBDriverPostgres {
		return store.Options{Driver: store.DriverPostgres, DSN: cfg.DBDSN, MaxOpenConns: cfg.DBMaxConns}
	}
	return store.Options{Driver: store.DriverSQLite, DSN: cfg.DBPath}
}
