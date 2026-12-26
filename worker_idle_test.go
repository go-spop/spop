// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/logtest"
	"github.com/go-spop/spop/internal/transport"
)

func TestWorkerIdleTimeout(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected []frame.Type
	}{
		{"ShouldWaitForHandler", nil, []frame.Type{frame.TypeAgentAck, frame.TypeAgentDisconnect}},
		{"ShouldWaitForHandlerInsideFrame", []byte{0x00, 0x00}, []frame.Type{frame.TypeAgentAck, frame.TypeAgentDisconnect}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				conn, server := net.Pipe()
				defer conn.Close()

				require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

				go serve(transport.NewConn(server), connConfig{
					Handler: func(ctx context.Context, _ *Request) error {
						select {
						case <-ctx.Done():
						case <-time.After(200 * time.Millisecond):
						}

						return nil
					},
					Logger:   slog.New(slog.DiscardHandler),
					timeouts: timeouts{Idle: 50 * time.Millisecond},
				})

				reader := bufio.NewReader(conn)

				hello := haproxyHello(t)

				_, err := hello.Encode(conn)
				require.NoError(t, err)
				readAgentFrame(t, reader)

				writeNotify(t, conn, 1, 1)

				if tc.have != nil {
					_, err = conn.Write(tc.have)
					require.NoError(t, err)
				}

				for _, expected := range tc.expected {
					require.Equal(t, expected, readAgentFrame(t, reader).frameType)
				}

				assertConnectionClosed(t, conn, reader)
			})
		})
	}
}

func TestWorkerAnswersNotifyReadAsTheTimeoutExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn, server := net.Pipe()
		defer conn.Close()

		require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

		serving := transport.NewConn(server)

		go serve(serving, connConfig{
			Handler: func(ctx context.Context, _ *Request) error {
				if err := serving.SetReadDeadline(time.Now()); err != nil {
					return err
				}

				select {
				case <-ctx.Done():
				case <-time.After(50 * time.Millisecond):
				}

				return nil
			},
			Logger: slog.New(slog.DiscardHandler),
		})

		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)

		_, err := hello.Encode(conn)
		require.NoError(t, err)
		readAgentFrame(t, reader)

		writeNotify(t, conn, 1, 1)

		require.Equal(t, frame.TypeAgentAck, readAgentFrame(t, reader).frameType)
		assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeTimeout)
		assertConnectionClosed(t, conn, reader)
	})
}

func TestWorkerTouchKeepsTheNewest(t *testing.T) {
	testCases := []struct {
		name     string
		have     time.Duration
		expected time.Duration
	}{
		{"ShouldReplaceOlder", time.Second, time.Minute},
		{"ShouldKeepNewer", time.Hour, time.Hour},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w := &worker{started: time.Now()}
				w.active.Store(int64(tc.have))

				time.Sleep(time.Minute)
				w.touch()

				assert.Equal(t, tc.expected, time.Duration(w.active.Load()))
			})
		})
	}
}

func TestWorkerDoesNotLogItsOwnClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn, server := net.Pipe()
		defer conn.Close()

		var log logtest.Recorder

		done := make(chan struct{})

		go func() {
			defer close(done)

			serving := transport.NewConn(server)
			serving.SetWriteTimeout(50 * time.Millisecond)

			serve(serving, connConfig{
				Handler: func(context.Context, *Request) error { return nil },
				Logger:  log.Logger(),
			})
		}()

		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)

		_, err := hello.Encode(conn)
		require.NoError(t, err)
		readAgentFrame(t, reader)

		writeNotify(t, conn, 1, 1)

		<-done

		lines := log.Lines()
		require.Len(t, lines, 2)
		assert.Contains(t, lines[0], "ack frame write failed")
		assert.Contains(t, lines[1], "AgentDisconnect")
	})
}
