// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"math"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValueOf(t *testing.T) {
	testCases := []struct {
		name     string
		have     Value
		kind     Kind
		expected any
		text     string
	}{
		{"ShouldBeNullWhenZero", Value{}, KindNull, nil, "null"},
		{"ShouldKeepValue", ValueOf(ValueOf("a")), KindString, "a", "a"},
		{"ShouldTakeTrue", ValueOf(true), KindBool, true, "true"},
		{"ShouldTakeFalse", ValueOf(false), KindBool, false, "false"},
		{"ShouldTakeIntAsInt64", ValueOf(-3), KindInt64, int64(-3), "-3"},
		{"ShouldTakeInt32", ValueOf(int32(math.MinInt32)), KindInt32, int32(math.MinInt32), "-2147483648"},
		{"ShouldTakeInt64", ValueOf(int64(math.MinInt64)), KindInt64, int64(math.MinInt64), "-9223372036854775808"},
		{"ShouldTakeUintAsUint64", ValueOf(uint(3)), KindUint64, uint64(3), "3"},
		{"ShouldTakeUint32", ValueOf(uint32(math.MaxUint32)), KindUint32, uint32(math.MaxUint32), "4294967295"},
		{"ShouldTakeUint64", ValueOf(uint64(math.MaxUint64)), KindUint64, uint64(math.MaxUint64), "18446744073709551615"},
		{"ShouldTakeString", ValueOf("é"), KindString, "é", "é"},
		{"ShouldTakeEmptyString", ValueOf(""), KindString, "", ""},
		{"ShouldTakeBinary", ValueOf([]byte{0, 0xff}), KindBinary, []byte{0, 0xff}, "00ff"},
		{"ShouldTakeIPv4", ValueOf(netip.MustParseAddr("192.0.2.1")), KindIPv4, netip.MustParseAddr("192.0.2.1"), "192.0.2.1"},
		{"ShouldTakeIPv6", ValueOf(netip.MustParseAddr("2001:db8::1")), KindIPv6, netip.MustParseAddr("2001:db8::1"), "2001:db8::1"},
		{"ShouldTakeIPv4MappedAsIPv6", ValueOf(netip.MustParseAddr("::ffff:192.0.2.1")), KindIPv6, netip.MustParseAddr("::ffff:192.0.2.1"), "::ffff:192.0.2.1"},
		{"ShouldLeaveOutZone", ValueOf(netip.MustParseAddr("fe80::1%eth0")), KindIPv6, netip.MustParseAddr("fe80::1"), "fe80::1"},
		{"ShouldTakeZeroAddrAsNull", ValueOf(netip.Addr{}), KindNull, nil, "null"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.kind, tc.have.Kind())
			assert.Equal(t, tc.kind == KindNull, tc.have.IsNull())
			assert.Equal(t, tc.expected, tc.have.Any())
			assert.Equal(t, tc.text, tc.have.String())
			assert.True(t, tc.have.Equal(value(tc.expected)))
		})
	}
}

func TestValueAccessors(t *testing.T) {
	testCases := []struct {
		name     string
		have     Value
		expected string
	}{
		{"ShouldReadNothingOfNull", Value{}, ""},
		{"ShouldReadBool", ValueOf(true), "bool"},
		{"ShouldReadInt32", ValueOf(int32(-1)), "int"},
		{"ShouldReadInt64", ValueOf(int64(-1)), "int"},
		{"ShouldReadPositiveInt64", ValueOf(int64(1)), "int uint"},
		{"ShouldReadUint32", ValueOf(uint32(1)), "int uint"},
		{"ShouldReadUint64", ValueOf(uint64(1)), "int uint"},
		{"ShouldReadLargeUint64", ValueOf(uint64(math.MaxUint64)), "uint"},
		{"ShouldReadIPv4", ValueOf(netip.MustParseAddr("192.0.2.1")), "addr"},
		{"ShouldReadIPv6", ValueOf(netip.MustParseAddr("2001:db8::1")), "addr"},
		{"ShouldReadString", ValueOf("a"), "text"},
		{"ShouldReadBinary", ValueOf([]byte("a")), "binary"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var actual []string

			if _, ok := tc.have.Bool(); ok {
				actual = append(actual, "bool")
			}

			if _, ok := tc.have.Int(); ok {
				actual = append(actual, "int")
			}

			if _, ok := tc.have.Uint(); ok {
				actual = append(actual, "uint")
			}

			if _, ok := tc.have.Addr(); ok {
				actual = append(actual, "addr")
			}

			if _, ok := tc.have.Text(); ok {
				actual = append(actual, "text")
			}

			if _, ok := tc.have.Binary(); ok {
				actual = append(actual, "binary")
			}

			assert.Equal(t, tc.expected, strings.Join(actual, " "))
		})
	}
}

