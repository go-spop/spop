// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodeIP(t *testing.T) {
	testCases := []struct {
		name     string
		have     net.IP
		expected []byte
	}{
		{
			"ShouldEncodeFourByteIPv4",
			net.IP{192, 0, 2, 1},
			[]byte{typeIPv4, 192, 0, 2, 1},
		},
		{
			"ShouldEncodeIPv4InIPv6FormAsIPv4",
			net.ParseIP("192.0.2.1"),
			[]byte{typeIPv4, 192, 0, 2, 1},
		},
		{
			"ShouldEncodeIPv4Broadcast",
			net.IPv4bcast,
			[]byte{typeIPv4, 255, 255, 255, 255},
		},
		{
			"ShouldEncodeIPv6",
			net.ParseIP("2001:db8::1"),
			[]byte{
				typeIPv6,
				0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0,
				0, 0, 0, 0, 0, 0, 0, 0x01,
			},
		},
		{
			"ShouldEncodeIPv6Loopback",
			net.IPv6loopback,
			[]byte{
				typeIPv6,
				0, 0, 0, 0, 0, 0, 0, 0,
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

func TestEncodeIPRoundTrip(t *testing.T) {
	testCases := []struct {
		name     string
		have     net.IP
		expected net.IP
	}{
		{"ShouldRoundTripIPv4", net.IP{192, 0, 2, 1}, net.IP{192, 0, 2, 1}},
		{"ShouldRoundTripIPv4InIPv6Form", net.ParseIP("192.0.2.1"), net.IP{192, 0, 2, 1}},
		{"ShouldRoundTripIPv6", net.ParseIP("2001:db8::1"), net.ParseIP("2001:db8::1")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf, _, err := encodeTypedData(tc.have, make([]byte, 0))
			require.NoError(t, err)

			decoded, n, err := decodeTypedData(buf)
			require.NoError(t, err)
			assert.Equal(t, len(buf), n)

			actual, ok := decoded.(net.IP)
			require.True(t, ok, "expected a net.IP, got %T", decoded)
			assert.True(t, actual.Equal(tc.expected))
			assert.Equal(t, []byte(tc.expected), []byte(actual))
		})
	}
}

func TestEncodeIPRejectsMalformedAddresses(t *testing.T) {
	testCases := []struct {
		name string
		have net.IP
	}{
		{"ShouldRefuseNil", nil},
		{"ShouldRefuseEmpty", net.IP{}},
		{"ShouldRefuseThreeBytes", net.IP{192, 0, 2}},
		{"ShouldRefuseFiveBytes", net.IP{192, 0, 2, 1, 1}},
		{"ShouldRefuseSeventeenBytes", make(net.IP, 17)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := encodeTypedData(tc.have, make([]byte, 0))
			assert.ErrorIs(t, err, ErrInvalidIP)
		})
	}
}
