// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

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

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/logtest"
)

func TestAgentMaxInFlightReachesTheWorker(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})

	a := NewAgent(blockingHandler(entered, release), WithLogger(slog.New(slog.DiscardHandler)), WithMaxInFlight(1))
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

func TestAgentMaxFrameSizeReachesTheWorker(t *testing.T) {
	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)), WithMaxFrameSize(4096))
	shutdownOnCleanup(t, a)

	addr, _ := serveOnAnEphemeralPort(t, a)

	_, reader := dialAndSendHello(t, addr)

	actual := readAgentFrame(t, reader)

	require.Equal(t, frame.TypeAgentHello, actual.frameType)

	size, ok := actual.kv.Get("max-frame-size")
	assert.True(t, ok)
	assert.Equal(t, uint32(4096), size.Any())
}

func TestAgentMaxConnectionsServesOneAtATime(t *testing.T) {
	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)), WithMaxConnections(1))
	shutdownOnCleanup(t, a)

	addr, _ := serveOnAnEphemeralPort(t, a)

	first, _ := dialAndHandshake(t, addr)

	secondConn, secondReader := dialAndSendHello(t, addr)

	assertNoReply(t, secondConn, secondReader)

	first.Close()

	require.Equal(t, frame.TypeAgentHello, readFrameType(t, secondReader))
}

func TestAgentMaxConnectionsIsSharedBetweenListeners(t *testing.T) {
	testCases := []struct {
		name   string
		first  int
		second int
	}{
		{"ShouldServeNextOnSameListener", 0, 0},
		{"ShouldServeNextOnOtherListener", 0, 1},
		{"ShouldServeNextOnFirstListener", 1, 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)), WithMaxConnections(1))
			shutdownOnCleanup(t, a)

			addrs := make([]string, 2)

			for i := range addrs {
				addrs[i], _ = serveOnAnEphemeralPort(t, a)
			}

			first, _ := dialAndHandshake(t, addrs[tc.first])

			secondConn, secondReader := dialAndSendHello(t, addrs[tc.second])

			assertNoReply(t, secondConn, secondReader)

			first.Close()

			require.Equal(t, frame.TypeAgentHello, readFrameType(t, secondReader))
		})
	}
}

func TestAgentShutdownWakesServeWaitingForAConnectionSlot(t *testing.T) {
	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)), WithMaxConnections(1))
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

func TestAgentDoesNotLogAPeerThatLeavesBetweenFrames(t *testing.T) {
	testCases := []struct {
		name string
		have int
	}{
		{"ShouldNotLogClose", -1},
		{"ShouldNotLogReset", 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var log logtest.Recorder

			a := NewAgent(noopHandler, WithLogger(log.Logger()))

			addr, _ := serveOnAnEphemeralPort(t, a)

			conn, _ := dialAndHandshake(t, addr)

			tcp, ok := conn.(*net.TCPConn)
			require.True(t, ok)
			require.NoError(t, tcp.SetLinger(tc.have))
			require.NoError(t, tcp.Close())

			assert.Eventually(t, func() bool {
				a.mu.Lock()
				defer a.mu.Unlock()

				return len(a.conns) == 0
			}, 5*time.Second, 5*time.Millisecond)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			require.NoError(t, a.Shutdown(ctx))
			assert.Empty(t, log.Lines())
		})
	}
}

func TestAgentMaxConnectionsZeroAcceptsWithoutLimit(t *testing.T) {
	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))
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

func blockingHandler(entered chan<- struct{}, release <-chan struct{}) func(context.Context, *Request) error {
	return func(context.Context, *Request) error {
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
	addItem(hello, "supported-versions", "2.0")
	addItem(hello, "max-frame-size", uint32(16384))
	addItem(hello, "capabilities", "pipelining")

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
