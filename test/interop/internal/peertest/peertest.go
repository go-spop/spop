// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package peertest

import (
	"fmt"
	"io"
	"math"
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frametest"
	"github.com/go-spop/spop/spoptest"

	"github.com/go-spop/spop/test/interop/internal/porttest"
)

// Peer is an agent made with another library, and how it departs from what is expected of one.
type Peer struct {
	// Build compiles the agent, into Binary.
	Build  *exec.Cmd
	Binary string

	// Options are what the client needs to talk to the agent.
	Options []spoptest.Option

	// Refused has the handshakes that the agent doesn't accept, by what is missing in them.
	Refused map[string]Refusal

	// Values has what comes back for a value, by its name in Run, if that isn't the value itself. An error is what Send
	// returns in place of an answer.
	Values map[string]any

	// Messages is the answer to two messages of one name, with an argument each: see Both.
	Messages []spop.Action

	// Disconnect is what Disconnect of the client returns.
	Disconnect error
}

// Refusal is a handshake that fails, with the error that the client returns.
type Refusal struct {
	Options []spoptest.Option
	Err     error
}

// Both is the answer to the two messages of Peer.Messages when the agent sees all of both.
func Both() []spop.Action {
	return []spop.Action{
		spop.NewSetVar(spop.ScopeTransaction, "a", "1"),
		spop.NewSetVar(spop.ScopeTransaction, "b", "2"),
	}
}

// Run builds and starts the agent, and tests its handshake, health check, answers and disconnect.
func Run(t *testing.T, peer Peer) {
	t.Helper()

	values := map[string]any{
		"null": nil, "true": true, "false": false,
		"int32": int32(math.MaxInt32), "int32 negative": int32(-1), "uint32": uint32(math.MaxUint32),
		"int64": int64(math.MaxInt64), "int64 negative": int64(math.MinInt64), "uint64": uint64(math.MaxUint64),
		"ipv4": netip.MustParseAddr("192.0.2.1"), "ipv6": netip.MustParseAddr("2001:db8::1"),
		"string": "é", "empty": "", "binary": []byte{0, 1}, "long": strings.Repeat("a", 5000),
	}

	address := start(t, peer)

	for name, refused := range peer.Refused {
		t.Run("ShouldNotStartWithout/"+name, func(t *testing.T) {
			c, _ := dial(t, address, refused.Options...)
			assert.ErrorIs(t, c.Hello(t.Context()), refused.Err)
		})
	}

	t.Run("ShouldAnswerHealthCheck", func(t *testing.T) {
		options := append([]spoptest.Option{spoptest.WithHealthcheck()}, peer.Options...)
		_, conn := dial(t, address)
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
			c, _ := dial(t, address, peer.Options...)
			require.NoError(t, c.Hello(t.Context()))

			var messages spop.Messages

			messages.Add("echo").Args.Add("v", frametest.Value(have))

			actions, err := c.Send(t.Context(), 7, 3, messages)

			expected, differs := peer.Values[name]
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
		c, _ := dial(t, address, peer.Options...)
		require.NoError(t, c.Hello(t.Context()))

		var messages spop.Messages

		messages.Add("echo").Args.Add("a", "1")
		messages.Add("echo").Args.Add("b", "2")

		actions, err := c.Send(t.Context(), 1, 1, messages)
		require.NoError(t, err)
		assert.Equal(t, peer.Messages, actions)
	})

	t.Run("ShouldDisconnect", func(t *testing.T) {
		c, _ := dial(t, address, peer.Options...)
		require.NoError(t, c.Hello(t.Context()))
		assert.ErrorIs(t, c.Disconnect(t.Context()), peer.Disconnect)
	})
}

func start(t *testing.T, peer Peer) string {
	t.Helper()

	output, err := peer.Build.CombinedOutput()
	require.NoError(t, err, string(output))

	address := fmt.Sprintf("127.0.0.1:%d", porttest.Free(t))
	agent := exec.Command(peer.Binary, address) //nolint:gosec
	require.NoError(t, agent.Start())
	t.Cleanup(func() {
		_ = agent.Process.Kill()
		_ = agent.Wait()
	})

	porttest.Wait(t, address, 10*time.Second)

	return address
}

func dial(t *testing.T, address string, options ...spoptest.Option) (*spoptest.Client, net.Conn) {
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
