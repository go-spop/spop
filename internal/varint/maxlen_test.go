// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package varint

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMaxLenIsSufficient(t *testing.T) {
	testCases := []struct {
		name string
		have uint64
	}{
		{"ShouldFitZero", 0},
		{"ShouldFitOneByteMaximum", 239},
		{"ShouldFitTwoByteMinimum", 240},
		{"ShouldFitTwoByteMaximum", 2287},
		{"ShouldFitThreeByteMinimum", 2288},
		{"ShouldFitFiveByteMaximum", 4328786159},
		{"ShouldFitSixByteMinimum", 4328786160},
		{"ShouldFitTwoToThePowerOf53", 1 << 53},
		{"ShouldFitTwoToThePowerOf60", 1 << 60},
		{"ShouldFitMaximum", ^uint64(0)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf := AppendUvarint(nil, tc.have)
			require.LessOrEqual(t, len(buf), MaxLen)

			actual, read := Uvarint(buf)
			assert.Equal(t, len(buf), read)
			assert.Equal(t, tc.have, actual)
		})
	}
}

func TestMaxLenIsTight(t *testing.T) {
	assert.Len(t, AppendUvarint(nil, ^uint64(0)), MaxLen)
}
