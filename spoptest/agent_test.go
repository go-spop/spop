// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop"
)

func TestClientWithAgent(t *testing.T) {
	c := NewClient(connect(t, noop))

	require.NoError(t, c.Hello(t.Context()))
	require.NoError(t, c.Notify(t.Context()))
	require.NoError(t, c.Disconnect(t.Context()))
}

func TestClientWithAgentConcurrent(t *testing.T) {
	stop := make(chan struct{})

	var wg sync.WaitGroup

	loop := func(c *Client) {
		defer wg.Done()

		if !assert.NoError(t, c.Hello(t.Context())) {
			return
		}

		for {
			select {
			case <-stop:
				assert.NoError(t, c.Disconnect(t.Context()))

				return
			default:
			}

			if !assert.NoError(t, c.Notify(t.Context())) {
				return
			}
		}
	}

	wg.Add(2)

	go loop(NewClient(connect(t, noop)))
	go loop(NewClient(connect(t, noop)))

	<-time.After(200 * time.Millisecond)
	close(stop)
	wg.Wait()
}

func TestClientWithAgentKeepsRequests(t *testing.T) {
	testCases := []struct {
		name     string
		have     []string
		expected []string
	}{
		{"ShouldKeepOneRequest", []string{"first"}, []string{"first"}},
		{"ShouldKeepEarlierRequestsUnchanged", []string{"first", "second", "third"}, []string{"first", "second", "third"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var kept []*spop.Request

			c := NewClient(connect(t, func(_ context.Context, req *spop.Request) error {
				kept = append(kept, req)

				return nil
			}))

			require.NoError(t, c.Hello(t.Context()))

			for i, have := range tc.have {
				var messages spop.Messages

				messages.Add("check").Args.Add("value", have)

				_, err := c.Send(t.Context(), uint64(i+1), 1, messages)
				require.NoError(t, err)
			}

			require.NoError(t, c.Disconnect(t.Context()))

			actual := make([]string, 0, len(kept))

			for i, req := range kept {
				assert.Equal(t, uint64(i+1), req.StreamID)

				m, ok := req.Messages.Get("check")
				require.True(t, ok)

				value, err := m.Args.GetAs[string]("value")
				require.NoError(t, err)

				actual = append(actual, value)
			}

			assert.Equal(t, tc.expected, actual)
		})
	}
}

func BenchmarkClientWithAgent(b *testing.B) {
	c := NewClient(connect(b, noop))

	require.NoError(b, c.Hello(b.Context()))

	for b.Loop() {
		if err := c.Notify(b.Context()); err != nil {
			require.NoError(b, err)
		}
	}

	require.NoError(b, c.Disconnect(b.Context()))
}

func noop(context.Context, *spop.Request) error { return nil }

func connect(t testing.TB, handler spop.Handler) net.Conn {
	t.Helper()

	conn, server := net.Pipe()

	listener := &pipeListener{conns: make(chan net.Conn, 1), closed: make(chan struct{})}
	listener.conns <- server

	a := spop.NewAgent(handler, spop.WithLogger(slog.New(slog.DiscardHandler)))

	go func() { _ = a.Serve(listener) }()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		_ = a.Shutdown(ctx)
		_ = conn.Close()
	})

	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	return conn
}

type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })

	return nil
}

func (l *pipeListener) Addr() net.Addr {
	return &net.UnixAddr{Name: "pipe", Net: "pipe"}
}
