// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/transport"
	"github.com/go-spop/spop/internal/varint"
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

			f := frame.NewFrame()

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

	addItem(hello, "healthcheck", true)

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

	_, err := first.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

	second := haproxyHello(t)

	_, err = second.Encode(conn)
	require.NoError(t, err)

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeInvalidFrame)
}

type agentFrame struct {
	frameType frame.Type
	streamID  uint64
	frameID   uint64
	kv        *KV
}

func readAgentFrame(t *testing.T, r io.Reader) agentFrame {
	t.Helper()

	var length [4]byte

	_, err := io.ReadFull(r, length[:])
	require.NoError(t, err)

	body := make([]byte, binary.BigEndian.Uint32(length[:]))
	_, err = io.ReadFull(r, body)
	require.NoError(t, err)

	actual := agentFrame{frameType: frame.Type(body[0]), kv: NewKV()}

	body = body[5:]

	var n int

	actual.streamID, n = varint.Uvarint(body)
	require.GreaterOrEqual(t, n, 0, "the reply carried a truncated STREAM-ID")

	body = body[n:]

	actual.frameID, n = varint.Uvarint(body)
	require.GreaterOrEqual(t, n, 0, "the reply carried a truncated FRAME-ID")

	body = body[n:]

	require.NoError(t, actual.kv.UnmarshalBinary(body))

	return actual
}

func haproxyHello(t *testing.T) *frame.Frame {
	t.Helper()

	f := frame.NewFrame()
	f.Type = frame.TypeHAProxyHello
	addItem(f, "supported-versions", "2.0")
	addItem(f, "max-frame-size", uint32(16384))
	addItem(f, "capabilities", "pipelining")

	return f
}

func startWorker(t *testing.T) net.Conn {
	t.Helper()

	return startWorkerWith(t, func(context.Context, *Request) error { return nil })
}

func startWorkerWith(t *testing.T, handler func(context.Context, *Request) error) net.Conn {
	t.Helper()

	client, server := net.Pipe()

	go serve(transport.NewConn(server), connConfig{
		Handler: handler,
		Logger:  slog.New(slog.DiscardHandler),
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
	assert.Equal(t, expected, code.Any())

	_, ok = actual.kv.Get("message")
	assert.True(t, ok, "the AGENT-DISCONNECT carried no message")

	assert.Equal(t, uint64(0), actual.streamID)
	assert.Equal(t, uint64(0), actual.frameID)
}
