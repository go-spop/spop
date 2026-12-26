// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package varint

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSpecificationRanges(t *testing.T) {
	// Section 3.1: the first and last value of each length.
	testCases := []struct {
		name     string
		have     uint64
		expected []byte
	}{
		{"ShouldUseOneByteForFirst", 0, []byte{0x00}},
		{"ShouldUseOneByteForLast", 239, []byte{0xEF}},
		{"ShouldUseTwoBytesForFirst", 240, []byte{0xF0, 0x00}},
		{"ShouldUseTwoBytesForLast", 2287, []byte{0xFF, 0x7F}},
		{"ShouldUseThreeBytesForFirst", 2288, []byte{0xF0, 0x80, 0x00}},
		{"ShouldUseThreeBytesForLast", 264431, []byte{0xFF, 0xFF, 0x7F}},
		{"ShouldUseFourBytesForFirst", 264432, []byte{0xF0, 0x80, 0x80, 0x00}},
		{"ShouldUseFourBytesForLast", 33818863, []byte{0xFF, 0xFF, 0xFF, 0x7F}},
		{"ShouldUseFiveBytesForFirst", 33818864, []byte{0xF0, 0x80, 0x80, 0x80, 0x00}},
		{"ShouldUseFiveBytesForLast", 4328786159, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x7F}},
		{"ShouldUseSixBytesAfterThat", 4328786160, []byte{0xF0, 0x80, 0x80, 0x80, 0x80, 0x00}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var buf [MaxLen]byte

			n := PutUvarint(buf[:], tc.have)
			assert.Equal(t, tc.expected, buf[:n])

			actual, read := Uvarint(tc.expected)
			assert.Equal(t, tc.have, actual)
			assert.Equal(t, len(tc.expected), read)
		})
	}
}
