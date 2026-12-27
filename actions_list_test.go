// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
)

func TestActionsOfAnAck(t *testing.T) {
	text := func(n int) Action {
		return NewSetVar(ScopeTransaction, "v", strings.Repeat("a", n))
	}

	testCases := []struct {
		name     string
		have     []Action
		expected []Action
		err      string
		is       error
	}{
		{"ShouldHaveNoActions", nil, []Action{}, "", nil},
		{"ShouldAddOneAction", []Action{text(1)}, []Action{text(1)}, "", nil},
		{"ShouldAddSeveralActions", []Action{text(1), NewUnsetVar(ScopeSession, "old"), text(2)}, []Action{text(1), NewUnsetVar(ScopeSession, "old"), text(2)}, "", nil},
		{"ShouldAddAtLimit", []Action{text(241)}, []Action{text(241)}, "", nil},
		{"ShouldAddEveryScope", []Action{NewUnsetVar(ScopeProcess, "v"), NewUnsetVar(ScopeSession, "v"), NewUnsetVar(ScopeTransaction, "v"), NewUnsetVar(ScopeRequest, "v"), NewUnsetVar(ScopeResponse, "v")}, []Action{NewUnsetVar(ScopeProcess, "v"), NewUnsetVar(ScopeSession, "v"), NewUnsetVar(ScopeTransaction, "v"), NewUnsetVar(ScopeRequest, "v"), NewUnsetVar(ScopeResponse, "v")}, "", nil},
		{"ShouldRefuseOneByteAboveLimit", []Action{text(242)}, []Action{}, `frame is too big: the answer has 257 bytes with "v", which exceeds the 256 byte maximum`, ErrFrameTooBig},
		{"ShouldKeepActionsBeforeTheOneThatExceeds", []Action{text(100), text(200)}, []Action{text(100)}, `frame is too big: the answer has 321 bytes with "v", which exceeds the 256 byte maximum`, ErrFrameTooBig},
		{"ShouldAddNothingAfterOneThatExceeds", []Action{text(100), text(200), text(1)}, []Action{text(100)}, `frame is too big: the answer has 321 bytes with "v", which exceeds the 256 byte maximum`, ErrFrameTooBig},
		{"ShouldRefuseUnsetThatExceeds", []Action{text(238), NewUnsetVar(ScopeSession, "old")}, []Action{text(238)}, `frame is too big: the answer has 259 bytes with "old", which exceeds the 256 byte maximum`, ErrFrameTooBig},
		{"ShouldRefuseUnknownScope", []Action{text(1), {Type: ActionSetVar, Scope: 5, Name: "v"}, text(2)}, []Action{text(1)}, "malformed action: unknown scope 5", ErrMalformedAction},
		{"ShouldRefuseUnknownScopeOfUnset", []Action{{Type: ActionUnsetVar, Scope: 0xff, Name: "v"}}, []Action{}, "malformed action: unknown scope 255", ErrMalformedAction},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := newActions([]byte{0xAA, 0xBB}, notify{streamID: 7, frameID: 9}, 256)

			addActions(&actual, tc.have...)

			if tc.err == "" {
				require.NoError(t, actual.Err())
			} else {
				require.EqualError(t, actual.Err(), tc.err)
				assert.ErrorIs(t, actual.Err(), tc.is)
			}

			assert.Equal(t, len(tc.expected), actual.Len())
			assert.Equal(t, tc.expected, slices.AppendSeq([]Action{}, actual.All()))

			f := frame.NewFrame()

			f.Type = frame.TypeAgentAck
			f.StreamID = 7
			f.FrameID = 9
			f.Payload = encodeActions(tc.expected...)

			expected, err := f.AppendBinary(nil)
			require.NoError(t, err)

			assert.LessOrEqual(t, f.Len, uint32(256))
			assert.Equal(t, expected, actual.ack())
		})
	}
}

