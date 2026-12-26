// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeDoesNotAliasItsInputBuffer(t *testing.T) {
	testCases := []struct {
		name string
		have any
	}{
		{"ShouldCopyBinary", []byte{1, 2, 3, 4, 5}},
		{"ShouldCopyEmptyBinary", []byte{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf, _, err := encodeTypedData(tc.have, make([]byte, 0))
			require.NoError(t, err)

			decoded, _, err := decodeTypedData(buf)
			require.NoError(t, err)

			actual := decodedBytes(t, decoded)
			expected := bytes.Clone(actual)

			for i := range buf {
				buf[i] = 0xFF
			}

			assert.Equal(t, expected, actual)
		})
	}
}

func TestDecodeReturnsTheSameBytesItWasGiven(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected []byte
	}{
		{"ShouldReturnBinary", []byte{1, 2, 3, 4, 5}, []byte{1, 2, 3, 4, 5}},
		{"ShouldReturnEmptyBinary", []byte{}, []byte{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf, _, err := encodeTypedData(tc.have, make([]byte, 0))
			require.NoError(t, err)

			decoded, _, err := decodeTypedData(buf)
			require.NoError(t, err)

			actual := decodedBytes(t, decoded)
			assert.Equal(t, tc.expected, actual)
			assert.NotNil(t, actual)
		})
	}
}

func decodedBytes(t *testing.T, v any) []byte {
	t.Helper()

	value, ok := v.([]byte)
	require.Truef(t, ok, "expected a []byte, got %T", v)

	return value
}
