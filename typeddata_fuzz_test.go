// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func FuzzTypedDataDecode(f *testing.F) {
	f.Add([]byte{0x00})
	f.Add([]byte{0x11})
	f.Add([]byte{0x02, 0x0A})
	f.Add([]byte{0x05, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x01})
	f.Add([]byte{0x06, 127, 0, 0, 1})
	f.Add([]byte{0x07, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xFF, 0xFF, 127, 0, 0, 1})
	f.Add([]byte{0x08, 0x03, 'B', 'a', 'z'})
	f.Add([]byte{0x09, 0x03, 0x10, 0x20, 0x30})

	f.Fuzz(func(t *testing.T, data []byte) {
		value, n, err := decodeTypedData(data)
		if err != nil {
			return
		}

		require.Positive(t, n)
		require.LessOrEqual(t, n, len(data))

		encoded, size, err := encodeTypedData(value, nil)
		require.NoError(t, err)
		require.Len(t, encoded, size)

		again, n, err := decodeTypedData(encoded)
		require.NoError(t, err)
		require.Equal(t, size, n)

		actual, _, err := encodeTypedData(again, nil)
		require.NoError(t, err)
		assert.Equal(t, encoded, actual)
	})
}
