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
			buf := make([]byte, MaxLen)

			n := PutUvarint(buf, tc.have)
			require.GreaterOrEqual(t, n, 0)

			actual, read := Uvarint(buf[:n])
			assert.Equal(t, n, read)
			assert.Equal(t, tc.have, actual)
		})
	}
}

func TestMaxLenIsTight(t *testing.T) {
	assert.Negative(t, PutUvarint(make([]byte, MaxLen-1), ^uint64(0)))
}
