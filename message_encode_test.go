// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"net/netip"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMessagesEncode(t *testing.T) {
	testCases := []struct {
		name     string
		have     func(m *Messages)
		expected string
	}{
		{"ShouldEncodeNone", func(*Messages) {}, ""},
		{"ShouldEncodeWithoutArguments", func(m *Messages) { m.Add("auth") }, "\x04auth\x00"},
		{
			"ShouldEncodeArguments",
			func(m *Messages) {
				kv := m.Add("auth").Args
				kv.Add("ip", netip.MustParseAddr("192.0.2.1"))
				kv.Add("cookie", nil)
				kv.Add("ssl", true)
			},
			"\x04auth\x03\x02ip\x06\xc0\x00\x02\x01\x06cookie\x00\x03ssl\x11",
		},
		{
			"ShouldEncodeSeveral",
			func(m *Messages) {
				m.Add("a").Args.Add("", "v")
				m.Add("b")
			},
			"\x01a\x01\x00\x08\x01v\x01b\x00",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			have := NewMessages()
			tc.have(have)

			actual, err := have.AppendBinary(nil)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, string(actual))

			decoded := NewMessages()
			require.NoError(t, decoded.UnmarshalBinary(actual))
			assert.Equal(t, have.Len(), decoded.Len())
		})
	}
}

func TestMessagesEncodeErrors(t *testing.T) {
	messages := NewMessages()
	kv := messages.Add("auth").Args

	for i := range 255 {
		kv.Add(strconv.Itoa(i), nil)
	}

	_, err := messages.AppendBinary(nil)
	require.NoError(t, err)

	kv.Add("255", nil)

	_, err = messages.AppendBinary(nil)
	require.ErrorIs(t, err, ErrTooManyArguments)

	messages = NewMessages()
	messages.Add("auth").Args.Add("arg", struct{}{})

	_, err = messages.AppendBinary(nil)
	require.Error(t, err)
}
