// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/transport"
)

func TestWorkerWritesNothingAfterTheAgentDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, w := newObservedWorker(t)
		reader := bufio.NewReader(client)

		sent := make(chan struct{})
		go func() {
			defer close(sent)

			w.disconnect(statusCodeNormal, "connection closed by server")
		}()

		assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeNormal)
		<-sent

		require.ErrorIs(t, w.sendAck(notifyFrame(t), nil), errAfterDisconnect)
		require.ErrorIs(t, w.sendAck(notifyFrame(t), Actions{{Type: 0x7f, Scope: ScopeTransaction, Name: "url"}}), errAfterDisconnect)

		assertNoFrame(t, client, reader)
	})
}

func TestWorkerWritesAnAckBeforeTheAgentDisconnect(t *testing.T) {
	client, w := newObservedWorker(t)
	reader := bufio.NewReader(client)

	written := make(chan error, 1)
	have := notifyFrame(t)

	go func() { written <- w.sendAck(have, nil) }()

	actual := readAgentFrame(t, reader)
	require.Equal(t, frame.TypeAgentAck, actual.frameType)

	assert.Equal(t, uint64(7), actual.streamID)
	assert.Equal(t, uint64(9), actual.frameID)

	require.NoError(t, <-written)
}

func notifyFrame(t *testing.T) notify {
	t.Helper()

	return notify{streamID: 7, frameID: 9}
}

func newObservedWorker(t *testing.T) (net.Conn, *worker) {
	t.Helper()

	client, server := net.Pipe()

	t.Cleanup(func() { client.Close() })

	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))

	ctx, cancel := context.WithCancelCause(context.Background())

	t.Cleanup(func() { cancel(nil) })

	conn := transport.NewConn(server)
	conn.SetWriteTimeout(2 * time.Second)

	w := &worker{
		conn:    conn,
		handler: func(context.Context, *Request) error { return nil },
		logger:  slog.New(slog.DiscardHandler),
		ctx:     ctx,
		cancel:  cancel,
	}

	w.out = newWriter(w.conn, w.writeFailed)

	t.Cleanup(w.flush)

	return client, w
}
