// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package agent

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/logger"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestAgentShutdownDrainsAnInFlightHandler(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	a := New(func(context.Context, *request.Request) error {
		close(entered)
		<-release

		return nil
	}, logger.NewNop())

	addr, served := serveOnAnEphemeralPort(t, a)

	conn, reader := dialAndHandshake(t, addr)
	sendNotify(t, conn)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the handler never ran")
	}

	shutdown := make(chan error, 1)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		shutdown <- a.Shutdown(ctx)
	}()

	select {
	case err := <-served:
		require.ErrorIs(t, err, ErrShutdown)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Serve never returned")
	}

	close(release)

	require.Equal(t, frame.TypeAgentAck, readFrameType(t, reader))

	require.Equal(t, frame.TypeAgentDisconnect, readFrameType(t, reader))

	_, err := reader.ReadByte()
	require.ErrorIs(t, err, io.EOF)

	select {
	case err := <-shutdown:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Shutdown never returned")
	}
}

func TestAgentShutdownCancelsHandlersWhenTheGracePeriodExpires(t *testing.T) {
	entered := make(chan struct{})
	cancelled := make(chan struct{})

	a := New(func(ctx context.Context, _ *request.Request) error {
		close(entered)
		<-ctx.Done()
		close(cancelled)

		return nil
	}, logger.NewNop())

	addr, _ := serveOnAnEphemeralPort(t, a)

	conn, _ := dialAndHandshake(t, addr)
	sendNotify(t, conn)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the handler never ran")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	require.ErrorIs(t, a.Shutdown(ctx), context.DeadlineExceeded)

	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the handler was never cancelled")
	}
}

func TestAgentShutdownDoesNotWaitForAHandlerThatIgnoresItsContext(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	t.Cleanup(func() { close(release) })

	a := New(func(context.Context, *request.Request) error {
		close(entered)
		<-release

		return nil
	}, logger.NewNop())

	addr, _ := serveOnAnEphemeralPort(t, a)

	conn, _ := dialAndHandshake(t, addr)
	sendNotify(t, conn)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the handler never ran")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	require.ErrorIs(t, a.Shutdown(ctx), context.DeadlineExceeded)
}

func TestAgentTrackRefusesOnceDraining(t *testing.T) {
	a := New(noopHandler, logger.NewNop())

	require.NoError(t, a.Shutdown(context.Background()))

	client, server := net.Pipe()
	defer client.Close()

	assert.False(t, a.track(transport.NewConn(server)))
}

func TestAgentShutdownWithClosedConnection(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer listener.Close()

	conn, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)

	log := &recordingLogger{}
	a := New(noopHandler, log)
	c := transport.NewConn(conn)

	require.True(t, a.track(c))
	require.NoError(t, conn.Close())

	// Shutdown closes done while it lists the connections, and forget waits for that
	// list to be made. So the closed connection is always in it.
	go func() {
		<-a.done
		a.forget(c)
	}()

	require.NoError(t, a.Shutdown(t.Context()))
	assert.Empty(t, log.all())
}

func TestAgentShutdownWithNoConnections(t *testing.T) {
	a := New(noopHandler, logger.NewNop())

	require.NoError(t, a.Shutdown(context.Background()))
}

func TestAgentShutdownIsIdempotent(t *testing.T) {
	a := New(noopHandler, logger.NewNop())

	require.NoError(t, a.Shutdown(context.Background()))

	require.NoError(t, a.Shutdown(context.Background()))
}

func TestAgentServeAfterShutdown(t *testing.T) {
	a := New(noopHandler, logger.NewNop())

	require.NoError(t, a.Shutdown(context.Background()))

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer l.Close()

	require.ErrorIs(t, a.Serve(l), ErrShutdown)
}

func readFrameType(t *testing.T, r io.Reader) frame.Type {
	t.Helper()

	var length [4]byte

	_, err := io.ReadFull(r, length[:])
	require.NoError(t, err)

	body := make([]byte, binary.BigEndian.Uint32(length[:]))
	_, err = io.ReadFull(r, body)
	require.NoError(t, err)

	return frame.Type(body[0])
}

func serveOnAnEphemeralPort(t *testing.T, a *Agent) (string, <-chan error) {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	served := make(chan error, 1)
	go func() { served <- a.Serve(l) }()

	return l.Addr().String(), served
}

func dialAndHandshake(t *testing.T, addr string) (net.Conn, *bufio.Reader) {
	t.Helper()

	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)

	t.Cleanup(func() { conn.Close() })

	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	hello := frame.AcquireFrame()
	defer frame.ReleaseFrame(hello)

	hello.Type = frame.TypeHAProxyHello
	hello.KV.Add("supported-versions", "2.0")
	hello.KV.Add("max-frame-size", uint32(16384))
	hello.KV.Add("capabilities", "pipelining")

	_, err = hello.Encode(conn)
	require.NoError(t, err)

	reader := bufio.NewReader(conn)

	require.Equal(t, frame.TypeAgentHello, readFrameType(t, reader))

	return conn, reader
}

func sendNotify(t *testing.T, conn net.Conn) {
	t.Helper()

	notify := frame.AcquireFrame()
	defer frame.ReleaseFrame(notify)

	notify.Type = frame.TypeNotify
	notify.StreamID = 1
	notify.FrameID = 1

	_, err := notify.Encode(conn)
	require.NoError(t, err)
}

type recordingLogger struct {
	mu    sync.Mutex
	lines []string
}

func (l *recordingLogger) Errorf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *recordingLogger) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]string(nil), l.lines...)
}
