// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bytes"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeDoesNotAliasItsInputBuffer(t *testing.T) {
	testCases := []struct {
		name string
		have any
	}{
		{"ShouldCopyIPv4", net.IP{192, 0, 2, 1}},
		{"ShouldCopyIPv6", net.ParseIP("2001:db8::1")},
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
		{"ShouldReturnIPv4", net.IP{192, 0, 2, 1}, []byte{192, 0, 2, 1}},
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

	switch value := v.(type) {
	case net.IP:
		return value

	case []byte:
		return value
	}

	require.Failf(t, "unexpected type", "expected a net.IP or a []byte, got %T", v)

	return nil
}
