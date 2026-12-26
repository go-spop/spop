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

func TestFrameReadAgentHello(t *testing.T) {
	f := NewFrame()
	f.Type = TypeAgentHello
	f.Payload = payloadOf(t, items("version", "2.0", "max-frame-size", uint32(16384), "capabilities", "pipelining"))

	actual := encodeThenRead(t, f)
	assert.Equal(t, TypeAgentHello, actual.Type)

	list := listOf(t, actual)

	version, ok := list.Get("version")
	assert.True(t, ok)
	assert.Equal(t, "2.0", version)

	capabilities, ok := list.Get("capabilities")
	assert.True(t, ok)
	assert.Equal(t, "pipelining", capabilities)
}

func TestFrameReadAgentDisconnect(t *testing.T) {
	f := NewFrame()
	f.Type = TypeAgentDisconnect
	f.Payload = payloadOf(t, items("status-code", uint32(3), "message", "frame is too big"))

	code, ok := listOf(t, encodeThenRead(t, f)).Get("status-code")
	assert.True(t, ok)
	assert.Equal(t, uint32(3), code)
}

func TestFrameReadAgentAck(t *testing.T) {
	f := NewFrame()
	f.Type = TypeAgentAck
	f.StreamID = 7
	f.FrameID = 9
	f.Payload = payloadOf(t, action.Actions{
		action.NewSetVar(action.ScopeSession, "ip_score", uint32(42)),
		action.NewUnsetVar(action.ScopeRequest, "stale"),
	})

	actual := encodeThenRead(t, f)
	assert.Equal(t, uint64(7), actual.StreamID)
	assert.Equal(t, uint64(9), actual.FrameID)

	var actions action.Actions

	require.NoError(t, actions.UnmarshalBinary(actual.Payload))
	require.Len(t, actions, 2)

	assert.Equal(t, action.TypeSetVar, actions[0].Type)
	assert.Equal(t, "ip_score", actions[0].Name)
	assert.Equal(t, uint32(42), actions[0].Value)

	assert.Equal(t, action.TypeUnsetVar, actions[1].Type)
	assert.Equal(t, "stale", actions[1].Name)
}

func TestFrameReadDoesNotDecodeThePayload(t *testing.T) {
	body := []byte{byte(TypeAgentAck), 0, 0, 0, 1, 7, 9, 0x7f, 0x02, 0x01}

	buf := &bytes.Buffer{}
	buf.Write([]byte{0, 0, 0, byte(len(body))}) //nolint:gosec
	buf.Write(body)

	actual := NewFrame()

	require.NoError(t, actual.Read(buf))
	assert.Equal(t, []byte{0x7f, 0x02, 0x01}, actual.Payload)

	var actions action.Actions

	assert.Error(t, actions.UnmarshalBinary(actual.Payload))
}

func encodeThenRead(t *testing.T, f *Frame) *Frame {
	t.Helper()

	buf := &bytes.Buffer{}

	_, err := f.Encode(buf)
	require.NoError(t, err)

	actual := NewFrame()

	require.NoError(t, actual.Read(buf))

	return actual
}
