// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package request

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
)

func TestRequestCheck(t *testing.T) {
	testCases := []struct {
		name     string
		have     int
		expected error
	}{
		{"ShouldAcceptNoActions", -1, nil},
		{"ShouldAcceptSmall", 1, nil},
		{"ShouldAcceptExactlyTheMaximum", 239, nil},
		{"ShouldRefuseOneMore", 240, frame.ErrFrameTooBig},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := AcquireRequest()
			defer ReleaseRequest(req)

			req.StreamID, req.FrameID, req.MaxFrameSize = 1, 1, 256

			if tc.have >= 0 {
				req.Actions.SetVar(action.ScopeTransaction, "url", strings.Repeat("a", tc.have))
			}

			assert.ErrorIs(t, req.Check(), tc.expected)
		})
	}
}

func TestRequestCheckRefusesUnsupportedType(t *testing.T) {
	req := AcquireRequest()
	defer ReleaseRequest(req)

	req.MaxFrameSize = 256
	req.Actions = append(req.Actions, action.NewSetVar(action.ScopeTransaction, "answer", struct{}{}))

	err := req.Check()

	require.Error(t, err)
	assert.NotErrorIs(t, err, frame.ErrFrameTooBig)
}

func TestRequestResetClearsMaxFrameSize(t *testing.T) {
	req := AcquireRequest()
	req.MaxFrameSize = 256

	req.Reset()

	assert.Zero(t, req.MaxFrameSize)
}
