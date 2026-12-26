// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package varint

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPutUvarintLeavesAShortBufferUntouched(t *testing.T) {
	testCases := []struct {
		name string
		have uint64
		size int
	}{
		{"ShouldRefuseTwoByteValueInOneByteBuffer", 240, 1},
		{"ShouldRefuseThreeByteValueInTwoByteBuffer", 2288, 2},
		{"ShouldRefuseSixByteValueInFourByteBuffer", 4328786160, 4},
		{"ShouldRefuseWidestValueInNineByteBuffer", ^uint64(0), MaxLen - 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := bytes.Repeat([]byte{0xAA}, tc.size)
			expected := bytes.Repeat([]byte{0xAA}, tc.size)

			assert.Equal(t, -1, PutUvarint(actual, tc.have))
			assert.Equal(t, expected, actual)
		})
	}
}

func TestPutUvarintFillsABufferThatFitsExactly(t *testing.T) {
	testCases := []struct {
		name     string
		have     uint64
		expected int
	}{
		{"ShouldFitOneByteValue", 239, 1},
		{"ShouldFitTwoByteValue", 240, 2},
		{"ShouldFitThreeByteValue", 2288, 3},
		{"ShouldFitWidestValue", ^uint64(0), MaxLen},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf := make([]byte, tc.expected)

			assert.Equal(t, tc.expected, PutUvarint(buf, tc.have))

			actual, read := Uvarint(buf)
			assert.Equal(t, tc.expected, read)
			assert.Equal(t, tc.have, actual)
		})
	}
}
