//go:build interop

// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package interop

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/agent"
	"github.com/go-spop/spop/request"
)

type haproxy struct {
	version string
	name    string
	url     string
	backend *backend
	client  *http.Client
}

type haproxyConfig struct {
	Version    string
	Port       int
	Agent      string
	Backend    string
	Processing string
	Backends   string
	Frontend   string
	Global     string
	Args       string
}

func (c haproxyConfig) AtLeast(version string) bool {
	return atLeast(c.Version, version)
}

func atLeast(version, minimum string) bool {
	return slices.Compare(numbers(version), numbers(minimum)) >= 0
}

// numbers returns the parts of a version as numbers, since 3.10 is later than 3.9,
// and 3.2.1 is a 3.2. Anything else has no place in the order, so it panics instead
// of passing for the oldest version.
func numbers(version string) []int {
	parts := strings.Split(version, ".")
	numbers := make([]int, len(parts))

	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			panic(fmt.Sprintf("interop: %q is not a version of HAProxy such as 3.2", version))
		}

		numbers[i] = n
	}

	return numbers
}

func forEachVersion(t *testing.T, fn func(t *testing.T, version string)) {
	t.Helper()

	versions := defaultVersions
	if v := os.Getenv("SPOP_INTEROP_HAPROXY"); v != "" {
		versions = strings.Split(v, ",")
	}

	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			fn(t, version)
		})
	}
}

func startHAProxy(t *testing.T, version, agentAddr string, options ...func(*haproxyConfig)) *haproxy {
	t.Helper()

	b := newBackend(t)

	config := haproxyConfig{
		Version:    version,
		Port:       freePort(t),
		Agent:      agentAddr,
		Backend:    b.Listener.Addr().String(),
		Processing: "1s",
	}

	for _, option := range options {
		option(&config)
	}

	dir := t.TempDir()
	require.NoError(t, os.Chmod(filepath.Dir(dir), 0o755))
	require.NoError(t, os.Chmod(dir, 0o755))

	for _, name := range []string{"haproxy.cfg", "spoe.cfg"} {
		tmpl, err := template.ParseFiles(filepath.Join("testdata", name))
		require.NoError(t, err)

		var buf bytes.Buffer

		require.NoError(t, tmpl.Execute(&buf, config))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644))
	}

	return runHAProxy(t, version, dir, config.Port, b)
}

func runHAProxy(t *testing.T, version, dir string, port int, b *backend) *haproxy {
	t.Helper()

	h := &haproxy{
		version: version,
		name:    fmt.Sprintf("go-spop-interop-%d-%d", os.Getpid(), port),
		url:     fmt.Sprintf("http://127.0.0.1:%d", port),
		backend: b,
		client: &http.Client{
			Timeout:       10 * time.Second,
			Transport:     &http.Transport{MaxIdleConnsPerHost: 100},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}

	out, err := exec.Command("docker", "run", "--detach", "--network=host", "--name", h.name, "--volume", dir+":/cfg:ro", "--workdir", "/cfg",
		"haproxy:"+version, "haproxy", "-W", "-db", "-f", "/cfg/haproxy.cfg").CombinedOutput()
	require.NoError(t, err, string(out))

	t.Cleanup(func() {
		if t.Failed() {
			t.Log(h.logs(t))
		}

		_ = exec.Command("docker", "rm", "--force", h.name).Run()
	})

	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", strings.TrimPrefix(h.url, "http://"))
		if err != nil {
			return false
		}

		return conn.Close() == nil
	}, 20*time.Second, 50*time.Millisecond, "haproxy did not start")

	return h
}

func (h *haproxy) logs(t *testing.T) string {
	t.Helper()

	out, err := exec.Command("docker", "logs", h.name).CombinedOutput()
	require.NoError(t, err)

	return string(out)
}

func (h *haproxy) signal(t *testing.T, signal string) {
	t.Helper()

	out, err := exec.Command("docker", "kill", "--signal", signal, h.name).CombinedOutput()
	require.NoError(t, err, string(out))
}

func (h *haproxy) get(t *testing.T, path string, header http.Header) *http.Response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.url+path, nil)
	require.NoError(t, err)

	if header != nil {
		req.Header = header
	}

	resp, err := h.client.Do(req)
	require.NoError(t, err)

	_, err = io.Copy(io.Discard, resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	return resp
}

type backend struct {
	*httptest.Server

	mu   sync.Mutex
	last *http.Request
	hits int
}

func newBackend(t *testing.T) *backend {
	t.Helper()

	b := &backend{}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		b.last = r
		b.hits++
		b.mu.Unlock()

		w.Header().Set("X-Backend", "secret")
		w.Header().Set("Set-Cookie", "backend=1")
		w.Header().Set("X-Internal", "secret")

		if strings.HasPrefix(r.URL.Path, "/a") {
			w.Header().Set("X-Internal-Host", "secret")
		}

		if caching := r.URL.Query()["cache"]; caching != nil {
			w.Header()["Cache-Control"] = caching
		}

		_, _ = io.WriteString(w, "backend")
	}))

	t.Cleanup(b.Close)

	return b
}

func (b *backend) request() (*http.Request, int) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.last, b.hits
}

type service struct {
	*agent.Agent

	addr string
	log  *recorder
	conn *recordingListener
}

func startAgent(t *testing.T, handler func(context.Context, *request.Request) error, options ...agent.Option) *service {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	s := &service{addr: listener.Addr().String(), log: &recorder{}, conn: &recordingListener{Listener: listener}}
	s.Agent = agent.New(handler, s.log, options...)

	go func() { _ = s.Serve(s.conn) }()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		_ = s.Shutdown(ctx)
	})

	return s
}

type recorder struct {
	mu    sync.Mutex
	lines []string
}

func (r *recorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.lines = append(r.lines, fmt.Sprintf(format, args...))
}

func (r *recorder) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.lines...)
}

type recordingListener struct {
	net.Listener

	mu    sync.Mutex
	conns []*recordingConn
}

func (l *recordingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}

	c := &recordingConn{Conn: conn}

	l.mu.Lock()
	l.conns = append(l.conns, c)
	l.mu.Unlock()

	return c, nil
}

func (l *recordingListener) received() [][]byte {
	l.mu.Lock()
	defer l.mu.Unlock()

	received := make([][]byte, 0, len(l.conns))

	for _, c := range l.conns {
		c.mu.Lock()
		received = append(received, bytes.Clone(c.buf))
		c.mu.Unlock()
	}

	return received
}

type recordingConn struct {
	net.Conn

	mu  sync.Mutex
	buf []byte
}

func (c *recordingConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)

	c.mu.Lock()
	c.buf = append(c.buf, b[:n]...)
	c.mu.Unlock()

	return n, err
}

func freePort(t *testing.T) int {
	t.Helper()

	for range 1000 {
		port := firstPort + rand.IntN(lastPort-firstPort)
		if _, taken := ports.LoadOrStore(port, true); taken {
			continue
		}

		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			continue
		}

		require.NoError(t, listener.Close())

		return port
	}

	require.Fail(t, "no free port")

	return 0
}
