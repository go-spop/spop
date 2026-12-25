// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/logger"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorkerClosesWhenAnAckCannotBeEncoded(t *testing.T) {
	conn := startWorkerWith(t, func(_ context.Context, r *request.Request) {
		r.Actions = append(r.Actions, action.NewSetVar(action.ScopeSession, "answer", struct{}{}))
	})

	reader := bufio.NewReader(conn)

	hello := haproxyHello(t)
	defer frame.ReleaseFrame(hello)

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

	writeNotify(t, conn, 1, 1)

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeUnknown)
	assertConnectionClosed(t, conn, reader)
}

func TestWorkerClosesWhenAnAckWriteFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, server := net.Pipe()

		t.Cleanup(func() { client.Close() })

		conn := transport.NewConn(server)
		conn.SetWriteTimeout(50 * time.Millisecond)

		go Handle(conn, Config{
			Handler: func(_ context.Context, r *request.Request) {
				r.Actions.SetVar(action.ScopeSession, "answer", "42")
			},
			Logger: logger.NewNop(),
		})

		require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))

		reader := bufio.NewReader(client)

		hello := haproxyHello(t)
		defer frame.ReleaseFrame(hello)

		_, err := hello.Encode(client)
		require.NoError(t, err)

		require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

		writeNotify(t, client, 1, 1)

		waitUntilClosed(t, conn)
	})
}

func waitUntilClosed(t *testing.T, conn *transport.Conn) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)

	for time.Now().Before(deadline) {
		if conn.IsClosed() {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	require.FailNow(t, "expected the worker to close the connection after the ACK write failed")
}

func assertConnectionClosed(t *testing.T, conn net.Conn, reader *bufio.Reader) {
	t.Helper()

	err := conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if errors.Is(err, io.ErrClosedPipe) {
		return
	}

	require.NoError(t, err)

	for {
		_, err := reader.ReadByte()
		if err == nil {
			continue
		}

		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) {
			return
		}

		require.FailNow(t, "expected the worker to close the connection", "actual error: %v", err)
	}
}
