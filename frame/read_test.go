// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"io"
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

	messages := *actual.Messages
	require.Len(t, messages, 1)

	host, ok := messages[0].KV.Get("host")
	assert.True(t, ok)
	assert.Equal(t, "domain.example.com", host)
}

func BenchmarkFrameRead(b *testing.B) {
	readers := make([]io.Reader, b.N)

	for idx := range readers {
		readers[idx] = bytes.NewBuffer(testFrame)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		f := NewFrame()
		_ = f.Read(readers[i])
	}
}
