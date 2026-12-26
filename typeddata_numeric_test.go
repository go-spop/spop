// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodeNumericRoundTrip(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected any
	}{
		{"ShouldRoundTripInt32NegativeOne", int32(-1), int32(-1)},
		{"ShouldRoundTripInt32Minimum", int32(-2147483648), int32(-2147483648)},
		{"ShouldRoundTripInt32Maximum", int32(2147483647), int32(2147483647)},
		{"ShouldRoundTripInt32Zero", int32(0), int32(0)},
		{"ShouldRoundTripInt64Negative", int64(-2), int64(-2)},
		{"ShouldRoundTripInt64Minimum", int64(-9223372036854775808), int64(-9223372036854775808)},
		{"ShouldRoundTripInt64Maximum", int64(9223372036854775807), int64(9223372036854775807)},
		{"ShouldDecodeIntNegativeAsInt64", int(-3), int64(-3)},
		{"ShouldDecodeIntMaximumAsInt64", int(9223372036854775807), int64(9223372036854775807)},
		{"ShouldRoundTripUint32Maximum", uint32(4294967295), uint32(4294967295)},
		{"ShouldRoundTripUint64Maximum", ^uint64(0), ^uint64(0)},
		{"ShouldRoundTripUint64AboveEightByteVarintRange", uint64(1) << 60, uint64(1) << 60},
		{"ShouldDecodeUintMaximumAsUint64", ^uint(0), ^uint64(0)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf, n, err := encodeTypedData(tc.have, make([]byte, 0))
			require.NoError(t, err)
			assert.Equal(t, len(buf), n)

			actual, read, err := decodeTypedData(buf)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, n, read)
		})
	}
}
