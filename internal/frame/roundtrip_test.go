// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFrameRoundTrip(t *testing.T) {
	testCases := []struct {
		name     string
		have     Type
		streamID uint64
		frameID  uint64
		payload  []byte
	}{
		{"ShouldReadHAProxyHello", TypeHAProxyHello, 0, 0, []byte("\x12supported-versions\x08\x032.0")},
		{"ShouldReadHAProxyDisconnect", TypeHAProxyDisconnect, 0, 0, []byte("\x0bstatus-code\x03\x00")},
		{"ShouldReadNotify", TypeNotify, 542, 1, []byte("\x05check\x00")},
		{"ShouldReadAgentHello", TypeAgentHello, 0, 0, []byte("\x07version\x08\x032.0")},
		{"ShouldReadAgentDisconnect", TypeAgentDisconnect, 0, 0, []byte("\x0bstatus-code\x03\x03")},
		{"ShouldReadAgentAck", TypeAgentAck, 7, 9, []byte("\x02\x02\x03\x05stale")},
		{"ShouldReadWithoutPayload", TypeAgentAck, 1<<64 - 1, 240, nil},
		{"ShouldNotDecodePayload", TypeAgentAck, 7, 9, []byte{0x7f, 0x02, 0x01}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFrame()
			f.Type = tc.have
			f.StreamID = tc.streamID
			f.FrameID = tc.frameID
			f.Payload = tc.payload

			var buf bytes.Buffer

			_, err := f.Encode(&buf)
			require.NoError(t, err)

			actual := NewFrame()

			require.NoError(t, actual.Read(&buf))
			assert.Equal(t, tc.have, actual.Type)
			assert.Equal(t, tc.streamID, actual.StreamID)
			assert.Equal(t, tc.frameID, actual.FrameID)
			assert.Equal(t, f.Len, actual.Len)
			assert.Equal(t, len(tc.payload), len(actual.Payload))
			assert.True(t, bytes.Equal(tc.payload, actual.Payload))
		})
	}
}
