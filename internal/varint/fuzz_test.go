// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package varint

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func FuzzUvarint(f *testing.F) {
	f.Add([]byte{0xEF})
	f.Add([]byte{0xF0, 0x00})
	f.Add([]byte{0xF1, 0x80, 0x00})
	f.Add([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x01})

	f.Fuzz(func(t *testing.T, data []byte) {
		value, n := Uvarint(data)
		if n < 0 {
			return
		}

		require.Positive(t, n)
		require.LessOrEqual(t, n, min(len(data), MaxLen))

		assert.Equal(t, data[:n], AppendUvarint(nil, value))
	})
}

func FuzzAppendUvarint(f *testing.F) {
	f.Add(uint64(0))
	f.Add(uint64(239))
	f.Add(uint64(240))
	f.Add(uint64(1<<64 - 1))

	f.Fuzz(func(t *testing.T, have uint64) {
		buf := AppendUvarint(nil, have)
		require.NotEmpty(t, buf)
		require.LessOrEqual(t, len(buf), MaxLen)

		actual, read := Uvarint(buf)
		assert.Equal(t, len(buf), read)
		assert.Equal(t, have, actual)
	})
}
