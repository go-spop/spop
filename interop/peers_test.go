// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

//go:build interop

package interop

import (
	"fmt"
	"io"
	"math"
	"net"
	"net/netip"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frametest"
	"github.com/go-spop/spop/spoptest"
)

func TestPeers(t *testing.T) {
	values := map[string]any{
		"null": nil, "true": true, "false": false,
		"int32": int32(math.MaxInt32), "int32 negative": int32(-1), "uint32": uint32(math.MaxUint32),
		"int64": int64(math.MaxInt64), "int64 negative": int64(math.MinInt64), "uint64": uint64(math.MaxUint64),
		"ipv4": netip.MustParseAddr("192.0.2.1"), "ipv6": netip.MustParseAddr("2001:db8::1"),
		"string": "é", "empty": "", "binary": []byte{0, 1}, "long": strings.Repeat("a", 5000),
	}

	// An error in place of a value is the one that Send returns: errNoAnswer if the
	// agent leaves the request without an answer, which is all that the client sees of
	// it. Any other error is a failure of the test, as is another kind than expected.
	type refusal struct {
		options []spoptest.Option
		err     error
	}

	both := []spop.Action{
		spop.NewSetVar(spop.ScopeTransaction, "a", "1"),
		spop.NewSetVar(spop.ScopeTransaction, "b", "2"),
	}

	testCases := []struct {
		name       string
		have       []spoptest.Option
		refused    map[string]refusal
		expected   map[string]any
		messages   []spop.Action
		disconnect error
	}{
		{
			name:     "negasus",
			expected: map[string]any{"ipv4": errNoAnswer, "ipv6": errNoAnswer},
			messages: both,
		},
		{
			name: "criteo",
			have: []spoptest.Option{spoptest.WithCapabilities("pipelining"), spoptest.WithEngineID("interop"), spoptest.WithAnyInteger()},
			refused: map[string]refusal{
				"capabilities": {[]spoptest.Option{spoptest.WithEngineID("interop"), spoptest.WithAnyInteger()}, io.EOF},
				"engine-id":    {[]spoptest.Option{spoptest.WithCapabilities("pipelining"), spoptest.WithAnyInteger()}, io.EOF},
				"integer":      {[]spoptest.Option{spoptest.WithCapabilities("pipelining"), spoptest.WithEngineID("interop")}, spoptest.ErrMaxFrameSize},
			},
			expected: map[string]any{
				"null": errNoAnswer, "int32 negative": spop.ErrMalformedAction, "uint64": spop.ErrMalformedAction, "int64 negative": int64(0),
				"int32": int64(math.MaxInt32), "uint32": uint64(math.MaxUint32),
			},
			messages: both,
		},
		{
			name: "dropmorepackets",
			expected: map[string]any{
				"int32": int64(math.MaxInt32), "int32 negative": int64(-1), "uint32": int64(math.MaxUint32), "uint64": int64(-1),
			},
			// The library reads on after the last argument of a message, and takes the
			// name of the next message for one more.
			messages:   []spop.Action{both[0], spop.NewSetVar(spop.ScopeTransaction, "echo", false), both[1]},
			disconnect: errNoAnswer,
		},
		{
			name: "rust",
			// The agent uses get_message, which returns only the first with a name.
			messages: both[:1],
		},
	}

	directory := t.TempDir()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			address := startPeer(t, directory, tc.name)

			for name, refused := range tc.refused {
				t.Run("ShouldNotStartWithout/"+name, func(t *testing.T) {
					c, _ := dialPeer(t, address, refused.options...)
					assert.ErrorIs(t, c.Hello(t.Context()), refused.err)
				})
			}

			t.Run("ShouldAnswerHealthCheck", func(t *testing.T) {
				options := append([]spoptest.Option{spoptest.WithHealthcheck()}, tc.have...)
				_, conn := dialPeer(t, address)
				reader, writer := io.Pipe()
				ended := make(chan error, 1)

				go func() {
					buf := make([]byte, 4096)

					for {
						n, err := conn.Read(buf)
						_, _ = writer.Write(buf[:n])

						if err != nil {
							ended <- err

							return
						}
					}
				}()

				c := spoptest.NewClient(&readerConn{Conn: conn, reader: reader}, options...)
				require.NoError(t, c.Hello(t.Context()))
				require.NoError(t, reader.Close())

				assert.Equal(t, io.EOF, <-ended)
			})

			for name, have := range values {
				t.Run("ShouldReturnValue/"+name, func(t *testing.T) {
					c, _ := dialPeer(t, address, tc.have...)
					require.NoError(t, c.Hello(t.Context()))

					var messages spop.Messages

					messages.Add("echo").Args.Add("v", frametest.Value(have))

					actions, err := c.Send(t.Context(), 7, 3, messages)

					expected, differs := tc.expected[name]
					if !differs {
						expected = have
					}

					if expected, failed := expected.(error); failed {
						assert.ErrorIs(t, err, expected)

						return
					}

					require.NoError(t, err)
					assert.Equal(t, []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "v", frametest.Value(expected))}, actions)
				})
			}

			t.Run("ShouldAnswerMessagesOfOneName", func(t *testing.T) {
				c, _ := dialPeer(t, address, tc.have...)
				require.NoError(t, c.Hello(t.Context()))

				var messages spop.Messages

				messages.Add("echo").Args.Add("a", "1")
				messages.Add("echo").Args.Add("b", "2")

				actions, err := c.Send(t.Context(), 1, 1, messages)
				require.NoError(t, err)
				assert.Equal(t, tc.messages, actions)
			})

			t.Run("ShouldDisconnect", func(t *testing.T) {
				c, _ := dialPeer(t, address, tc.have...)
				require.NoError(t, c.Hello(t.Context()))
				assert.ErrorIs(t, c.Disconnect(t.Context()), tc.disconnect)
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

func dialPeer(t *testing.T, address string, options ...spoptest.Option) (*spoptest.Client, net.Conn) {
	t.Helper()

	conn, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(time.Second)))

	return spoptest.NewClient(conn, options...), conn
}

type readerConn struct {
	net.Conn

	reader io.Reader
}

func (c *readerConn) Read(buf []byte) (int, error) {
	return c.reader.Read(buf)
}
