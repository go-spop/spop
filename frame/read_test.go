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

	"github.com/go-spop/spop/message"
)

func TestFrameRead(t *testing.T) {
	actual := NewFrame()

	require.NoError(t, actual.Read(bytes.NewBuffer(testFrame)))
	assert.Equal(t, uint64(1), actual.FrameID)
	assert.Equal(t, uint64(542), actual.StreamID)
	assert.Equal(t, TypeNotify, actual.Type)

	messages := message.NewMessages()
	defer messages.Reset()

	require.NoError(t, messages.UnmarshalBinary(actual.Payload))
	require.Equal(t, 1, messages.Len())

	m, err := messages.GetByIndex(0)
	require.NoError(t, err)

	host, ok := m.KV.Get("host")
	assert.True(t, ok)
	assert.Equal(t, "domain.example.com", host)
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
