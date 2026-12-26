// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
)

func TestAgentFailedRequest(t *testing.T) {
	setStatus := func(_ context.Context, req *Request, _ error) {
		req.Actions.SetVar(ScopeTransaction, "status", int64(500))
	}

	testCases := []struct {
		name     string
		have     []Option
		expected []Action
	}{
		{"ShouldSetErrorByDefault", nil, []Action{NewSetVar(ScopeTransaction, "error", int64(355))}},
		{"ShouldSetErrorWithoutName", []Option{WithErrorVariable("")}, []Action{NewSetVar(ScopeTransaction, "error", int64(355))}},
		{"ShouldSetOtherVariable", []Option{WithErrorVariable("failed")}, []Action{NewSetVar(ScopeTransaction, "failed", int64(355))}},
		{"ShouldAddHandler", []Option{WithErrorHandler(setStatus)}, []Action{NewSetVar(ScopeTransaction, "error", int64(355)), NewSetVar(ScopeTransaction, "status", int64(500))}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a := NewAgent(func(context.Context, *Request) error { return errors.New("no such user") }, append([]Option{WithLogger(slog.New(slog.DiscardHandler))}, tc.have...)...)
			shutdownOnCleanup(t, a)

			addr, _ := serveOnAnEphemeralPort(t, a)
			conn, reader := dialAndHandshake(t, addr)
			sendNotify(t, conn)

			actual := frame.NewFrame()

			require.NoError(t, actual.Read(reader))
			assert.Equal(t, frame.TypeAgentAck, actual.Type)

			actions, err := actionsOf(actual)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, actions)
		})
	}
}
