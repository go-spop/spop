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

func TestActionMarshalWireBytes(t *testing.T) {
	testCases := []struct {
		name     string
		have     Action
		expected []byte
	}{
		{
			"ShouldMarshalUnsetVarWithoutValue",
			NewUnsetVar(ScopeSession, "ip_score"),
			[]byte{
				0x02,
				0x02,
				0x01,
				0x08, 'i', 'p', '_', 's', 'c', 'o', 'r', 'e',
			},
		},
		{
			"ShouldMarshalSetVarWithValue",
			NewSetVar(ScopeSession, "ip_score", uint32(9)),
			[]byte{
				0x01,
				0x03,
				0x01,
				0x08, 'i', 'p', '_', 's', 'c', 'o', 'r', 'e',
				0x03, 0x09,
			},
		},
		{
			"ShouldMarshalSetVarWithIPv4Value",
			NewSetVar(ScopeSession, "client", netip.MustParseAddr("192.0.2.1")),
			[]byte{
				0x01,
				0x03,
				0x01,
				0x06, 'c', 'l', 'i', 'e', 'n', 't',
				0x06, 192, 0, 2, 1,
			},
		},
		{
			"ShouldMarshalSetVarWithIPv6Value",
			NewSetVar(ScopeSession, "client", netip.MustParseAddr("2001:db8::1")),
			[]byte{
				0x01,
				0x03,
				0x01,
				0x06, 'c', 'l', 'i', 'e', 'n', 't',
				0x07,
				0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0,
				0, 0, 0, 0, 0, 0, 0, 0x01,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.have.AppendBinary(make([]byte, 0))
			require.NoError(t, err)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestActionMarshalConsecutiveUnsetVarsStayAligned(t *testing.T) {
	first := NewUnsetVar(ScopeSession, "a")
	second := NewUnsetVar(ScopeRequest, "b")

	buf, err := first.AppendBinary(make([]byte, 0))
	require.NoError(t, err)

	buf, err = second.AppendBinary(buf)
	require.NoError(t, err)

	const entryLen = 5

	require.Len(t, buf, entryLen*2)
	assert.Equal(t, byte(ActionUnsetVar), buf[entryLen])
}
