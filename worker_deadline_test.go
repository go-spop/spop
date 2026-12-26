// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/transport"
)

func TestWorkerHandshakeTimeoutDisconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := startWorkerTimeouts(t, timeouts{Handshake: 50 * time.Millisecond})
		reader := bufio.NewReader(conn)

		assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeTimeout)

		_, err := reader.ReadByte()
		require.ErrorIs(t, err, io.EOF)
	})
}

func TestWorkerTimeoutClosesConnectionWithoutDeadlines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, server := net.Pipe()
		defer client.Close()

		require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))

		go serve(transport.NewConn(noReadDeadline{server}), connConfig{
			Handler:  func(context.Context, *Request) error { return nil },
			Logger:   slog.New(slog.DiscardHandler),
			timeouts: timeouts{Handshake: 50 * time.Millisecond},
		})

		start := time.Now()

		_, err := bufio.NewReader(client).ReadByte()
		require.ErrorIs(t, err, io.EOF)
		assert.Equal(t, 50*time.Millisecond, time.Since(start))
	})
}

func TestWorkerHandshakeTimeoutCoversTheAgentHello(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := startWorkerTimeouts(t, timeouts{Handshake: 50 * time.Millisecond})
		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)

		_, err := hello.Encode(conn)
		require.NoError(t, err)

		time.Sleep(100 * time.Millisecond)

		require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)
		assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeTimeout)

		_, err = reader.ReadByte()
		require.ErrorIs(t, err, io.EOF)
	})
}

func TestWorkerIdleTimeoutDisconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := startWorkerTimeouts(t, timeouts{Idle: 50 * time.Millisecond})
		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)

		_, err := hello.Encode(conn)
		require.NoError(t, err)

		require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

		assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeTimeout)

		_, err = reader.ReadByte()
		require.ErrorIs(t, err, io.EOF)
	})
}

func TestWorkerIdleTimeoutStartsOverWithActivity(t *testing.T) {
	testCases := []struct {
		name     string
		have     []time.Duration
		expected time.Duration
	}{
		{"ShouldExpireAfterHandshake", nil, 50 * time.Millisecond},
		{"ShouldStartOverAfterRequest", []time.Duration{30 * time.Millisecond}, 80 * time.Millisecond},
		{"ShouldStartOverJustBeforeExpiry", []time.Duration{49 * time.Millisecond}, 99 * time.Millisecond},
		{"ShouldStartOverAfterEachRequest", []time.Duration{30 * time.Millisecond, 40 * time.Millisecond}, 120 * time.Millisecond},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				conn := startWorkerTimeouts(t, timeouts{Idle: 50 * time.Millisecond})
				reader := bufio.NewReader(conn)

				hello := haproxyHello(t)

				_, err := hello.Encode(conn)
				require.NoError(t, err)

				require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

				start := time.Now()

				for i, wait := range tc.have {
					time.Sleep(wait)
					writeNotify(t, conn, uint64(i+1), 1)

					require.Equal(t, frame.TypeAgentAck, readAgentFrame(t, reader).frameType)
				}

				assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeTimeout)
				assert.Equal(t, tc.expected, time.Since(start))
			})
		})
	}
}

func TestWorkerHandshakeThatLosesToItsTimeoutDisconnects(t *testing.T) {
	client, w := newObservedWorker(t)
	reader := bufio.NewReader(client)

	w.handshakeExpired()

	dispatched := make(chan error, 1)

	go func() {
		done, err := w.dispatch(haproxyHello(t))

		assert.True(t, done)

		dispatched <- err
	}()

	assert.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)
	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeTimeout)

	require.ErrorIs(t, <-dispatched, os.ErrDeadlineExceeded)
}

func TestWorkerHandshakeTimeoutDoesNotOutliveTheHandshake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := startWorkerTimeouts(t, timeouts{Handshake: 50 * time.Millisecond})
		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)

		_, err := hello.Encode(conn)
		require.NoError(t, err)

		require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

		assertStaysOpen(t, conn, reader)
	})
}

func TestWorkerZeroIdleTimeoutNeverFires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := startWorkerTimeouts(t, timeouts{})
		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)

		_, err := hello.Encode(conn)
		require.NoError(t, err)

		require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

		assertStaysOpen(t, conn, reader)
	})
}

type noReadDeadline struct{ net.Conn }

func (noReadDeadline) SetReadDeadline(time.Time) error { return os.ErrNoDeadline }

func startWorkerTimeouts(t *testing.T, timeouts timeouts) net.Conn {
	t.Helper()

	client, server := net.Pipe()

	go serve(transport.NewConn(server), connConfig{
		Handler:  func(context.Context, *Request) error { return nil },
		Logger:   slog.New(slog.DiscardHandler),
		timeouts: timeouts,
	})

	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))

	t.Cleanup(func() { client.Close() })

	return client
}

func assertStaysOpen(t *testing.T, conn net.Conn, reader *bufio.Reader) {
	t.Helper()

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(300*time.Millisecond)))

	_, err := reader.ReadByte()

	require.NotErrorIs(t, err, io.EOF, "the connection was closed when no timeout should have fired")
	require.Error(t, err, "a frame arrived when no timeout should have fired")
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
}
