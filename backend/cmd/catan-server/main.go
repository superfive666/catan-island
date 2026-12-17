// Command catan-server runs the CatIsland game server: API, WebSocket, landing page and APK download in one process
// (docs/ARCHITECTURE.md, docs/DEPLOYMENT.md).
//
// With -healthcheck it instead probes /healthz of a server running in the same container and exits 0 or 1; the
// distroless image has no shell or curl for the compose healthcheck.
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

	"github.com/superfive666/catan-island/backend/internal/config"
	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/httpapi"
	"github.com/superfive666/catan-island/backend/internal/realtime"
	"github.com/superfive666/catan-island/backend/internal/store"
)

const shutdownTimeout = 10 * time.Second // HTTP drain

var errDraining = errors.New("shutting down")

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe the local server's /healthz and exit")
	flag.Parse()
	if *healthcheck {
		os.Exit(probe())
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
		Handler:           httpapi.NewHandler(httpapi.Deps{Config: cfg, Ready: ready, Log: log}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	// Shutdown order: fail readiness, close WebSockets (1001; clients reconnect), drain HTTP, then (deferred) close
	// the database. HTTP is force-closed if it overruns so nothing writes after the database closes.
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		log.Info("shutting down")
		draining.Store(true)
		httpCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := hub.Shutdown(httpCtx); err != nil {
			log.Warn("websocket drain incomplete", "err", err)
		}
		if err := srv.Shutdown(httpCtx); err != nil {
			log.Warn("http drain incomplete, closing remaining connections", "err", err)
			_ = srv.Close()
		}
	}()
	log.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env, "google_login", cfg.GoogleLoginEnabled())
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-drained
	log.Info("shutdown complete")
	return nil
}

// dbOptions maps configuration to store options: SQLite reads a file path, PostgreSQL a DSN.
func dbOptions(cfg config.Config) store.Options {
	if cfg.DBDriver == config.DBDriverPostgres {
		return store.Options{Driver: store.DriverPostgres, DSN: cfg.DBDSN, MaxOpenConns: cfg.DBMaxConns}
	}
	return store.Options{Driver: store.DriverSQLite, DSN: cfg.DBPath}
}