func TestActionsReset(t *testing.T) {
	testCases := []struct {
		name string
		have []Action
	}{
		{"ShouldRemoveActions", []Action{NewSetVar(ScopeTransaction, "allow", true), NewUnsetVar(ScopeSession, "old")}},
		{"ShouldRemoveErrorOfSize", []Action{NewSetVar(ScopeTransaction, "allow", true), NewSetVar(ScopeTransaction, "v", strings.Repeat("a", 300))}},
		{"ShouldRemoveErrorOfScope", []Action{{Type: ActionSetVar, Scope: 9, Name: "v"}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := newActions(nil, notify{streamID: 1, frameID: 1}, 256)

			addActions(&actual, tc.have...)

			actual.Reset()

			require.NoError(t, actual.Err())
			assert.Zero(t, actual.Len())
			assert.Empty(t, slices.Collect(actual.All()))

			actual.SetVar(ScopeTransaction, "allow", false)

			require.NoError(t, actual.Err())
			assert.Equal(t, []Action{NewSetVar(ScopeTransaction, "allow", false)}, slices.Collect(actual.All()))
		})
	}
}

func TestActionsZeroValue(t *testing.T) {
	testCases := []struct {
		name string
		have int
	}{
		{"ShouldAddSmallValue", 1},
		{"ShouldAddValueAboveAnyFrame", frame.MaxFrameSize + 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var actual Actions

			expected := NewSetVar(ScopeTransaction, "v", strings.Repeat("a", tc.have))

			actual.SetVar(ScopeTransaction, "v", strings.Repeat("a", tc.have))
			actual.UnsetVar(ScopeSession, "old")

			require.NoError(t, actual.Err())
			assert.Equal(t, 2, actual.Len())
			assert.Equal(t, []Action{expected, NewUnsetVar(ScopeSession, "old")}, slices.Collect(actual.All()))

			encoded, err := actual.AppendBinary([]byte{0xAA})
			require.NoError(t, err)
			assert.Equal(t, append([]byte{0xAA}, encodeActions(expected, NewUnsetVar(ScopeSession, "old"))...), encoded)
		})
	}
}

func TestActionsAll(t *testing.T) {
	have := []Action{NewSetVar(ScopeTransaction, "a", int64(1)), NewUnsetVar(ScopeSession, "b"), NewSetVar(ScopeRequest, "c", "d")}

	testCases := []struct {
		name     string
		have     int
		expected []Action
	}{
		{"ShouldYieldAllInOrder", 3, have},
		{"ShouldStopWhenAsked", 2, have[:2]},
		{"ShouldStopAtFirst", 1, have[:1]},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var list Actions

			addActions(&list, have...)

			var actual []Action

			for action := range list.All() {
				if actual = append(actual, action); len(actual) == tc.have {
					break
				}
			}

			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestActionsUnmarshalBinary(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected []Action
		err      error
	}{
		{"ShouldDecodeEmptyList", nil, []Action{}, nil},
		{"ShouldDecodeActions", encodeActions(NewSetVar(ScopeTransaction, "allow", true), NewUnsetVar(ScopeSession, "old")), []Action{NewSetVar(ScopeTransaction, "allow", true), NewUnsetVar(ScopeSession, "old")}, nil},
		{"ShouldRefuseListCutShort", encodeActions(NewSetVar(ScopeTransaction, "allow", true))[:4], nil, ErrMalformedAction},
		{"ShouldRefuseUnknownScope", []byte{0x02, 0x02, 0x05, 0x01, 'v'}, nil, ErrMalformedAction},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var actual Actions

			actual.SetVar(ScopeTransaction, "before", true)

			have := slices.Clone(tc.have)

			err := actual.UnmarshalBinary(have)

			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				assert.Equal(t, 1, actual.Len())

				return
			}

			require.NoError(t, err)

			for i := range have {
				have[i] = 0xff
			}

			assert.Equal(t, len(tc.expected), actual.Len())
			assert.Equal(t, tc.expected, slices.AppendSeq([]Action{}, actual.All()))
		})
	}
}

func TestActionsAckLeavesTheListEmpty(t *testing.T) {
	actual := newActions(nil, notify{streamID: 1, frameID: 1}, 256)

	actual.SetVar(ScopeTransaction, "allow", true)

	ack := actual.ack()
	expected := slices.Clone(ack)

	assert.Zero(t, actual.Len())

	actual.SetVar(ScopeTransaction, "allow", false)

	assert.Equal(t, expected, ack)
	assert.Equal(t, []Action{NewSetVar(ScopeTransaction, "allow", false)}, slices.Collect(actual.All()))
}
