// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func FuzzMessagesDecode(f *testing.F) {
	f.Add([]byte{
		0x03, 'F', 'o', 'o', 0x02, 0x03, 'B', 'a', 'r', 0x09, 0x03, 0x10, 0x20, 0x30, 0x04, 'V', 'a', 'l', 's', 0x08, 0x03, 'B', 'a', 'z',
		0x02, 'U', 'I', 0x01, 0x03, 'F', 'e', 'e', 0x02, 0x0A,
	})
	f.Add([]byte{0x00, 0x00})
	f.Add([]byte{0x01, 'm', 0xFF})

	f.Fuzz(func(t *testing.T, data []byte) {
		have := NewMessages()
		defer have.Reset()

		if have.UnmarshalBinary(data) != nil {
			return
		}

		encoded, err := have.AppendBinary(nil)
		require.NoError(t, err)

		again := NewMessages()
		defer again.Reset()

		require.NoError(t, again.UnmarshalBinary(encoded))
		require.Equal(t, have.Len(), again.Len())

		actual, err := again.AppendBinary(nil)
		require.NoError(t, err)
		assert.Equal(t, encoded, actual)
	})
}
