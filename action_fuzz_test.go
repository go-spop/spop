// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func FuzzActionsUnmarshal(f *testing.F) {
	f.Add([]byte{0x01, 0x03, 0x02, 0x05, 'a', 'l', 'l', 'o', 'w', 0x11})
	f.Add([]byte{0x02, 0x02, 0x04, 0x03, 'k', 'e', 'y'})
	f.Add([]byte{0x01, 0x03, 0x00, 0x01, 'n', 0x08, 0x03, 'B', 'a', 'z', 0x02, 0x02, 0x01, 0x00})

	f.Fuzz(func(t *testing.T, data []byte) {
		have, err := unmarshal(data)
		if err != nil {
			return
		}

		encoded := marshal(t, have)

		again, err := unmarshal(encoded)
		require.NoError(t, err)
		require.Len(t, again, len(have))

		assert.Equal(t, encoded, marshal(t, again))
	})
}

func marshal(t *testing.T, actions Actions) []byte {
	t.Helper()

	var (
		buf []byte
		err error
	)

	for _, a := range actions {
		buf, err = a.AppendBinary(buf)
		require.NoError(t, err)
	}

	return buf
}
