// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/varint"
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
			buf := appendTypedData(nil, value(tc.have))

			actual, n, err := decodeTypedData(buf)
			require.NoError(t, err)
			assert.Equal(t, value(tc.expected), actual)
			assert.Equal(t, len(buf), n)
		})
	}
}

func TestDecodeIntegerRange(t *testing.T) {
	testCases := []struct {
		name     string
		kind     Kind
		have     uint64
		expected any
		err      error
	}{
		{"ShouldDecodeInt32Zero", KindInt32, 0, int32(0), nil},
		{"ShouldDecodeInt32Maximum", KindInt32, math.MaxInt32, int32(math.MaxInt32), nil},
		{"ShouldDecodeInt32NegativeIn32Bits", KindInt32, math.MaxUint32, int32(-1), nil},
		{"ShouldDecodeInt32MinimumIn32Bits", KindInt32, 1 << 31, int32(math.MinInt32), nil},
		{"ShouldDecodeInt32NegativeIn64Bits", KindInt32, math.MaxUint64, int32(-1), nil},
		{"ShouldDecodeInt32MinimumIn64Bits", KindInt32, math.MaxUint64 - math.MaxInt32, int32(math.MinInt32), nil},
		{"ShouldRefuseInt32AboveItsBits", KindInt32, 1 << 32, nil, ErrIntegerRange},
		{"ShouldRefuseInt32BelowItsMinimum", KindInt32, math.MaxUint64 - math.MaxInt32 - 1, nil, ErrIntegerRange},
		{"ShouldRefuseInt32OfInt64Maximum", KindInt32, math.MaxInt64, nil, ErrIntegerRange},
		{"ShouldDecodeUint32Maximum", KindUint32, math.MaxUint32, uint32(math.MaxUint32), nil},
		{"ShouldRefuseUint32AboveItsBits", KindUint32, 1 << 32, nil, ErrIntegerRange},
		{"ShouldRefuseUint32OfUint64Maximum", KindUint32, math.MaxUint64, nil, ErrIntegerRange},
		{"ShouldDecodeInt64Negative", KindInt64, math.MaxUint64, int64(-1), nil},
		{"ShouldDecodeUint64Maximum", KindUint64, math.MaxUint64, uint64(math.MaxUint64), nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			have := varint.AppendUvarint([]byte{byte(tc.kind)}, tc.have)

			actual, n, err := decodeTypedData(have)

			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, len(have), n)
			assert.Equal(t, tc.kind, actual.Kind())
			assert.Equal(t, tc.expected, actual.Any())
		})
	}
}
