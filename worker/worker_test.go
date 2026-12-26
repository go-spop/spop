// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/client"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		clientConn, server := net.Pipe()
		spoe := client.NewClient(clientConn)
		m := MockedHandler{
			handleFunc: func(context.Context, *request.Request) error { return nil },
			finishFunc: func() {},
		}

		go func() {
			Handle(transport.NewConn(server), Config{
				Handler: m.Handle,
				Logger:  slog.New(slog.DiscardHandler),
			})
			m.Finish()
		}()

		require.NoError(t, spoe.Init())

		require.NoError(t, spoe.Notify())

		require.NoError(t, spoe.Stop())

		<-time.After(time.Millisecond * 100)
		clientConn.Close()
	})
}

func TestWorkerConcurrent(t *testing.T) {
	clientConn, server := net.Pipe()
	clientConn2, server2 := net.Pipe()
	spoe := client.NewClient(clientConn)
	spoe2 := client.NewClient(clientConn2)
	m := MockedHandler{
		handleFunc: func(context.Context, *request.Request) error { return nil },
		finishFunc: func() {},
	}

	go func() {
		Handle(transport.NewConn(server), Config{
			Handler: m.Handle,
			Logger:  slog.New(slog.DiscardHandler),
		})
	}()
	go func() {
		Handle(transport.NewConn(server2), Config{
			Handler: m.Handle,
			Logger:  slog.New(slog.DiscardHandler),
		})
	}()

	stop := make(chan struct{})

	var wg sync.WaitGroup

	loop := func(s client.Client) {
		defer wg.Done()

		if !assert.NoError(t, s.Init()) {
			return
		}

		for {
			select {
			case <-stop:
				assert.NoError(t, s.Stop())

				return
			default:
			}

			if !assert.NoError(t, s.Notify()) {
				return
			}
		}
	}

	wg.Add(2)

	go loop(spoe)
	go loop(spoe2)

	<-time.After(200 * time.Millisecond)
	close(stop)
	wg.Wait()
}

func BenchmarkWorker(b *testing.B) {
	clientConn, server := net.Pipe()
	spoe := client.NewClient(clientConn)
	m := MockedHandler{
		handleFunc: func(context.Context, *request.Request) error { return nil },
		finishFunc: func() {},
	}

	go func() {
		Handle(transport.NewConn(server), Config{
			Handler: m.Handle,
			Logger:  slog.New(slog.DiscardHandler),
		})
		m.Finish()
	}()

	require.NoError(b, spoe.Init())

	for b.Loop() {
		if err := spoe.Notify(); err != nil {
			require.NoError(b, err)
		}
	}

	require.NoError(b, spoe.Stop())

	<-time.After(time.Millisecond * 100)
	clientConn.Close()
}

type MockedHandler struct {
	handleFunc func(ctx context.Context, r *request.Request) error
	finishFunc func()
}

func (h *MockedHandler) Handle(ctx context.Context, r *request.Request) error {
	return h.handleFunc(ctx, r)
}

func (h *MockedHandler) Finish() {
	h.finishFunc()
}
