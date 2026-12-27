// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"cmp"
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/transport"
)

func TestWorkerCancelsHandlersWhenTheConnectionGoes(t *testing.T) {
	entered := make(chan struct{})
	stopped := make(chan struct{})

	conn := startWorkerWith(t, func(ctx context.Context, _ *Request) error {
		close(entered)
		<-ctx.Done()
		close(stopped)

		return nil
	})

	reader := bufio.NewReader(conn)

	hello := haproxyHello(t)

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

	notify := frame.NewFrame()

	notify.Type = frame.TypeNotify
	notify.StreamID = 1
	notify.FrameID = 1

	_, err = notify.Encode(conn)
	require.NoError(t, err)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the handler never ran")
	}

	require.NoError(t, conn.Close())

	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the handler was never cancelled")
	}
}

func TestWorkerCancelsHandlerWithACause(t *testing.T) {
	testCases := []struct {
		name     string
		timeout  time.Duration
		have     func(t *testing.T, conn net.Conn)
		expected error
		err      error
	}{
		{"ShouldCancelWhenPeerCloses", 0, func(t *testing.T, conn net.Conn) { require.NoError(t, conn.Close()) }, ErrConnectionClosed, context.Canceled},
		{"ShouldCancelWhenPeerDisconnects", 0, func(t *testing.T, conn net.Conn) {
			disconnect := frame.NewFrame()

			disconnect.Type = frame.TypeHAProxyDisconnect
			addItem(disconnect, "status-code", uint32(0))
			addItem(disconnect, "message", "normal")

			_, err := disconnect.Encode(conn)
			require.NoError(t, err)
		}, ErrConnectionClosed, context.Canceled},
		{"ShouldCancelWhenFrameIsInvalid", 0, func(t *testing.T, conn net.Conn) {
			_, err := conn.Write([]byte{0x00, 0x00, 0x00, 0x01, 0x7f})
			require.NoError(t, err)
		}, ErrConnectionClosed, context.Canceled},
		{"ShouldExpireAfterHandlerTimeout", 50 * time.Millisecond, func(*testing.T, net.Conn) {}, context.DeadlineExceeded, context.DeadlineExceeded},
		{"ShouldCancelBeforeHandlerTimeout", 50 * time.Millisecond, func(t *testing.T, conn net.Conn) { require.NoError(t, conn.Close()) }, ErrConnectionClosed, context.Canceled},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, server := net.Pipe()
				defer client.Close()

				entered := make(chan struct{})
				cause := make(chan error, 1)
				actual := make(chan error, 1)

				go serve(transport.NewConn(server), connConfig{
					Handler: func(ctx context.Context, _ *Request) error {
						close(entered)

						<-ctx.Done()

						cause <- context.Cause(ctx)

						actual <- ctx.Err()

						return ctx.Err()
					},
					Logger:   slog.New(slog.DiscardHandler),
					timeouts: timeouts{Handler: tc.timeout},
				})

				go func() { _, _ = io.Copy(io.Discard, client) }()

				hello := haproxyHello(t)

				_, err := hello.Encode(client)
				require.NoError(t, err)

				writeNotify(t, client, 1, 1)

				<-entered

				tc.have(t, client)

				assert.ErrorIs(t, <-cause, tc.expected)
				assert.ErrorIs(t, <-actual, tc.err)
			})
		})
	}
}

func TestWorkerHandlerTimeout(t *testing.T) {
	testCases := []struct {
		name     string
		timeout  time.Duration
		have     time.Duration
		late     bool
		expected []Action
	}{
		{"ShouldAnswerWithoutTimeout", 0, time.Hour, false, []Action{NewSetVar(ScopeTransaction, "allow", true)}},
		{"ShouldAnswerBeforeTimeout", 50 * time.Millisecond, 49 * time.Millisecond, false, []Action{NewSetVar(ScopeTransaction, "allow", true)}},
		{"ShouldFailRequestAfterTimeout", 50 * time.Millisecond, 51 * time.Millisecond, false, []Action{NewSetVar(ScopeTransaction, "error", int64(1))}},
		{"ShouldAnswerAfterTimeoutWithoutError", 50 * time.Millisecond, 51 * time.Millisecond, true, []Action{NewSetVar(ScopeTransaction, "allow", true)}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, server := net.Pipe()
				defer client.Close()

				go serve(transport.NewConn(server), connConfig{
					Handler: func(ctx context.Context, req *Request) error {
						select {
						case <-ctx.Done():
							if !tc.late {
								return ctx.Err()
							}
						case <-time.After(tc.have):
						}

						req.Actions.SetVar(ScopeTransaction, "allow", true)

						return nil
					},
					Logger:   slog.New(slog.DiscardHandler),
					timeouts: timeouts{Handler: tc.timeout},
				})

				reader := bufio.NewReader(client)

				hello := haproxyHello(t)

				_, err := hello.Encode(client)
				require.NoError(t, err)
				readAgentFrame(t, reader)

				start := time.Now()

				writeNotify(t, client, 1, 1)

				ack := frame.NewFrame()

				require.NoError(t, ack.Read(reader))

				actions, err := actionsOf(ack)
				require.NoError(t, err)

				assert.Equal(t, tc.expected, actions)
				assert.Equal(t, min(tc.have, cmp.Or(tc.timeout, tc.have)), time.Since(start))
			})
		})
	}
}
