// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorkerDrainFinishesInFlightWorkThenSaysGoodbye(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	client, conn, done := startWorkerDraining(t, func(_ context.Context, r *request.Request) error {
		close(entered)
		<-release
		r.Actions.SetVar(action.ScopeSession, "answer", "42")

		return nil
	})

	reader := completeDefaultHandshake(t, client)

	notify := frame.AcquireFrame()
	defer frame.ReleaseFrame(notify)

	notify.Type = frame.TypeNotify
	notify.StreamID = 7
	notify.FrameID = 9

	_, err := notify.Encode(client)
	require.NoError(t, err)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the handler never ran")
	}

	beginDrain(t, conn, done)
	close(release)

	actual := readAgentFrame(t, reader)

	require.Equal(t, frame.TypeAgentAck, actual.frameType)

	assert.Equal(t, uint64(7), actual.streamID)
	assert.Equal(t, uint64(9), actual.frameID)

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeNormal)

	_, err = reader.ReadByte()
	require.ErrorIs(t, err, io.EOF)
}

func TestWorkerDrainOnAQuietConnectionSaysGoodbye(t *testing.T) {
	client, conn, done := startWorkerDraining(t, func(context.Context, *request.Request) error { return nil })

	reader := completeDefaultHandshake(t, client)

	beginDrain(t, conn, done)

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeNormal)

	_, err := reader.ReadByte()
	require.ErrorIs(t, err, io.EOF)
}

func TestWorkerDrainDoesNotDispatchNewNotifies(t *testing.T) {
	dispatched := make(chan struct{}, 1)

	client, conn, done := startWorkerDraining(t, func(context.Context, *request.Request) error {
		dispatched <- struct{}{}

		return nil
	})

	reader := completeDefaultHandshake(t, client)

	beginDrain(t, conn, done)

	go func() {
		notify := frame.AcquireFrame()
		defer frame.ReleaseFrame(notify)

		notify.Type = frame.TypeNotify
		notify.StreamID = 1
		notify.FrameID = 1

		_, _ = notify.Encode(client)
	}()

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeNormal)

	select {
	case <-dispatched:
		require.FailNow(t, "a NOTIFY was dispatched after the drain began")
	default:
	}
}

func startWorkerDraining(t *testing.T, handler func(context.Context, *request.Request) error) (net.Conn, *transport.Conn, chan struct{}) {
	t.Helper()

	return startWorkerLimited(t, 0, handler)
}

func beginDrain(t *testing.T, conn *transport.Conn, done chan struct{}) {
	t.Helper()

	close(done)

	require.NoError(t, conn.SetReadDeadline(time.Now()))
}

func completeDefaultHandshake(t *testing.T, conn net.Conn) *bufio.Reader {
	t.Helper()

	reader := bufio.NewReader(conn)

	hello := haproxyHello(t)
	defer frame.ReleaseFrame(hello)

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

	return reader
}
