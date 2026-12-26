// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFrameWrite(t *testing.T) {
	f := NewFrame()
	f.Type = TypeAgentDisconnect
	f.FrameID = 123
	f.StreamID = 456
	f.Payload = []byte("\x04key1\x08\x04val1\x04key2\x08\x04val2")

	buf := &bytes.Buffer{}

	n, err := f.Encode(buf)
	require.NoError(t, err)

	actual := buf.Bytes()
	require.GreaterOrEqual(t, len(actual), 34)

	assert.Equal(t, n-4, int(binary.BigEndian.Uint32(actual[0:4])))
	assert.Equal(t, "key1", string(actual[13:17]))
	assert.Equal(t, "val1", string(actual[19:23]))
	assert.Equal(t, "key2", string(actual[24:28]))
	assert.Equal(t, "val2", string(actual[30:34]))
}

func TestAppendHeader(t *testing.T) {
	testCases := []struct {
		name     string
		prefix   []byte
		have     Frame
		expected []byte
	}{
		{
			"ShouldAppendHello",
			nil,
			Frame{Type: TypeAgentHello, Payload: []byte{0x01, 'a', 0x00}},
			[]byte{0, 0, 0, 10, 0x65, 0, 0, 0, 1, 0, 0, 0x01, 'a', 0x00},
		},
		{
			"ShouldAppendAckWithIdentifiers",
			nil,
			Frame{Type: TypeAgentAck, StreamID: 240, FrameID: 3},
			[]byte{0, 0, 0, 8, 0x67, 0, 0, 0, 1, 0xF0, 0x00, 0x03},
		},
		{
			"ShouldKeepWhatIsInBuffer",
			[]byte{0xAA},
			Frame{Type: TypeAgentDisconnect},
			[]byte{0xAA, 0, 0, 0, 7, 0x66, 0, 0, 0, 1, 0, 0},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := AppendHeader(tc.prefix, tc.have.Type, tc.have.StreamID, tc.have.FrameID)
			actual = append(actual, tc.have.Payload...)

			length := SetLength(actual[len(tc.prefix):])

			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, Length(actual[len(tc.prefix):]), length)

			f := NewFrame()
			f.Type = tc.have.Type
			f.StreamID = tc.have.StreamID
			f.FrameID = tc.have.FrameID
			f.Payload = tc.have.Payload

			expected, err := f.AppendBinary(tc.prefix)
			require.NoError(t, err)
			assert.Equal(t, expected, actual)
			assert.Equal(t, f.Len, length)
		})
	}
}

func BenchmarkFrameEncode(b *testing.B) {
	b.ReportAllocs()

	payload := []byte("\x04key1\x08\x04val1\x04key2\x08\x04val2")

	var buf []byte

	for b.Loop() {
		f := NewFrame()
		f.Type = TypeAgentDisconnect
		f.FrameID = 123
		f.StreamID = 456
		f.Payload = payload

		buf, _ = f.AppendBinary(buf[:0])
	}
}
