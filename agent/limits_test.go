// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package agent

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/internal/frametest"
	"github.com/go-spop/spop/request"
)

func TestAgentMaxInFlightReachesTheWorker(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})

	a := New(blockingHandler(entered, release), WithLogger(slog.New(slog.DiscardHandler)), WithMaxInFlight(1))
	shutdownOnCleanup(t, a)

	addr, _ := serveOnAnEphemeralPort(t, a)

	conn, _ := dialAndHandshake(t, addr)

	sendNotify(t, conn)
	sendNotify(t, conn)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the first handler never ran")
	}

	select {
	case <-entered:
		require.FailNow(t, "a second handler ran with the in-flight limit set to 1")
	case <-time.After(300 * time.Millisecond):
	}

	close(release)
}

func TestAgentMaxConnectionsServesOneAtATime(t *testing.T) {
	a := New(noopHandler, WithLogger(slog.New(slog.DiscardHandler)), WithMaxConnections(1))
	shutdownOnCleanup(t, a)

	addr, _ := serveOnAnEphemeralPort(t, a)

	first, _ := dialAndHandshake(t, addr)

	secondConn, secondReader := dialAndSendHello(t, addr)

	assertNoReply(t, secondConn, secondReader)

	first.Close()

	require.Equal(t, frame.TypeAgentHello, readFrameType(t, secondReader))
}

func TestAgentShutdownWakesServeWaitingForAConnectionSlot(t *testing.T) {
	a := New(noopHandler, WithLogger(slog.New(slog.DiscardHandler)), WithMaxConnections(1))
	shutdownOnCleanup(t, a)

	addr, served := serveOnAnEphemeralPort(t, a)

	dialAndHandshake(t, addr)

	secondConn, secondReader := dialAndSendHello(t, addr)

	assertNoReply(t, secondConn, secondReader)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	require.NoError(t, a.Shutdown(ctx))

	select {
	case err := <-served:
		require.ErrorIs(t, err, ErrShutdown)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Serve never returned after the shutdown")
	}
}

func TestAgentMaxConnectionsZeroAcceptsWithoutLimit(t *testing.T) {
	a := New(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))
	shutdownOnCleanup(t, a)

	addr, _ := serveOnAnEphemeralPort(t, a)

	dialAndHandshake(t, addr)
	dialAndHandshake(t, addr)
}

func shutdownOnCleanup(t *testing.T, a *Agent) {
	t.Helper()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		assert.NoError(t, a.Shutdown(ctx))
	})
}

func blockingHandler(entered chan<- struct{}, release <-chan struct{}) func(context.Context, *request.Request) error {
	return func(context.Context, *request.Request) error {
		entered <- struct{}{}

		<-release

		return nil
	}
}

func dialAndSendHello(t *testing.T, addr string) (net.Conn, *bufio.Reader) {
	t.Helper()

	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)

	t.Cleanup(func() { conn.Close() })

	hello := frame.NewFrame()

	hello.Type = frame.TypeHAProxyHello
	frametest.Add(hello, "supported-versions", "2.0")
	frametest.Add(hello, "max-frame-size", uint32(16384))
	frametest.Add(hello, "capabilities", "pipelining")

	_, err = hello.Encode(conn)
	require.NoError(t, err)

	return conn, bufio.NewReader(conn)
}

func assertNoReply(t *testing.T, conn net.Conn, reader *bufio.Reader) {
	t.Helper()

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(300*time.Millisecond)))

	_, err := reader.ReadByte()
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
}
