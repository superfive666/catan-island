// Package e2e holds black-box tests against a live server with dev login enabled.
//
// Target selection (TestMain):
//   - CATAN_E2E_URL set: test that server (e.g. a compose deployment). It must run with CATAN_ENV=development and
//     CATAN_AUTH_DEV_LOGIN=true.
//   - otherwise: build ../backend, start the binary on a free loopback port and stop it afterwards. SQLite in a temp
//     dir by default; CATAN_E2E_DB_DSN=<postgres DSN> switches the bootstrapped server to PostgreSQL.
package e2e

import (
	"context"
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

// baseURL is the server under test.
var baseURL string

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	if u := strings.TrimRight(os.Getenv("CATAN_E2E_URL"), "/"); u != "" {
		baseURL = u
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
	baseURL = p.url
	fmt.Printf("e2e: target %s (bootstrapped, db=%s)\n", p.url, p.db)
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

// serverProc is a bootstrapped catan-server.
type serverProc struct {
	dir, url, db, logPath string
	cmd                   *exec.Cmd
	exited                chan error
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
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	env := append(os.Environ(),
		"CATAN_ENV=development",
		"CATAN_AUTH_DEV_LOGIN=true",
		"CATAN_HTTP_ADDR=127.0.0.1:"+port,
		"CATAN_TURN_TIMEOUT=1s",
		"CATAN_TURN_HARD_CAP=3s",
		"CATAN_BOT_DELAY=1ms",
		"CATAN_LOG_LEVEL=info",
	)
	p := &serverProc{dir: dir, url: "http://127.0.0.1:" + port, db: "sqlite",
		logPath: filepath.Join(dir, "server.log")}
	if dsn := os.Getenv("CATAN_E2E_DB_DSN"); dsn != "" {
		env = append(env, "CATAN_DB_DRIVER=postgres", "CATAN_DB_DSN="+dsn)
		p.db = "postgres"
	} else {
		env = append(env, "CATAN_DB_DRIVER=sqlite", "CATAN_DB_PATH="+filepath.Join(dir, "e2e.db"))
	}
	if err := p.start(bin, env); err != nil {
		p.dumpLog(os.Stderr)
		return nil, err
	}
	return p, nil
}

func (p *serverProc) start(bin string, env []string) error {
	logf, err := os.OpenFile(p.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	cmd := exec.Command(bin)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		_ = logf.Close()
		return err
	}
	p.cmd, p.exited = cmd, make(chan error, 1)
	go func() { p.exited <- cmd.Wait(); _ = logf.Close() }()
	deadline := time.Now().Add(startupTimeout)
	for time.Now().Before(deadline) {
		select {
		case err := <-p.exited:
			p.cmd = nil
			return fmt.Errorf("server exited during startup: %w", err)
		default:
		}
		if healthy(p.url) {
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
