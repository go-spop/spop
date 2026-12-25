// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/logger"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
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
		require.ErrorIs(t, w.sendAck(notifyFrame(t), action.Actions{action.NewSetVar(action.ScopeTransaction, "url", struct{}{})}), errAfterDisconnect)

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

func notifyFrame(t *testing.T) *frame.Frame {
	t.Helper()

	f := frame.AcquireFrame()

	t.Cleanup(func() { frame.ReleaseFrame(f) })

	f.StreamID = 7
	f.FrameID = 9

	return f
}

func newObservedWorker(t *testing.T) (net.Conn, *worker) {
	t.Helper()

	client, server := net.Pipe()

	t.Cleanup(func() { client.Close() })

	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	conn := transport.NewConn(server)
	conn.SetWriteTimeout(2 * time.Second)

	return client, &worker{
		conn:    conn,
		handler: func(context.Context, *request.Request) error { return nil },
		logger:  logger.NewNop(),
		ctx:     ctx,
		cancel:  cancel,
	}
}
