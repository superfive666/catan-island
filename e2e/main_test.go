// Package e2e holds black-box tests against a live server with dev login enabled: real HTTP and WebSocket only,
// no backend package is imported. Every REST response and every WebSocket message is validated against
// contracts/openapi.yaml.
//
// Target selection (TestMain):
//   - CATAN_E2E_URL set: test that server (e.g. a compose deployment). It must run with CATAN_ENV=development and
//     CATAN_AUTH_DEV_LOGIN=true, ideally with the fast clocks of bootClocks (deploy/compose/docker-compose.e2e.yml
//     sets the same ones).
//   - otherwise: build ../backend, start the binary on a free loopback port and stop it afterwards. SQLite in a temp
//     dir by default; CATAN_E2E_DB_DSN=<postgres DSN> switches the bootstrapped server to PostgreSQL.
//
// Admin (docs/ADMIN-DESIGN.md §12.5): the bootstrapped server also runs the admin listener on a second free loopback
// port with a random 24-character development password (CATAN_ADMIN_ADDR / CATAN_ADMIN_PASSWORD). A remote target
// names its admin listener with CATAN_E2E_ADMIN_URL + CATAN_E2E_ADMIN_PASSWORD; without both, the admin tests skip.
//
// CATAN_E2E_TRUSTED_XFF=1 declares that the target believes X-Forwarded-For from this client (always true for the
// bootstrapped server). Each login then gets its own client IP, so the per-IP login limit is never shared by the
// whole suite. Remote crash tests need CATAN_E2E_KILL_CMD and CATAN_E2E_START_CMD (see needLifecycle).
//
// The complete human + bot game (fullgame_test.go) runs only with CATAN_E2E_FULL=1 (`make run-full`, and the
// verbose `make run` used by the root check-strict), so the everyday gate stays fast.
package e2e

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	startupTimeout = 60 * time.Second
	stopTimeout    = 20 * time.Second
)

// bootClocks are the server clocks of the bootstrapped server: short enough that an idle human never holds a test
// for long, long enough that a scripted human always acts well inside them.
var bootClocks = []string{
	"CATAN_SETUP_TIMEOUT=3s",
	"CATAN_TURN_TIMEOUT=3s",
	"CATAN_DISCARD_TIMEOUT=3s",
	"CATAN_ROBBER_TIMEOUT=3s",
	"CATAN_TRADE_TIMEOUT=3s",
	"CATAN_TURN_HARD_CAP=10s",
	"CATAN_ANIM_GRACE=500ms",
	"CATAN_BOT_DELAY=1ms",
}

// target describes the server under test.
type target struct {
	url        string
	trustedXFF bool
	proc       *serverProc // nil when testing a remote server

	adminURL      string // admin listener base URL; empty = admin tests skip (remote target without admin)
	adminPassword string
}

var tgt target

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	if u := strings.TrimRight(os.Getenv("CATAN_E2E_URL"), "/"); u != "" {
		tgt = target{url: u, trustedXFF: os.Getenv("CATAN_E2E_TRUSTED_XFF") == "1"}
		au, pw := strings.TrimRight(os.Getenv("CATAN_E2E_ADMIN_URL"), "/"), os.Getenv("CATAN_E2E_ADMIN_PASSWORD")
		if au != "" && pw != "" {
			tgt.adminURL, tgt.adminPassword = au, pw
		}
		fmt.Printf("e2e: target %s (remote)\n", u)
		if err := waitHealthy(u, startupTimeout); err != nil {
			fmt.Fprintln(os.Stderr, "e2e:", err)
			return 1
		}
		return m.Run()
	}
	p, err := bootstrap()
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: bootstrap:", err)
		return 1
	}
	tgt = target{url: p.url, trustedXFF: true, proc: p, adminURL: p.adminURL, adminPassword: p.adminPassword}
	fmt.Printf("e2e: target %s (bootstrapped, db=%s, web=%s, admin=%s)\n", p.url, p.db, p.webDir, p.adminURL)
	code := m.Run()
	if err := p.stop(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: stop server:", err)
		code = 1
	}
	if code != 0 {
		p.dumpLog(os.Stderr)
	}
	_ = os.RemoveAll(p.dir)
	return code
}

