// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func FuzzKVUnmarshal(f *testing.F) {
	f.Add([]byte{0x03, 'B', 'a', 'r', 0x09, 0x03, 0x10, 0x20, 0x30, 0x04, 'V', 'a', 'l', 's', 0x08, 0x03, 'B', 'a', 'z'})
	f.Add([]byte{0x00, 0x00})
	f.Add([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x01, 'a'})

	f.Fuzz(func(t *testing.T, data []byte) {
		have := NewKV()
		if have.UnmarshalBinary(data) != nil {
			return
		}

		encoded, err := have.AppendBinary(nil)
		require.NoError(t, err)

		again := NewKV()
		require.NoError(t, again.UnmarshalBinary(encoded))
		require.Len(t, again.Data(), len(have.Data()))

		actual, err := again.AppendBinary(nil)
		require.NoError(t, err)
		assert.Equal(t, encoded, actual)
	})
}

func FuzzKVUnmarshalNB(f *testing.F) {
	f.Add([]byte{0x03, 'B', 'a', 'r', 0x09, 0x03, 0x10, 0x20, 0x30, 0x04, 'V', 'a', 'l', 's', 0x08, 0x03, 'B', 'a', 'z'}, uint8(2))
	f.Add([]byte{0x03, 'F', 'e', 'e', 0x02, 0x0A, 0xFF}, uint8(1))
	f.Add([]byte{}, uint8(0))

	f.Fuzz(func(t *testing.T, data []byte, count uint8) {
		have := NewKV()

		n, err := have.unmarshalNB(data, int(count))
		require.GreaterOrEqual(t, n, 0)
		require.LessOrEqual(t, n, len(data))

		if err != nil {
			return
		}

		require.Len(t, have.Data(), int(count))

		whole := NewKV()
		require.NoError(t, whole.UnmarshalBinary(data[:n]))

		expected, err := have.AppendBinary(nil)
		require.NoError(t, err)

		actual, err := whole.AppendBinary(nil)
		require.NoError(t, err)
		assert.Equal(t, expected, actual)
	})
}
