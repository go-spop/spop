// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"io"
	"net"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/logger"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorkerHandshakeTimeoutDisconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := startWorkerTimeouts(t, Timeouts{Handshake: 50 * time.Millisecond})
		reader := bufio.NewReader(conn)

		assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeTimeout)

		_, err := reader.ReadByte()
		require.ErrorIs(t, err, io.EOF)
	})
}

func TestWorkerIdleTimeoutDisconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := startWorkerTimeouts(t, Timeouts{Idle: 50 * time.Millisecond})
		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)
		defer frame.ReleaseFrame(hello)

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
		conn := startWorkerTimeouts(t, Timeouts{Handshake: 50 * time.Millisecond})
		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)
		defer frame.ReleaseFrame(hello)

		_, err := hello.Encode(conn)
		require.NoError(t, err)

		require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

		assertStaysOpen(t, conn, reader)
	})
}

func TestWorkerZeroIdleTimeoutNeverFires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := startWorkerTimeouts(t, Timeouts{})
		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)
		defer frame.ReleaseFrame(hello)

		_, err := hello.Encode(conn)
		require.NoError(t, err)

		require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

		assertStaysOpen(t, conn, reader)
	})
}

func startWorkerTimeouts(t *testing.T, timeouts Timeouts) net.Conn {
	t.Helper()

	client, server := net.Pipe()

	go Handle(transport.NewConn(server), Config{
		Handler:  func(context.Context, *request.Request) error { return nil },
		Logger:   logger.NewNop(),
		Timeouts: timeouts,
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
