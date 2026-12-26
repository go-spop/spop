// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/logger"
	"github.com/go-spop/spop/payload/kv"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
	"github.com/go-spop/spop/varint"
)

func TestWorkerAgentDisconnectOnFrameBeforeHandshake(t *testing.T) {
	testCases := []struct {
		name string
		have frame.Type
	}{
		{"ShouldRefuseNotify", frame.TypeNotify},
		{"ShouldRefuseDisconnect", frame.TypeHAProxyDisconnect},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn := startWorker(t)

			f := frame.AcquireFrame()
			defer frame.ReleaseFrame(f)

			f.Type = tc.have

			_, err := f.Encode(conn)
			require.NoError(t, err)

			assertAgentDisconnect(t, readAgentFrame(t, bufio.NewReader(conn)), expectedStatusCodeInvalidFrame)
		})
	}
}

func TestWorkerAgentDisconnectOnUnreadableFrame(t *testing.T) {
	conn := startWorker(t)

	_, err := conn.Write([]byte{0x00, 0x00, 0x00, 0x01, 0x01})
	require.NoError(t, err)

	assertAgentDisconnect(t, readAgentFrame(t, bufio.NewReader(conn)), expectedStatusCodeInvalidFrame)
}

func TestWorkerHealthcheckClosesWithoutDisconnect(t *testing.T) {
	conn := startWorker(t)
	reader := bufio.NewReader(conn)

	hello := haproxyHello(t)
	defer frame.ReleaseFrame(hello)

	hello.KV.Add("healthcheck", true)

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

	_, err = reader.ReadByte()
	require.ErrorIs(t, err, io.EOF)
}

func TestWorkerAgentDisconnectOnDuplicateHello(t *testing.T) {
	conn := startWorker(t)
	reader := bufio.NewReader(conn)

	first := haproxyHello(t)
	defer frame.ReleaseFrame(first)

	_, err := first.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

	second := haproxyHello(t)
	defer frame.ReleaseFrame(second)

	_, err = second.Encode(conn)
	require.NoError(t, err)

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeInvalidFrame)
}

type agentFrame struct {
	frameType frame.Type
	streamID  uint64
	frameID   uint64
	kv        *kv.KV
}

func readAgentFrame(t *testing.T, r io.Reader) agentFrame {
	t.Helper()

	var length [4]byte

	_, err := io.ReadFull(r, length[:])
	require.NoError(t, err)

	body := make([]byte, binary.BigEndian.Uint32(length[:]))
	_, err = io.ReadFull(r, body)
	require.NoError(t, err)

	actual := agentFrame{frameType: frame.Type(body[0]), kv: kv.NewKV()}

	body = body[5:]

	var n int

	actual.streamID, n = varint.Uvarint(body)
	require.GreaterOrEqual(t, n, 0, "the reply carried a truncated STREAM-ID")

	body = body[n:]

	actual.frameID, n = varint.Uvarint(body)
	require.GreaterOrEqual(t, n, 0, "the reply carried a truncated FRAME-ID")

	body = body[n:]

	require.NoError(t, actual.kv.Unmarshal(body))

	return actual
}

func haproxyHello(t *testing.T) *frame.Frame {
	t.Helper()

	f := frame.AcquireFrame()
	f.Type = frame.TypeHAProxyHello
	f.KV.Add("supported-versions", "2.0")
	f.KV.Add("max-frame-size", uint32(16384))
	f.KV.Add("capabilities", "pipelining")

	return f
}

func startWorker(t *testing.T) net.Conn {
	t.Helper()

	return startWorkerWith(t, func(context.Context, *request.Request) error { return nil })
}

func startWorkerWith(t *testing.T, handler func(context.Context, *request.Request) error) net.Conn {
	t.Helper()

	client, server := net.Pipe()

	go Handle(transport.NewConn(server), Config{
		Handler: handler,
		Logger:  logger.NewNop(),
	})

	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))

	t.Cleanup(func() { client.Close() })

	return client
}

func assertAgentDisconnect(t *testing.T, actual agentFrame, expected uint32) {
	t.Helper()

	require.Equal(t, frame.TypeAgentDisconnect, actual.frameType)

	code, ok := actual.kv.Get("status-code")
	assert.True(t, ok, "the AGENT-DISCONNECT carried no status-code")
	assert.Equal(t, expected, code)

	_, ok = actual.kv.Get("message")
	assert.True(t, ok, "the AGENT-DISCONNECT carried no message")

	assert.Equal(t, uint64(0), actual.streamID)
	assert.Equal(t, uint64(0), actual.frameID)
}