// serverProc is a bootstrapped catan-server. Its database outlives restarts, so crash tests can check recovery.
type serverProc struct {
	dir, bin, url, db, webDir, logPath string
	adminURL, adminPassword            string
	env                                []string
	cmd                                *exec.Cmd
	exited                             chan error
}

func bootstrap() (*serverProc, error) {
	dir, err := os.MkdirTemp("", "catan-e2e-")
	if err != nil {
		return nil, err
	}
	bin := os.Getenv("CATAN_E2E_SERVER_BIN")
	if bin == "" {
		bin = filepath.Join(dir, "catan-server")
		build := exec.Command("go", "build", "-o", bin, "./cmd/catan-server")
		build.Dir = filepath.Join("..", "backend")
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("go build: %w\n%s", err, out)
		}
	}
	webDir, err := landingDir(dir)
	if err != nil {
		return nil, err
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	adminPort, err := freePort()
	if err != nil {
		return nil, err
	}
	adminPassword, err := randomPassword(24)
	if err != nil {
		return nil, err
	}
	p := &serverProc{dir: dir, bin: bin, url: "http://127.0.0.1:" + port, db: "sqlite", webDir: webDir,
		logPath: filepath.Join(dir, "server.log"), adminURL: "http://127.0.0.1:" + adminPort,
		adminPassword: adminPassword}
	p.env = append(os.Environ(),
		"CATAN_ENV=development",
		"CATAN_AUTH_DEV_LOGIN=true",
		"CATAN_HTTP_ADDR=127.0.0.1:"+port,
		"CATAN_TRUSTED_PROXIES=127.0.0.1/32,::1/128",
		"CATAN_WEB_DIR="+webDir,
		"CATAN_APK_PATH=",
		"CATAN_LOG_LEVEL=info",
		"CATAN_ADMIN_ADDR=127.0.0.1:"+adminPort,
		"CATAN_ADMIN_PASSWORD="+adminPassword,
	)
	p.env = append(p.env, bootClocks...)
	if dsn := os.Getenv("CATAN_E2E_DB_DSN"); dsn != "" {
		p.env = append(p.env, "CATAN_DB_DRIVER=postgres", "CATAN_DB_DSN="+dsn)
		p.db = "postgres"
	} else {
		p.env = append(p.env, "CATAN_DB_DRIVER=sqlite", "CATAN_DB_PATH="+filepath.Join(dir, "e2e.db"))
	}
	if err := p.start(); err != nil {
		p.dumpLog(os.Stderr)
		return nil, err
	}
	return p, nil
}

// landingDir serves the real landing build (../dist/web, written by `make -C web build` and by the root gate before
// e2e runs) when present; otherwise a one-file stand-in, so `make -C e2e check` works on a fresh clone.
func landingDir(tmp string) (string, error) {
	if d := os.Getenv("CATAN_E2E_WEB_DIR"); d != "" {
		return filepath.Abs(d)
	}
	real, err := filepath.Abs(filepath.Join("..", "dist", "web"))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(real, "index.html")); err == nil {
		return real, nil
	}
	stub := filepath.Join(tmp, "web")
	if err := os.MkdirAll(stub, 0o700); err != nil {
		return "", err
	}
	page := "<!doctype html>\n<html lang=\"en\"><head><title>CatIsland</title></head><body>CatIsland</body></html>\n"
	return stub, os.WriteFile(filepath.Join(stub, "index.html"), []byte(page), 0o600)
}

func (p *serverProc) start() error {
	return p.startWith(p.env)
}

