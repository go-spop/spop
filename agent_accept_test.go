// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentServeBacksOffOnATemporaryAcceptError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &fakeListener{accept: func(int64) (net.Conn, error) { return nil, transientAcceptError() }}

		a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

		served := make(chan error, 1)
		go func() { served <- a.Serve(l) }()

		time.Sleep(250 * time.Millisecond)

		require.NoError(t, a.Shutdown(context.Background()))

		select {
		case err := <-served:
			require.Error(t, err)
		case <-time.After(5 * time.Second):
			require.FailNow(t, "Serve never returned")
		}

		assert.Equal(t, int64(6), l.calls.Load(), "the accept loop is not backing off")
	})
}

func TestAgentServeKeepsAcceptingBetweenTemporaryErrors(t *testing.T) {
	accepted := make(chan struct{}, 2)

	l := &fakeListener{}
	l.accept = func(calls int64) (net.Conn, error) {
		switch calls {
		case 1, 3:
			return nil, transientAcceptError()

		case 2, 4:
			client, server := net.Pipe()

			client.Close()

			accepted <- struct{}{}

			return server, nil
		}

		return nil, net.ErrClosed
	}

	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

	served := make(chan error, 1)
	go func() { served <- a.Serve(l) }()

	for i := range 2 {
		select {
		case <-accepted:
		case <-time.After(5 * time.Second):
			require.FailNow(t, "accept never succeeded", "accept %d", i+1)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	require.NoError(t, a.Shutdown(ctx))

	select {
	case err := <-served:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Serve never returned")
	}
}

func TestAgentServeReleasesTheConnectionSlotOnAnAcceptError(t *testing.T) {
	retried := make(chan struct{}, 1)
	l := &fakeListener{accept: func(calls int64) (net.Conn, error) {
		if calls == 2 {
			select {
			case retried <- struct{}{}:
			default:
			}
		}

		return nil, transientAcceptError()
	}}

	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)), WithMaxConnections(1))

	served := make(chan error, 1)
	go func() { served <- a.Serve(l) }()

	select {
	case <-retried:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Accept was never retried; the slot was not released on error")
	}

	require.NoError(t, a.Shutdown(context.Background()))

	select {
	case err := <-served:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Serve never returned")
	}
}

func TestAgentServeReturnsAPermanentAcceptError(t *testing.T) {
	expected := errors.New("listener is broken")

	l := &fakeListener{accept: func(int64) (net.Conn, error) { return nil, expected }}

	a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

	require.ErrorIs(t, a.Serve(l), expected)
}

func TestAgentShutdownInterruptsAnAcceptBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &fakeListener{accept: func(int64) (net.Conn, error) { return nil, transientAcceptError() }}

		a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

		served := make(chan error, 1)
		go func() { served <- a.Serve(l) }()

		time.Sleep(300 * time.Millisecond)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		require.NoError(t, a.Shutdown(ctx))

		select {
		case err := <-served:
			require.ErrorIs(t, err, ErrShutdown)
		case <-time.After(5 * time.Second):
			require.FailNow(t, "Serve did not return; the backoff outlasted the drain")
		}
	})
}

func transientAcceptError() error {
	return &net.OpError{Op: "accept", Net: "tcp", Err: syscall.EMFILE}
}

type fakeListener struct {
	mu     sync.Mutex
	accept func(calls int64) (net.Conn, error)

	calls  atomic.Int64
	closed atomic.Bool
}

func (l *fakeListener) Accept() (net.Conn, error) {
	n := l.calls.Add(1)

	if l.closed.Load() {
		return nil, net.ErrClosed
	}

	l.mu.Lock()
	fn := l.accept
	l.mu.Unlock()

	return fn(n)
}

func (l *fakeListener) Close() error {
	l.closed.Store(true)
	return nil
}

func (l *fakeListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0}
}
