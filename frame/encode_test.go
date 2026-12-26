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
	f.Payload = payloadOf(t, items("key1", "val1", "key2", "val2"))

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

func BenchmarkFrameEncode(b *testing.B) {
	b.ReportAllocs()

	payload, err := items("key1", "val1", "key2", "val2").AppendBinary(nil)
	require.NoError(b, err)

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
