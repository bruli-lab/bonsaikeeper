//go:build functional

package harness

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	startTimeout = 15 * time.Second
	stopTimeout  = 10 * time.Second
)

var binaryPath string

func BuildApp(ctx context.Context) (cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "bonsai-keeper-functional-*")
	if err != nil {
		return nil, err
	}
	root, err := moduleRoot(ctx)
	if err != nil {
		return nil, err
	}
	binaryPath = filepath.Join(dir, "bonsai-keeper")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binaryPath, "./cmd/bonsai-keeper")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("failed to build app: %w\n%s", err, out)
	}
	return func() { _ = os.RemoveAll(dir) }, nil
}

func moduleRoot(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "go", "env", "GOMOD").Output()
	if err != nil {
		return "", err
	}
	return filepath.Dir(strings.TrimSpace(string(out))), nil
}

type Options struct {
	DatabaseURL  string
	Registration bool
	Env          []string
}

type App struct {
	cmd     *exec.Cmd
	logs    *syncBuffer
	done    chan struct{}
	BaseURL string
}

func Start(t *testing.T, opts *Options) *App {
	t.Helper()
	serverHost := FreeHost(t)
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), binaryPath)
	db, err := url.Parse(opts.DatabaseURL)
	require.NoError(t, err)
	password, _ := db.User.Password()
	cmd.Env = append(os.Environ(),
		"SERVER_HOST="+serverHost,
		"LOG_LEVEL=debug",
		"COOKIE_SECURE=false",
		"DB_HOST="+db.Hostname(),
		"DB_PORT="+db.Port(),
		"DB_NAME="+strings.TrimPrefix(db.Path, "/"),
		"DB_USER="+db.User.Username(),
		"DB_PASSWORD="+password,
		"OTEL_TRACES_EXPORTER=none",
		"REGISTRATION_ENABLED="+strconv.FormatBool(opts.Registration),
	)
	cmd.Env = append(cmd.Env, storageEnv()...)
	cmd.Env = append(cmd.Env, opts.Env...)
	logs := &syncBuffer{}
	cmd.Stdout = logs
	cmd.Stderr = logs
	require.NoError(t, cmd.Start())
	app := &App{
		cmd:     cmd,
		logs:    logs,
		done:    make(chan struct{}),
		BaseURL: "http://" + serverHost,
	}
	go func() {
		_ = cmd.Wait()
		close(app.done)
	}()
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("app logs:\n%s", app.Logs())
		}
		_ = app.Stop()
	})
	app.waitHealthy(t)
	return app
}

func (a *App) waitHealthy(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool {
		return a.Healthy(t.Context())
	}, startTimeout, 100*time.Millisecond, "app is not healthy:\n%s", a.Logs())
}

func (a *App) Healthy(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.BaseURL+"/readyz", http.NoBody)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (a *App) Stop() int {
	select {
	case <-a.done:
	default:
		_ = a.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-a.done:
		case <-time.After(stopTimeout):
			_ = a.cmd.Process.Kill()
			<-a.done
		}
	}
	return a.cmd.ProcessState.ExitCode()
}

func (a *App) Logs() string {
	return a.logs.String()
}

func FreeHost(t *testing.T) string {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	host := ln.Addr().String()
	require.NoError(t, ln.Close())
	return host
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
