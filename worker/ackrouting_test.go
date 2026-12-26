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

	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/request"
)

func TestWorkerAckAlwaysReturnsOnItsOwnConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler := func(_ context.Context, r *request.Request) error {
			r.Actions.SetVar(action.ScopeSession, "answer", "42")

			return nil
		}

		first := startWorkerWith(t, handler)
		second := startWorkerWith(t, handler)

		handshakeAnnouncingAsync(t, first, "engine-1")
		secondReader := handshakeAnnouncingAsync(t, second, "engine-1")

		answerOneNotify(t, second, secondReader, 99, 99)

		notify := frame.AcquireFrame()
		defer frame.ReleaseFrame(notify)

		notify.Type = frame.TypeNotify
		notify.StreamID = 7
		notify.FrameID = 9

		_, err := notify.Encode(first)
		require.NoError(t, err)

		require.NoError(t, first.Close())

		assertNoFrame(t, second, secondReader)
	})
}

func assertNoFrame(t *testing.T, conn net.Conn, reader *bufio.Reader) {
	t.Helper()

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(200*time.Millisecond)))

	_, err := reader.ReadByte()
	require.Error(t, err)

	var netErr net.Error

	require.ErrorAs(t, err, &netErr)
	require.True(t, netErr.Timeout(), "expected a read timeout, actual %v", err)
}

func answerOneNotify(t *testing.T, conn net.Conn, reader *bufio.Reader, streamID, frameID uint64) {
	t.Helper()

	notify := frame.AcquireFrame()
	defer frame.ReleaseFrame(notify)

	notify.Type = frame.TypeNotify
	notify.StreamID = streamID
	notify.FrameID = frameID

	_, err := notify.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentAck, readAgentFrame(t, reader).frameType)
}

func handshakeAnnouncingAsync(t *testing.T, conn net.Conn, engineID string) *bufio.Reader {
	t.Helper()

	reader := bufio.NewReader(conn)

	hello := helloWith(t,
		kvItem{"supported-versions", "2.0"},
		kvItem{"max-frame-size", uint32(16384)},
		kvItem{"capabilities", "pipelining,async"},
		kvItem{"engine-id", engineID},
	)
	defer frame.ReleaseFrame(hello)

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

	return reader
}