func (p *serverProc) startWith(env []string) error {
	logf, err := os.OpenFile(p.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	cmd := exec.Command(p.bin)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		_ = logf.Close()
		return err
	}
	p.cmd, p.exited = cmd, make(chan error, 1)
	go func() { p.exited <- cmd.Wait(); _ = logf.Close() }()
	url := "http://" + strings.TrimPrefix(envValue(env, "CATAN_HTTP_ADDR"), "http://")
	deadline := time.Now().Add(startupTimeout)
	for time.Now().Before(deadline) {
		select {
		case err := <-p.exited:
			p.cmd = nil
			return fmt.Errorf("server exited during startup: %w", err)
		default:
		}
		if healthy(url) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("server not healthy within startup timeout")
}

// stop sends SIGTERM (graceful drain) and waits; a non-zero exit is an error.
func (p *serverProc) stop() error {
	if p.cmd == nil {
		return nil
	}
	defer func() { p.cmd = nil }()
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case err := <-p.exited:
		return err
	case <-time.After(stopTimeout):
		_ = p.cmd.Process.Kill()
		<-p.exited
		return errors.New("server did not stop within the shutdown budget")
	}
}

// kill crashes the server with SIGKILL: nothing is flushed, drained or closed.
func (p *serverProc) kill() error {
	if p.cmd == nil {
		return errors.New("server not running")
	}
	defer func() { p.cmd = nil }()
	if err := p.cmd.Process.Kill(); err != nil {
		return err
	}
	<-p.exited
	return nil
}

func (p *serverProc) dumpLog(w io.Writer) {
	b, err := os.ReadFile(p.logPath)
	if err != nil {
		return
	}
	const tail = 64 << 10
	if len(b) > tail {
		b = b[len(b)-tail:]
	}
	fmt.Fprintf(w, "---- server log (tail) ----\n%s\n---- end server log ----\n", b)
}

// envValue returns the last value of key in env (later entries win, as for exec).
func envValue(env []string, key string) string {
	v := ""
	for _, e := range env {
		if k, val, ok := strings.Cut(e, "="); ok && k == key {
			v = val
		}
	}
	return v
}

// randomPassword returns n characters from [A-Za-z0-9] drawn with crypto/rand (rejection sampling, no modulo bias).
func randomPassword(n int) (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, 0, n)
	buf := make([]byte, 64)
	for len(out) < n {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) < 256-256%len(alphabet) && len(out) < n {
				out = append(out, alphabet[int(b)%len(alphabet)])
			}
		}
	}
	return string(out), nil
}

func freePort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer func() { _ = l.Close() }()
	_, port, err := net.SplitHostPort(l.Addr().String())
	return port, err
}

func healthy(base string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/healthz", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = res.Body.Close()
	return res.StatusCode == http.StatusOK
}

func waitHealthy(base string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if healthy(base) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("%s not healthy within %s", base, timeout)
}

// needProc skips tests that need the bootstrapped process (its binary or environment) for remote targets.
func needProc(t *testing.T) *serverProc {
	t.Helper()
	if tgt.proc == nil {
		t.Skip("needs the bootstrapped server (CATAN_E2E_URL targets a remote server)")
	}
	return tgt.proc
}

// lifecycle crashes and restarts the server under test on the same database: the bootstrapped process directly
// (SIGKILL), a remote target through CATAN_E2E_KILL_CMD / CATAN_E2E_START_CMD (e.g. `docker compose kill -s
// SIGKILL server` / `docker compose start server`).
type lifecycle struct {
	kill, start func() error
}

func needLifecycle(t *testing.T) lifecycle {
	t.Helper()
	if p := tgt.proc; p != nil {
		return lifecycle{kill: p.kill, start: p.start}
	}
	killCmd, startCmd := os.Getenv("CATAN_E2E_KILL_CMD"), os.Getenv("CATAN_E2E_START_CMD")
	if killCmd == "" || startCmd == "" {
		t.Skip("remote target without CATAN_E2E_KILL_CMD / CATAN_E2E_START_CMD")
	}
	shell := func(cmd string) error {
		out, err := exec.Command("sh", "-c", cmd).CombinedOutput() // #nosec G204 -- operator-provided test hook
		if err != nil {
			return fmt.Errorf("%s: %w\n%s", cmd, err, out)
		}
		return nil
	}
	return lifecycle{
		kill: func() error { return shell(killCmd) },
		start: func() error {
			if err := shell(startCmd); err != nil {
				return err
			}
			return waitHealthy(tgt.url, startupTimeout)
		},
	}
}
