// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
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

func TestAgentShutdownDrainsAnInFlightHandler(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	a := NewAgent(func(context.Context, *Request) error {
		close(entered)
		<-release

		return nil
	}, WithLogger(slog.New(slog.DiscardHandler)))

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

	var cause error

	a := NewAgent(func(ctx context.Context, _ *Request) error {
		close(entered)
		<-ctx.Done()

		cause = context.Cause(ctx)

		close(cancelled)

		return nil
	}, WithLogger(slog.New(slog.DiscardHandler)))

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

	require.ErrorIs(t, cause, ErrShutdown)
}

func TestAgentShutdownDoesNotWaitForAHandlerThatIgnoresItsContext(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	t.Cleanup(func() { close(release) })

	a := NewAgent(func(context.Context, *Request) error {
		close(entered)
		<-release

		return nil
	}, WithLogger(slog.New(slog.DiscardHandler)))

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
	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

	require.NoError(t, a.Shutdown(context.Background()))

	client, server := net.Pipe()
	defer client.Close()

	served := false

	assert.False(t, a.track(transport.NewConn(server), func() { served = true }))
	assert.False(t, served)
}

func TestAgentShutdownWithClosedConnection(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer listener.Close()

	conn, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)

	var log logtest.Recorder

	a := NewAgent(noopHandler, WithLogger(log.Logger()))
	c := transport.NewConn(conn)

	require.True(t, a.track(c, func() { <-a.done }))
	require.NoError(t, conn.Close())

	require.NoError(t, a.Shutdown(t.Context()))
	assert.Empty(t, log.Lines())
}

func TestAgentShutdownWithNoConnections(t *testing.T) {
	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

	require.NoError(t, a.Shutdown(context.Background()))
}

func TestAgentShutdownIsIdempotent(t *testing.T) {
	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

	require.NoError(t, a.Shutdown(context.Background()))

	require.NoError(t, a.Shutdown(context.Background()))
}

func TestAgentShutdownTwice(t *testing.T) {
	testCases := []struct {
		name     string
		have     time.Duration
		expected error
	}{
		{"ShouldWaitForDrainInSecondCall", 5 * time.Second, nil},
		{"ShouldCloseConnectionsWhenSecondCallExpires", 50 * time.Millisecond, context.DeadlineExceeded},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			entered := make(chan struct{}, 1)
			release := make(chan struct{})

			a := NewAgent(func(ctx context.Context, _ *Request) error {
				entered <- struct{}{}

				select {
				case <-release:
				case <-ctx.Done():
				}

				return nil
			}, WithLogger(slog.New(slog.DiscardHandler)))

			addr, _ := serveOnAnEphemeralPort(t, a)

			conn, _ := dialAndHandshake(t, addr)
			sendNotify(t, conn)

			<-entered

			first := make(chan error, 1)
			go func() { first <- a.Shutdown(t.Context()) }()

			<-a.done

			ctx, cancel := context.WithTimeout(t.Context(), tc.have)
			defer cancel()

			second := make(chan error, 1)
			go func() { second <- a.Shutdown(ctx) }()

			if tc.expected == nil {
				select {
				case err := <-second:
					require.FailNow(t, "the second Shutdown did not wait for the drain", "it returned %v", err)
				case <-time.After(100 * time.Millisecond):
				}

				close(release)
			}

			assert.ErrorIs(t, <-second, tc.expected)
			assert.NoError(t, <-first)
		})
	}
}

func TestAgentShutdownTwiceWaitsForTheListener(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

		listener := &slowListener{closing: make(chan struct{}), release: make(chan struct{})}

		require.True(t, a.addListener(listener))

		first := make(chan error, 1)
		go func() { first <- a.Shutdown(t.Context()) }()

		<-listener.closing

		second := make(chan error, 1)
		go func() { second <- a.Shutdown(t.Context()) }()

		synctest.Wait()

		assert.Empty(t, second)

		close(listener.release)

		assert.NoError(t, <-first)
		assert.NoError(t, <-second)
	})
}

type slowListener struct {
	net.Listener

	closing chan struct{}
	release chan struct{}
}

func (l *slowListener) Close() error {
	close(l.closing)
	<-l.release

	return nil
}

func TestAgentServeAfterShutdown(t *testing.T) {
	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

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

	hello := frame.NewFrame()

	hello.Type = frame.TypeHAProxyHello
	addItem(hello, "supported-versions", "2.0")
	addItem(hello, "max-frame-size", uint32(16384))
	addItem(hello, "capabilities", "pipelining")

	_, err = hello.Encode(conn)
	require.NoError(t, err)

	reader := bufio.NewReader(conn)

	require.Equal(t, frame.TypeAgentHello, readFrameType(t, reader))

	return conn, reader
}

func sendNotify(t *testing.T, conn net.Conn) {
	t.Helper()

	notify := frame.NewFrame()

	notify.Type = frame.TypeNotify
	notify.StreamID = 1
	notify.FrameID = 1

	_, err := notify.Encode(conn)
	require.NoError(t, err)
}
