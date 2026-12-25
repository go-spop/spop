// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package varint

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPutUVarint(t *testing.T) {
	testCases := []struct {
		name     string
		have     uint64
		expected []byte
	}{
		{"ShouldEncodeOneByteMaximum", 239, []byte{0xEF}},
		{"ShouldEncodeTwoByteMinimum", 240, []byte{0xF0, 0x00}},
		{"ShouldEncodeTwoByteValue", 256, []byte{0xF0, 0x01}},
		{"ShouldEncodeTwoByteMaximum", 2287, []byte{0xFF, 0x7F}},
		{"ShouldEncodeThreeByteValue", 2289, []byte{0xF1, 0x80, 0x00}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf := make([]byte, 10)

			n := PutUvarint(buf, tc.have)
			require.Equal(t, len(tc.expected), n)
			assert.Equal(t, tc.expected, buf[:n])
		})
	}
}

func TestGetUVarint(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected uint64
		read     int
	}{
		{"ShouldRefuseTruncatedVarint", []byte{0xF0}, 0, -1},
		{"ShouldDecodeOneByteMaximum", []byte{0xEF}, 239, 1},
		{"ShouldDecodeTwoByteValue", []byte{0xF1, 0x00}, 241, 2},
		{"ShouldDecodeTwoByteValueWithSecondByte", []byte{0xF0, 0x01}, 256, 2},
		{"ShouldDecodeTwoByteMaximum", []byte{0xFF, 0x7F}, 2287, 2},
		{"ShouldDecodeThreeByteValue", []byte{0xF1, 0x80, 0x00}, 2289, 3},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, read := Uvarint(tc.have)
			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, tc.read, read)
		})
	}
}

func TestLoop(t *testing.T) {
	buf := make([]byte, 10)

	for i := uint64(0); i < 1e6; i++ {
		PutUvarint(buf, i)

		actual, _ := Uvarint(buf)
		if actual != i {
			require.Equal(t, i, actual)
		}
	}
}