func TestValueIntegers(t *testing.T) {
	testCases := []struct {
		name     string
		have     Value
		expected []any
	}{
		{"ShouldReadInt32AsAnySigned", ValueOf(int32(-1)), []any{-1, int32(-1), int64(-1), nil, nil, nil}},
		{"ShouldReadSmallInt64AsAny", ValueOf(int64(7)), []any{7, int32(7), int64(7), uint(7), uint32(7), uint64(7)}},
		{"ShouldNotReadInt64AboveInt32AsInt32", ValueOf(int64(math.MaxInt32) + 1), []any{math.MaxInt32 + 1, nil, int64(math.MaxInt32) + 1, uint(math.MaxInt32) + 1, uint32(math.MaxInt32) + 1, uint64(math.MaxInt32) + 1}},
		{"ShouldNotReadInt64BelowInt32AsInt32", ValueOf(int64(math.MinInt32) - 1), []any{math.MinInt32 - 1, nil, int64(math.MinInt32) - 1, nil, nil, nil}},
		{"ShouldNotReadInt64AboveUint32AsUint32", ValueOf(int64(math.MaxUint32) + 1), []any{math.MaxUint32 + 1, nil, int64(math.MaxUint32) + 1, uint(math.MaxUint32) + 1, nil, uint64(math.MaxUint32) + 1}},
		{"ShouldReadUint32AsAnyButInt32WhenLarge", ValueOf(uint32(math.MaxUint32)), []any{math.MaxUint32, nil, int64(math.MaxUint32), uint(math.MaxUint32), uint32(math.MaxUint32), uint64(math.MaxUint32)}},
		{"ShouldReadLargeUint64AsUnsignedOnly", ValueOf(uint64(math.MaxUint64)), []any{nil, nil, nil, uint(math.MaxUint64), nil, uint64(math.MaxUint64)}},
		{"ShouldNotReadStringAsInteger", ValueOf("1"), []any{nil, nil, nil, nil, nil, nil}},
		{"ShouldNotReadBoolAsInteger", ValueOf(true), []any{nil, nil, nil, nil, nil, nil}},
		{"ShouldNotReadNullAsInteger", Value{}, []any{nil, nil, nil, nil, nil, nil}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := []any{
				readAs[int](tc.have),
				readAs[int32](tc.have),
				readAs[int64](tc.have),
				readAs[uint](tc.have),
				readAs[uint32](tc.have),
				readAs[uint64](tc.have),
			}

			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestValueEqual(t *testing.T) {
	testCases := []struct {
		name     string
		have     Value
		other    Value
		expected bool
	}{
		{"ShouldEqualNull", Value{}, Value{}, true},
		{"ShouldEqualSameString", ValueOf("a"), ValueOf("a"), true},
		{"ShouldEqualSameBinary", ValueOf([]byte{1}), ValueOf([]byte{1}), true},
		{"ShouldEqualEmptyAndNilBinary", ValueOf([]byte{}), ValueOf([]byte(nil)), true},
		{"ShouldNotEqualOtherString", ValueOf("a"), ValueOf("b"), false},
		{"ShouldNotEqualStringAndBinary", ValueOf("a"), ValueOf([]byte("a")), false},
		{"ShouldNotEqualInt32AndInt64", ValueOf(int32(1)), ValueOf(int64(1)), false},
		{"ShouldNotEqualFalseAndNull", ValueOf(false), Value{}, false},
		{"ShouldNotEqualIPv4AndMapped", ValueOf(netip.MustParseAddr("192.0.2.1")), ValueOf(netip.MustParseAddr("::ffff:192.0.2.1")), false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.Equal(tc.other))
			assert.Equal(t, tc.expected, tc.other.Equal(tc.have))
		})
	}
}

func TestKindString(t *testing.T) {
	testCases := []struct {
		name     string
		have     Kind
		expected string
	}{
		{"ShouldNameNull", KindNull, "NULL"},
		{"ShouldNameBool", KindBool, "BOOL"},
		{"ShouldNameInt32", KindInt32, "INT32"},
		{"ShouldNameUint32", KindUint32, "UINT32"},
		{"ShouldNameInt64", KindInt64, "INT64"},
		{"ShouldNameUint64", KindUint64, "UINT64"},
		{"ShouldNameIPv4", KindIPv4, "IPV4"},
		{"ShouldNameIPv6", KindIPv6, "IPV6"},
		{"ShouldNameString", KindString, "STRING"},
		{"ShouldNameBinary", KindBinary, "BINARY"},
		{"ShouldNumberReserved", Kind(10), "TYPE(10)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.String())
		})
	}
}

func readAs[T Decoded](v Value) any {
	if out, ok := valueAs[T](v); ok {
		return out
	}

	return nil
}
