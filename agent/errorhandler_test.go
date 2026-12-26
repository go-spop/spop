// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package agent

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/internal/frametest"
	"github.com/go-spop/spop/request"
)

func TestAgentFailedRequest(t *testing.T) {
	setStatus := func(_ context.Context, req *request.Request, _ error) {
		req.Actions.SetVar(action.ScopeTransaction, "status", int64(500))
	}

	testCases := []struct {
		name     string
		have     []Option
		expected action.Actions
	}{
		{"ShouldSetErrorByDefault", nil, action.Actions{action.NewSetVar(action.ScopeTransaction, "error", int64(355))}},
		{"ShouldSetErrorWithoutName", []Option{WithErrorVariable("")}, action.Actions{action.NewSetVar(action.ScopeTransaction, "error", int64(355))}},
		{"ShouldSetOtherVariable", []Option{WithErrorVariable("failed")}, action.Actions{action.NewSetVar(action.ScopeTransaction, "failed", int64(355))}},
		{"ShouldAddHandler", []Option{WithErrorHandler(setStatus)}, action.Actions{action.NewSetVar(action.ScopeTransaction, "error", int64(355)), action.NewSetVar(action.ScopeTransaction, "status", int64(500))}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a := New(func(context.Context, *request.Request) error { return errors.New("no such user") }, append([]Option{WithLogger(slog.New(slog.DiscardHandler))}, tc.have...)...)
			shutdownOnCleanup(t, a)

			addr, _ := serveOnAnEphemeralPort(t, a)
			conn, reader := dialAndHandshake(t, addr)
			sendNotify(t, conn)

			actual := frame.NewFrame()

			require.NoError(t, actual.Read(reader))
			assert.Equal(t, frame.TypeAgentAck, actual.Type)

			actions, err := frametest.Actions(actual)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, actions)
		})
	}
}
