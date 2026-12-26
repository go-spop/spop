// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"log/slog"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/varint"
)

func TestAgentDisconnectsWithTheStatusOfTheError(t *testing.T) {
	notify := func(payload []byte) []byte {
		f := frame.NewFrame()

		f.Type = frame.TypeNotify
		f.StreamID = 1
		f.FrameID = 1
		f.Payload = payload

		buf, err := f.AppendBinary(nil)
		require.NoError(t, err)

		return buf
	}

	argument := func(typedData ...byte) []byte {
		return append([]byte{0x01, 'm', 0x01, 0x01, 'a'}, typedData...)
	}

	testCases := []struct {
		name     string
		have     []byte
		expected uint32
		message  string
	}{
		{"ShouldReportIOErrorForLengthCutShort", []byte{0x00, 0x00}, expectedStatusCodeIOError, "I/O error"},
		{"ShouldReportIOErrorForFrameCutShort", []byte{0x00, 0x00, 0x00, 0x0a, 0x03, 0x00}, expectedStatusCodeIOError, "I/O error"},
		{"ShouldReportIOErrorForNotifyCutShort", notify(argument(0x08, 0x02, 'a', 'b'))[:12], expectedStatusCodeIOError, "I/O error"},
		{"ShouldReportInvalidForUnknownType", []byte{0x00, 0x00, 0x00, 0x07, 0x7f}, expectedStatusCodeInvalidFrame, "invalid frame received"},
		{"ShouldReportInvalidForTypeOfAgent", []byte{0x00, 0x00, 0x00, 0x07, 0x67}, expectedStatusCodeInvalidFrame, "invalid frame received"},
		{"ShouldReportInvalidForLength", []byte{0x00, 0x00, 0x00, 0x02, 0x03}, expectedStatusCodeInvalidFrame, "invalid frame received"},
		{"ShouldReportInvalidForPayloadCutShort", notify(argument(0x08, 0x02, 'a')), expectedStatusCodeInvalidFrame, "invalid frame received"},
		{"ShouldReportInvalidForInt32AboveItsBits", notify(varint.AppendUvarint(argument(0x02), 1<<32)), expectedStatusCodeInvalidFrame, "invalid frame received"},
		{"ShouldReportInvalidForUint32AboveItsBits", notify(varint.AppendUvarint(argument(0x03), 1<<32)), expectedStatusCodeInvalidFrame, "invalid frame received"},
		{"ShouldReportTooBig", []byte{0x00, 0x00, 0x40, 0x01, 0x03}, expectedStatusCodeFrameTooBig, "frame is too big: 16385 exceeds the 16384 byte maximum"},
	}

	// Section 3.5: the status code says which error it is.
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))
			shutdownOnCleanup(t, a)

			addr, _ := serveOnAnEphemeralPort(t, a)

			conn, reader := dialAndHandshake(t, addr)

			_, err := conn.Write(tc.have)
			require.NoError(t, err)

			tcp, ok := conn.(*net.TCPConn)
			require.True(t, ok)
			require.NoError(t, tcp.CloseWrite())

			actual := readAgentFrame(t, reader)

			assertAgentDisconnect(t, actual, tc.expected)

			message, _ := actual.kv.Get("message")
			assert.Equal(t, tc.message, message.Any())
		})
	}
}
