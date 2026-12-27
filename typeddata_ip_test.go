// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodeAddr(t *testing.T) {
	testCases := []struct {
		name     string
		have     netip.Addr
		expected []byte
	}{
		{
			"ShouldEncodeIPv4",
			netip.MustParseAddr("192.0.2.1"),
			[]byte{typeIPv4, 192, 0, 2, 1},
		},
		{
			"ShouldEncodeIPv4Broadcast",
			netip.MustParseAddr("255.255.255.255"),
			[]byte{typeIPv4, 255, 255, 255, 255},
		},
		{
			"ShouldEncodeIPv4Unspecified",
			netip.IPv4Unspecified(),
			[]byte{typeIPv4, 0, 0, 0, 0},
		},
		{
			"ShouldEncodeIPv6",
			netip.MustParseAddr("2001:db8::1"),
			[]byte{
				typeIPv6,
				0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0,
				0, 0, 0, 0, 0, 0, 0, 0x01,
			},
		},
		{
			"ShouldEncodeIPv6Loopback",
			netip.IPv6Loopback(),
			[]byte{
				typeIPv6,
				0, 0, 0, 0, 0, 0, 0, 0,
				0, 0, 0, 0, 0, 0, 0, 0x01,
			},
		},
		{
			"ShouldEncodeIPv4MappedAsIPv6",
			netip.MustParseAddr("::ffff:192.0.2.1"),
			[]byte{
				typeIPv6,
				0, 0, 0, 0, 0, 0, 0, 0,
				0, 0, 0xff, 0xff, 192, 0, 2, 1,
			},
		},
		{
			"ShouldEncodeIPv6WithoutZone",
			netip.MustParseAddr("fe80::1%eth0"),
			[]byte{
				typeIPv6,
				0xfe, 0x80, 0, 0, 0, 0, 0, 0,
				0, 0, 0, 0, 0, 0, 0, 0x01,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, n, err := encodeTypedData(tc.have, make([]byte, 0))
			require.NoError(t, err)
			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, len(tc.expected), n)
		})
	}
}

func TestEncodeAddrRoundTrip(t *testing.T) {
	testCases := []struct {
		name     string
		have     netip.Addr
		expected netip.Addr
	}{
		{"ShouldRoundTripIPv4", netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.1")},
		{"ShouldRoundTripIPv6", netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("2001:db8::1")},
		{"ShouldRoundTripIPv4Mapped", netip.MustParseAddr("::ffff:192.0.2.1"), netip.MustParseAddr("::ffff:192.0.2.1")},
		{"ShouldRoundTripWithoutZone", netip.MustParseAddr("fe80::1%eth0"), netip.MustParseAddr("fe80::1")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf, _, err := encodeTypedData(tc.have, make([]byte, 0))
			require.NoError(t, err)

			actual, n, err := decodeTypedData(buf)
			require.NoError(t, err)
			assert.Equal(t, len(buf), n)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestEncodeAddrRefusesZero(t *testing.T) {
	testCases := []struct {
		name     string
		have     netip.Addr
		expected error
	}{
		{"ShouldRefuseZeroAddr", netip.Addr{}, ErrInvalidAddr},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := encodeTypedData(tc.have, make([]byte, 0))
			assert.ErrorIs(t, err, tc.expected)
		})
	}
}

func TestDecodeAddrTruncated(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected error
	}{
		{"ShouldRefuseIPv4WithoutBytes", []byte{typeIPv4}, ErrDecodingBufferTooSmall},
		{"ShouldRefuseIPv4WithThreeBytes", []byte{typeIPv4, 192, 0, 2}, ErrDecodingBufferTooSmall},
		{"ShouldRefuseIPv6WithFifteenBytes", append([]byte{typeIPv6}, make([]byte, 15)...), ErrDecodingBufferTooSmall},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := decodeTypedData(tc.have)
			assert.ErrorIs(t, err, tc.expected)
		})
	}
}
