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
