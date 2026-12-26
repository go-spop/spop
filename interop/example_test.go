//go:build interop

// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package interop

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExampleAuth(t *testing.T) {
	testCases := []struct {
		name     string
		have     http.Header
		expected int
		location string
	}{
		{"ShouldAllow", http.Header{"Cookie": {"a=1; session=john-secret; b=2"}, "Remote-User": {"admin"}, "Remote-Name": {"admin"}, "X-Forwarded-For": {"192.0.2.1"}}, http.StatusOK, ""},
		{"ShouldRedirect", nil, http.StatusFound, "https://auth.example.com/?rd=%2Fa%3Fb%3Dc"},
		{"ShouldRejectUnderscore", http.Header{"Cookie": {"session=john-secret"}, "Remote_User": {"admin"}}, http.StatusBadRequest, ""},
		{"ShouldRejectConnectionOption", http.Header{"Cookie": {"session=john-secret"}, "Connection": {"Remote-User"}}, http.StatusBadRequest, ""},
		{"ShouldDeny", http.Header{"Cookie": {"session=other"}, "Remote-User": {"admin"}}, http.StatusUnauthorized, ""},
	}

	binary := filepath.Join(t.TempDir(), "auth")
	output, err := exec.Command("go", "build", "-o", binary, "../examples/auth").CombinedOutput()
	require.NoError(t, err, string(output))

	forEachVersion(t, func(t *testing.T, version string) {
		address := fmt.Sprintf("127.0.0.1:%d", freePort(t))
		example := exec.Command(binary, "-listen", address)
		require.NoError(t, example.Start())
		t.Cleanup(func() { _ = example.Wait() })
		t.Cleanup(func() { _ = example.Process.Signal(os.Interrupt) })

		require.Eventually(t, func() bool {
			conn, err := net.Dial("tcp", address)

			return err == nil && conn.Close() == nil
		}, 10*time.Second, 20*time.Millisecond)

		h := startExample(t, version, address, nil)

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				resp := h.get(t, "/a?b=c", tc.have)
				forwarded, hits := h.backend.request()

				require.Equal(t, tc.expected, resp.StatusCode)
				assert.Equal(t, tc.location, resp.Header.Get("Location"))
				assert.Equal(t, 1, hits)
				assert.Equal(t, []string{"john"}, forwarded.Header.Values("Remote-User"))
				assert.Equal(t, []string{"dev,ops"}, forwarded.Header.Values("Remote-Groups"))
				assert.Empty(t, forwarded.Header.Values("Remote-Name"))
				assert.Equal(t, []string{"127.0.0.1"}, forwarded.Header.Values("X-Forwarded-For"))
				assert.Equal(t, []string{"a=1; b=2"}, forwarded.Header.Values("Cookie"))

				if tc.expected == http.StatusOK {
					assert.Equal(t, "private", resp.Header.Get("Cache-Control"))
					assert.Empty(t, resp.Header.Values("X-Internal-Host"))
					assert.Equal(t, "secret", resp.Header.Get("X-Backend"))
				}
			})
		}

		// What the backend says about caches stays, apart from what would let a shared
		// one keep the response.
		for have, expected := range map[string]string{
			"cache=no-store": "no-store",
			"cache=no-cache": "private, no-cache",
			"cache=public,+max-age%3D60,+s-maxage%3D600":     "private, max-age=60",
			"cache=private,+max-age%3D60":                    "private, max-age=60",
			"cache=max-age%3D60&cache=no-store":              "max-age=60, no-store",
			"cache=private%3D%22set-cookie%22,+max-age%3D60": "private, private=\"set-cookie\", max-age=60",
			// A comma in a quoted value doesn't end the directive, and a name in it isn't one.
			"cache=no-cache%3D%22x-a,+public,+x-b%22":   "private, no-cache=\"x-a, public, x-b\"",
			"cache=no-cache%3D%22x-a,+no-store,+x-b%22": "private, no-cache=\"x-a, no-store, x-b\"",
		} {
			resp := h.get(t, "/a?"+have, http.Header{"Cookie": {"session=john-secret"}})

			require.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Equal(t, []string{expected}, resp.Header.Values("Cache-Control"), have)
		}

		require.Equal(t, http.StatusOK, h.get(t, "/a", http.Header{"Cookie": {"session=john-secret"}}).StatusCode)

		forwarded, _ := h.backend.request()
		assert.Empty(t, forwarded.Header.Values("Cookie"))

		require.NoError(t, example.Process.Kill())
		assert.Equal(t, http.StatusServiceUnavailable, h.get(t, "/", testCases[0].have).StatusCode)

		h = startExample(t, version, address, withoutErrors)
		assert.Equal(t, http.StatusUnauthorized, h.get(t, "/", testCases[0].have).StatusCode)

		_, hits := h.backend.request()
		assert.Zero(t, hits)
	})
}

func withoutErrors(t *testing.T, engine string) string {
	t.Helper()

	const option = "option set-on-error error\n"

	require.Contains(t, engine, option)

	return strings.Replace(engine, option, "", 1)
}

func startExample(t *testing.T, version, agent string, change func(*testing.T, string) string) *haproxy {
	t.Helper()

	name := "haproxy.cfg"
	if !atLeast(version, "3.4") {
		name = "haproxy-3.3.cfg"
	}

	config, err := os.ReadFile(filepath.Join("..", "examples", "auth", name))
	require.NoError(t, err)

	engine, err := os.ReadFile(filepath.Join("..", "examples", "auth", "spoe.cfg"))
	require.NoError(t, err)

	if change != nil {
		engine = []byte(change(t, string(engine)))
	}

	b := newBackend(t)
	port := freePort(t)

	mode := "mode spop"
	if !atLeast(version, "3.1") {
		mode = "mode tcp"
	}

	text := strings.NewReplacer(
		"mode spop\n", mode+"\n",
		"127.0.0.1:8080", fmt.Sprintf("127.0.0.1:%d", port),
		"127.0.0.1:3000", b.Listener.Addr().String(),
		"127.0.0.1:9000", agent,
		"defaults\n", "global\n    noreuseport\n\ndefaults\n",
	).Replace(string(config))

	dir := t.TempDir()
	require.NoError(t, os.Chmod(filepath.Dir(dir), 0o755))
	require.NoError(t, os.Chmod(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "haproxy.cfg"), []byte(text), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "spoe.cfg"), engine, 0o644))

	return runHAProxy(t, version, dir, port, b)
}
