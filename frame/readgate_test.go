// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
)

func TestReadLimitAcceptsOnlyTheTypesItWasGiven(t *testing.T) {
	testCases := []struct {
		name     string
		have     func(*Frame)
		accept   []Type
		expected bool
	}{
		{
			"ShouldAcceptNotifyAsAgent",
			func(f *Frame) { f.Type = TypeNotify },
			FromHAProxy,
			true,
		},
		{
			"ShouldAcceptHAProxyHelloAsAgent",
			func(f *Frame) {
				f.Type = TypeHAProxyHello
				f.Payload = []byte{0x01, 'a', 0x00}
			},
			FromHAProxy,
			true,
		},
		{
			"ShouldRefuseAgentAckAsAgent",
			func(f *Frame) { f.Type = TypeAgentAck },
			FromHAProxy,
			false,
		},
		{
			"ShouldRefuseAgentHelloAsAgent",
			func(f *Frame) { f.Type = TypeAgentHello },
			FromHAProxy,
			false,
		},
		{
			"ShouldAcceptAgentAckAsClient",
			func(f *Frame) { f.Type = TypeAgentAck },
			FromAgent,
			true,
		},
		{
			"ShouldRefuseNotifyAsClient",
			func(f *Frame) { f.Type = TypeNotify },
			FromAgent,
			false,
		},
		{
			"ShouldAcceptEitherDirectionWithoutSet",
			func(f *Frame) { f.Type = TypeAgentAck },
			nil,
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFrame()
			tc.have(f)

			buf := &bytes.Buffer{}

			_, err := f.Encode(buf)
			require.NoError(t, err)

			actual := NewFrame()

			err = actual.ReadLimit(bytes.NewReader(buf.Bytes()), MaxFrameSize, tc.accept)
			if tc.expected {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}

func TestReadLimitRefusesBeforeReadingTheBody(t *testing.T) {
	f := NewFrame()
	f.Type = TypeAgentAck
	f.Payload = payloadOf(t, action.Actions{action.NewSetVar(action.ScopeSession, "ip_score", uint32(42))})

	buf := &bytes.Buffer{}

	_, err := f.Encode(buf)
	require.NoError(t, err)

	encoded := buf.Bytes()
	src := bytes.NewReader(encoded)

	actual := NewFrame()

	require.Error(t, actual.ReadLimit(src, MaxFrameSize, FromHAProxy))
	assert.Equal(t, len(encoded)-readHeaderBytes, src.Len())
}
