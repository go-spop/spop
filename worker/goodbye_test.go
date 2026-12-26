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

		ack := frame.AcquireFrame()
		defer frame.ReleaseFrame(ack)

		ack.Type = frame.TypeAgentAck
		ack.StreamID = 7
		ack.FrameID = 9

		require.ErrorIs(t, w.writeFrame(ack), errAfterDisconnect)

		assertNoFrame(t, client, reader)
	})
}

func TestWorkerWritesAnAckBeforeTheAgentDisconnect(t *testing.T) {
	client, w := newObservedWorker(t)
	reader := bufio.NewReader(client)

	ack := frame.AcquireFrame()
	defer frame.ReleaseFrame(ack)

	ack.Type = frame.TypeAgentAck
	ack.StreamID = 7
	ack.FrameID = 9

	written := make(chan error, 1)
	go func() { written <- w.writeFrame(ack) }()

	actual := readAgentFrame(t, reader)
	require.Equal(t, frame.TypeAgentAck, actual.frameType)

	assert.Equal(t, uint64(7), actual.streamID)
	assert.Equal(t, uint64(9), actual.frameID)

	require.NoError(t, <-written)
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
		handler: func(context.Context, *request.Request) {},
		logger:  logger.NewNop(),
		ctx:     ctx,
		cancel:  cancel,
	}
}
