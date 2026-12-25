// SPDX-FileCopyrightText: 2026 The go-spop Authors
//
// SPDX-License-Identifier: MIT

//go:build interop

package interop

import (
	"fmt"
	"io"
	"math"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/client"
	"github.com/go-spop/spop/message"
)

func TestPeers(t *testing.T) {
	values := map[string]any{
		"null": nil, "true": true, "false": false,
		"int32": int32(math.MaxInt32), "int32 negative": int32(-1), "uint32": uint32(math.MaxUint32),
		"int64": int64(math.MaxInt64), "int64 negative": int64(math.MinInt64), "uint64": uint64(math.MaxUint64),
		"ipv4": net.IPv4(192, 0, 2, 1).To4(), "ipv6": net.ParseIP("2001:db8::1"),
		"string": "é", "empty": "", "binary": []byte{0, 1}, "long": strings.Repeat("a", 5000),
	}

	testCases := []struct {
		name     string
		have     []client.Option
		refused  map[string][]client.Option
		expected map[string]any
		messages int
		stops    bool
	}{
		{
			name:     "negasus",
			expected: map[string]any{"ipv4": errAny, "ipv6": errAny},
			messages: 2,
			stops:    true,
		},
		{
			name: "criteo",
			have: []client.Option{client.WithCapabilities("pipelining"), client.WithEngineID("interop"), client.WithAnyInteger()},
			refused: map[string][]client.Option{
				"capabilities": {client.WithEngineID("interop"), client.WithAnyInteger()},
				"engine-id":    {client.WithCapabilities("pipelining"), client.WithAnyInteger()},
				"integer":      {client.WithCapabilities("pipelining"), client.WithEngineID("interop")},
			},
			expected: map[string]any{
				"null": errAny, "int32 negative": errAny, "uint64": errAny, "int64 negative": int64(0),
				"int32": int64(math.MaxInt32), "uint32": uint64(math.MaxUint32),
			},
			messages: 2,
			stops:    true,
		},
		{
			name: "dropmorepackets",
			expected: map[string]any{
				"int32": int64(math.MaxInt32), "int32 negative": int64(-1), "uint32": int64(math.MaxUint32), "uint64": int64(-1),
			},
			messages: 3,
		},
		{
			name:     "rust",
			messages: 1,
			stops:    true,
		},
	}

	directory := t.TempDir()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			address := startPeer(t, directory, tc.name)

			for name, options := range tc.refused {
				t.Run("ShouldNotStartWithout/"+name, func(t *testing.T) {
					c, _ := dialPeer(t, address, options...)
					assert.Error(t, c.Init())
				})
			}

			t.Run("ShouldAnswerHealthCheck", func(t *testing.T) {
				options := append([]client.Option{client.WithHealthcheck()}, tc.have...)
				c, conn := dialPeer(t, address, options...)
				require.NoError(t, c.Init())

				_, err := io.ReadAll(conn)
				assert.NoError(t, err)
			})

			for name, have := range values {
				t.Run("ShouldReturnValue/"+name, func(t *testing.T) {
					c, _ := dialPeer(t, address, tc.have...)
					require.NoError(t, c.Init())

					messages := message.NewMessages()
					messages.Add("echo").KV.Add("v", have)

					actions, err := c.Send(7, 3, messages)

					expected, differs := tc.expected[name]
					if !differs {
						expected = have
					}

					if expected == errAny {
						assert.Error(t, err)

						return
					}

					require.NoError(t, err)
					require.Len(t, actions, 1)
					assert.Equal(t, expected, actions[0].Value)
				})
			}

			t.Run("ShouldAnswerMessagesOfOneName", func(t *testing.T) {
				c, _ := dialPeer(t, address, tc.have...)
				require.NoError(t, c.Init())

				messages := message.NewMessages()
				messages.Add("echo").KV.Add("a", "1")
				messages.Add("echo").KV.Add("b", "2")

				actions, err := c.Send(1, 1, messages)
				require.NoError(t, err)
				assert.Len(t, actions, tc.messages)
			})

			t.Run("ShouldDisconnect", func(t *testing.T) {
				c, _ := dialPeer(t, address, tc.have...)
				require.NoError(t, c.Init())
				assert.Equal(t, tc.stops, c.Stop() == nil)
			})
		})
	}
}

func startPeer(t *testing.T, directory, name string) string {
	t.Helper()

	address := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	binary := filepath.Join(directory, "peers")
	arguments := []string{name, address}
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = "peers"

	if name == "rust" {
		if _, err := exec.LookPath("cargo"); err != nil {
			t.Skip("cargo is not installed")
		}

		binary = filepath.Join(directory, "debug", "peer")
		arguments = arguments[1:]
		build = exec.Command("cargo", "build", "--locked", "--target-dir", directory)
		build.Dir = filepath.Join("peers", "rust")
	}

	output, err := build.CombinedOutput()
	require.NoError(t, err, string(output))

	agent := exec.Command(binary, arguments...)
	require.NoError(t, agent.Start())
	t.Cleanup(func() {
		_ = agent.Process.Kill()
		_ = agent.Wait()
	})

	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", address)
		if err != nil {
			return false
		}

		return conn.Close() == nil
	}, 10*time.Second, 20*time.Millisecond)

	return address
}

func dialPeer(t *testing.T, address string, options ...client.Option) (client.Client, net.Conn) {
	t.Helper()

	conn, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(time.Second)))

	return client.NewClient(conn, options...), conn
}
