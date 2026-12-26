// SPDX-FileCopyrightText: 2019 Andrew Privalov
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

func TestFrameRead(t *testing.T) {
	actual := NewFrame()

	require.NoError(t, actual.Read(bytes.NewBuffer(testFrame)))
	assert.Equal(t, uint64(1), actual.FrameID)
	assert.Equal(t, uint64(542), actual.StreamID)
	assert.Equal(t, TypeNotify, actual.Type)

	assert.Equal(t, testFrame[12:], actual.Payload)
	assert.Equal(t, len(testFrame)-4, int(actual.Len))
}

func TestFrameReadUsesItsBufferAgain(t *testing.T) {
	first := NewFrame()
	first.Type = TypeAgentAck
	first.Payload = []byte{0x02, 0x02, 0x03, 0x05, 's', 't', 'a', 'l', 'e'}

	second := NewFrame()
	second.Type = TypeAgentAck
	second.StreamID = 7
	second.Payload = []byte{0x02, 0x02, 0x03, 0x01, 'a'}

	var buf bytes.Buffer

	_, err := first.Encode(&buf)
	require.NoError(t, err)

	_, err = second.Encode(&buf)
	require.NoError(t, err)

	actual := NewFrame()

	require.NoError(t, actual.Read(&buf))
	assert.Equal(t, first.Payload, actual.Payload)

	kept := actual.Payload

	require.NoError(t, actual.Read(&buf))
	assert.Equal(t, uint64(7), actual.StreamID)
	assert.Equal(t, second.Payload, actual.Payload)
	assert.Equal(t, second.Payload, kept[:len(second.Payload)])
}

func BenchmarkFrameRead(b *testing.B) {
	b.ReportAllocs()

	reader := bytes.NewReader(nil)

	f := NewFrame()

	for b.Loop() {
		reader.Reset(testFrame)

		_ = f.Read(reader)
	}
}
