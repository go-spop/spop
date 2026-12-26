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

func TestUnmarshalWireBytes(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected Actions
	}{
		{
			"ShouldUnmarshalEmptyList",
			[]byte{},
			Actions{},
		},
		{
			"ShouldUnmarshalUnsetVar",
			[]byte{
				0x02,
				0x02,
				0x01,
				0x08, 'i', 'p', '_', 's', 'c', 'o', 'r', 'e',
			},
			Actions{NewUnsetVar(ScopeSession, "ip_score")},
		},
		{
			"ShouldUnmarshalSetVar",
			[]byte{
				0x01,
				0x03,
				0x01,
				0x08, 'i', 'p', '_', 's', 'c', 'o', 'r', 'e',
				0x03, 0x09,
			},
			Actions{NewSetVar(ScopeSession, "ip_score", uint32(9))},
		},
		{
			"ShouldUnmarshalConsecutiveActions",
			[]byte{
				0x02, 0x02, 0x00, 0x01, 'a',
				0x01, 0x03, 0x04, 0x01, 'b', 0x03, 0x07,
			},
			Actions{
				NewUnsetVar(ScopeProcess, "a"),
				NewSetVar(ScopeResponse, "b", uint32(7)),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := unmarshal(tc.have)
			require.NoError(t, err)
			require.Len(t, actual, len(tc.expected))

			for i := range actual {
				assert.Equal(t, tc.expected[i], actual[i])
			}
		})
	}
}

func TestUnmarshalRoundTripsMarshal(t *testing.T) {
	testCases := []struct {
		name string
		have Actions
	}{
		{"ShouldRoundTripUnsetVar", Actions{NewUnsetVar(ScopeTransaction, "ip_score")}},
		{"ShouldRoundTripSetVar", Actions{NewSetVar(ScopeSession, "ip_score", uint32(42))}},
		{"ShouldRoundTripStringValue", Actions{NewSetVar(ScopeRequest, "name", "the quick brown fox")}},
		{"ShouldRoundTripBinaryValue", Actions{NewSetVar(ScopeResponse, "blob", []byte{1, 2, 3})}},
		{"ShouldRoundTripIPv4Value", Actions{NewSetVar(ScopeSession, "client", netip.MustParseAddr("192.0.2.1"))}},
		{"ShouldRoundTripBooleanValue", Actions{NewSetVar(ScopeProcess, "flag", true)}},
		{"ShouldRoundTripEmptyName", Actions{NewUnsetVar(ScopeSession, "")}},
		{
			"ShouldRoundTripEveryScope",
			Actions{
				NewUnsetVar(ScopeProcess, "a"),
				NewUnsetVar(ScopeSession, "b"),
				NewUnsetVar(ScopeTransaction, "c"),
				NewUnsetVar(ScopeRequest, "d"),
				NewUnsetVar(ScopeResponse, "e"),
			},
		},
		{
			"ShouldRoundTripSetVarThenUnsetVar",
			Actions{
				NewSetVar(ScopeSession, "ip_score", uint32(9)),
				NewUnsetVar(ScopeSession, "ip_score"),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				buf []byte
				err error
			)

			for _, a := range tc.have {
				buf, err = a.AppendBinary(buf)
				require.NoError(t, err)
			}

			actual, err := unmarshal(buf)
			require.NoError(t, err)
			require.Len(t, actual, len(tc.have))

			for i := range actual {
				assert.Equal(t, tc.have[i].Type, actual[i].Type)
				assert.Equal(t, tc.have[i].Scope, actual[i].Scope)
				assert.Equal(t, tc.have[i].Name, actual[i].Name)
			}
		})
	}
}

func TestUnmarshalRejectsMalformedInput(t *testing.T) {
	testCases := []struct {
		name string
		have []byte
	}{
		{"ShouldRefuseUnknownActionType", []byte{0x7f, 0x02, 0x01, 0x01, 'a'}},
		{"ShouldRefuseSetVarWithUnsetVarArgumentCount", []byte{0x01, 0x02, 0x01, 0x01, 'a', 0x03, 0x09}},
		{"ShouldRefuseUnsetVarWithSetVarArgumentCount", []byte{0x02, 0x03, 0x01, 0x01, 'a'}},
		{"ShouldRefuseUnknownScope", []byte{0x02, 0x02, 0x7f, 0x01, 'a'}},
		{"ShouldRefuseMissingArgumentCount", []byte{0x02}},
		{"ShouldRefuseMissingScope", []byte{0x02, 0x02}},
		{"ShouldRefuseMissingName", []byte{0x02, 0x02, 0x01}},
		{"ShouldRefuseTruncatedNameLength", []byte{0x02, 0x02, 0x01, 0xf0}},
		{"ShouldRefuseNameLongerThanBuffer", []byte{0x02, 0x02, 0x01, 0x08, 'a'}},
		{"ShouldRefuseSetVarWithoutValue", []byte{0x01, 0x03, 0x01, 0x01, 'a'}},
		{"ShouldRefuseSetVarWithTruncatedValue", []byte{0x01, 0x03, 0x01, 0x01, 'a', 0x03}},
		{"ShouldRefuseSetVarWithTruncatedStringValue", []byte{0x01, 0x03, 0x01, 0x01, 'a', 0x08, 0x09, 'x'}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := unmarshal(tc.have)
			assert.Error(t, err)
		})
	}
}
