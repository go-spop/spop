// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadLimitAcceptsOnlyTheTypesOfTheDirection(t *testing.T) {
	testCases := []struct {
		name     string
		have     Type
		from     Direction
		expected bool
	}{
		{"ShouldAcceptHAProxyHelloFromHAProxy", TypeHAProxyHello, FromHAProxy, true},
		{"ShouldAcceptHAProxyDisconnectFromHAProxy", TypeHAProxyDisconnect, FromHAProxy, true},
		{"ShouldAcceptNotifyFromHAProxy", TypeNotify, FromHAProxy, true},
		{"ShouldRefuseAgentHelloFromHAProxy", TypeAgentHello, FromHAProxy, false},
		{"ShouldRefuseAgentDisconnectFromHAProxy", TypeAgentDisconnect, FromHAProxy, false},
		{"ShouldRefuseAgentAckFromHAProxy", TypeAgentAck, FromHAProxy, false},
		{"ShouldAcceptAgentHelloFromAgent", TypeAgentHello, FromAgent, true},
		{"ShouldAcceptAgentDisconnectFromAgent", TypeAgentDisconnect, FromAgent, true},
		{"ShouldAcceptAgentAckFromAgent", TypeAgentAck, FromAgent, true},
		{"ShouldRefuseHAProxyHelloFromAgent", TypeHAProxyHello, FromAgent, false},
		{"ShouldRefuseHAProxyDisconnectFromAgent", TypeHAProxyDisconnect, FromAgent, false},
		{"ShouldRefuseNotifyFromAgent", TypeNotify, FromAgent, false},
		{"ShouldAcceptNotifyFromEither", TypeNotify, FromEither, true},
		{"ShouldAcceptAgentAckFromEither", TypeAgentAck, FromEither, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFrame()
			f.Type = tc.have

			buf := &bytes.Buffer{}

			_, err := f.Encode(buf)
			require.NoError(t, err)

			actual := NewFrame()

			err = actual.ReadLimit(bytes.NewReader(buf.Bytes()), MaxFrameSize, tc.from)
			if tc.expected {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrInvalid)
			}
		})
	}
}

func TestReadLimitRefusesTypesOfNoDirection(t *testing.T) {
	testCases := []struct {
		name string
		have byte
		from Direction
	}{
		{"ShouldRefuseTypeOfFragmentFromEither", 0x00, FromEither},
		{"ShouldRefuseTypeOfFragmentFromHAProxy", 0x00, FromHAProxy},
		{"ShouldRefuseTypeOfFragmentFromAgent", 0x00, FromAgent},
		{"ShouldRefuseUnknownTypeFromEither", 0x7f, FromEither},
		{"ShouldRefuseUnknownTypeFromHAProxy", 0x04, FromHAProxy},
		{"ShouldRefuseUnknownTypeFromAgent", 0x68, FromAgent},
	}

	// Section 3.2.2: the frame types. Type 0 was that of a fragment, which no frame is.
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			have := []byte{0x00, 0x00, 0x00, 0x07, tc.have, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00}

			err := NewFrame().ReadLimit(bytes.NewReader(have), MaxFrameSize, tc.from)

			assert.ErrorIs(t, err, ErrInvalid)
		})
	}
}

func TestReadLimitRefusesBeforeReadingTheBody(t *testing.T) {
	f := NewFrame()
	f.Type = TypeAgentAck
	f.Payload = []byte("\x01\x03\x01\x08ip_score\x03\x2a")

	buf := &bytes.Buffer{}

	_, err := f.Encode(buf)
	require.NoError(t, err)

	encoded := buf.Bytes()
	src := bytes.NewReader(encoded)

	actual := NewFrame()

	require.Error(t, actual.ReadLimit(src, MaxFrameSize, FromHAProxy))
	assert.Equal(t, len(encoded)-readHeaderBytes, src.Len())
}
