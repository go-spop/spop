// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
)

func TestWorkerAppendAck(t *testing.T) {
	text := func(size int) Action {
		return NewSetVar(ScopeTransaction, "v", strings.Repeat("a", size))
	}

	testCases := []struct {
		name     string
		prefix   []byte
		have     Actions
		expected string
	}{
		{"ShouldAppendWithoutActions", nil, nil, ""},
		{"ShouldAppendOneAction", nil, Actions{text(1)}, ""},
		{"ShouldAppendSeveralActions", nil, Actions{text(1), NewUnsetVar(ScopeSession, "old"), text(2)}, ""},
		{"ShouldKeepWhatIsInBuffer", []byte{0xAA, 0xBB}, Actions{text(1)}, ""},
		{"ShouldAppendAtLimit", nil, Actions{text(241)}, ""},
		{"ShouldRefuseOneByteAboveLimit", nil, Actions{text(242)}, "frame is too big: 1 of the 1 actions have 257 bytes, which exceeds the 256 byte maximum"},
		{"ShouldRefuseAtActionThatExceeds", nil, Actions{text(100), text(200), text(1)}, "frame is too big: 2 of the 3 actions have 321 bytes, which exceeds the 256 byte maximum"},
		{"ShouldRefuseUnknownAction", nil, Actions{{Type: 0x7f, Name: "v"}}, "unexpected action type: 127"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := &worker{maxFrameSize: 256}

			actual, err := w.appendAck(tc.prefix, notify{streamID: 7, frameID: 9}, tc.have)

			if tc.expected != "" {
				require.EqualError(t, err, tc.expected)
				assert.Nil(t, actual)

				return
			}

			require.NoError(t, err)

			f := frame.NewFrame()
			f.Type = frame.TypeAgentAck
			f.StreamID = 7
			f.FrameID = 9
			setActions(t, f, tc.have)

			expected, err := f.AppendBinary(tc.prefix)
			require.NoError(t, err)

			assert.Equal(t, expected, actual)
			assert.LessOrEqual(t, f.Len, uint32(256))
		})
	}
}

func setActions(t *testing.T, f *frame.Frame, actions Actions) {
	t.Helper()

	payload, err := actions.AppendBinary(nil)
	require.NoError(t, err)

	f.Payload = payload
}
