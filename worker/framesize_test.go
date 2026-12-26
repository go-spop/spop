// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/request"
)

func TestWorkerRejectsInboundFrameAboveNegotiatedSize(t *testing.T) {
	conn := startWorker(t)
	reader := completeHandshake(t, conn)

	_, err := conn.Write([]byte{0x00, 0x00, 0x01, 0x2c, 0x02})
	require.NoError(t, err)

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeFrameTooBig)
}

func TestWorkerAcceptsInboundFrameWithinNegotiatedSize(t *testing.T) {
	conn := startWorker(t)
	reader := completeHandshake(t, conn)

	disconnect := frame.AcquireFrame()
	defer frame.ReleaseFrame(disconnect)

	disconnect.Type = frame.TypeHAProxyDisconnect
	disconnect.KV.Add("status-code", uint32(0))
	disconnect.KV.Add("message", "goodbye")

	_, err := disconnect.Encode(conn)
	require.NoError(t, err)

	actual := readAgentFrame(t, reader)
	require.Equal(t, frame.TypeAgentDisconnect, actual.frameType)

	code, _ := actual.kv.Get("status-code")
	assert.Equal(t, uint32(0), code)
}

func TestWorkerReportsOversizedAck(t *testing.T) {
	handler := func(_ context.Context, r *request.Request) {
		r.Actions.SetVar(action.ScopeSession, "big", strings.Repeat("x", negotiatedSize*2))
	}

	conn := startWorkerWith(t, handler)
	reader := completeHandshake(t, conn)

	notify := frame.AcquireFrame()
	defer frame.ReleaseFrame(notify)

	notify.Type = frame.TypeNotify
	notify.StreamID = 1
	notify.FrameID = 1

	_, err := notify.Encode(conn)
	require.NoError(t, err)

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeFrameTooBig)

	_, err = reader.ReadByte()
	require.ErrorIs(t, err, io.EOF)
}

func TestWorkerWritesAckWithinNegotiatedSize(t *testing.T) {
	handler := func(_ context.Context, r *request.Request) {
		r.Actions.SetVar(action.ScopeSession, "small", "ok")
	}

	conn := startWorkerWith(t, handler)
	reader := completeHandshake(t, conn)

	notify := frame.AcquireFrame()
	defer frame.ReleaseFrame(notify)

	notify.Type = frame.TypeNotify
	notify.StreamID = 1
	notify.FrameID = 1

	_, err := notify.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentAck, readAgentFrame(t, reader).frameType)
}

func completeHandshake(t *testing.T, conn net.Conn) *bufio.Reader {
	t.Helper()

	reader := bufio.NewReader(conn)

	hello := helloWith(t,
		kvItem{"supported-versions", "2.0"},
		kvItem{"max-frame-size", uint32(negotiatedSize)},
		kvItem{"capabilities", ""},
	)
	defer frame.ReleaseFrame(hello)

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

	return reader
}
