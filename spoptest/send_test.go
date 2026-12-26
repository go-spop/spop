// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/frametest"
)

func TestClientSend(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected []spop.Action
	}{
		{
			"ShouldReturnActions",
			"john",
			[]spop.Action{
				spop.NewSetVar(spop.ScopeTransaction, "user", "john"),
				spop.NewUnsetVar(spop.ScopeSession, "old"),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn := connect(t, func(_ context.Context, req *spop.Request) error {
				m, ok := req.Messages.Get("auth")
				if !assert.True(t, ok) {
					return errors.New("no auth message")
				}

				cookie, _ := m.Args.Get("cookie")
				assert.Equal(t, "session=1", cookie.Any())

				req.Actions.SetVar(spop.ScopeTransaction, "user", frametest.Value(tc.have))
				req.Actions.UnsetVar(spop.ScopeSession, "old")

				return nil
			})

			c := NewClient(conn)
			require.NoError(t, c.Hello(t.Context()))

			var messages spop.Messages

			messages.Add("auth").Args.Add("cookie", "session=1")

			actual, err := c.Send(t.Context(), 542, 3, messages)

			assert.Equal(t, tc.expected, actual)

			require.NoError(t, err)
			require.NoError(t, c.Disconnect(t.Context()))
		})
	}
}

func TestClientSendTakesNilForNoMessages(t *testing.T) {
	conn := connect(t, func(_ context.Context, req *spop.Request) error {
		assert.Empty(t, req.Messages)

		req.Actions.SetVar(spop.ScopeTransaction, "seen", true)

		return nil
	})

	c := NewClient(conn)
	require.NoError(t, c.Hello(t.Context()))

	actual, err := c.Send(t.Context(), 1, 1, nil)

	require.NoError(t, err)
	assert.Equal(t, []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "seen", true)}, actual)
	require.NoError(t, c.Disconnect(t.Context()))
}

func TestClientSendReportsAnAgentDisconnect(t *testing.T) {
	c, agent := newTestClient(t)

	go func() {
		read(t, agent)

		reply := frame.NewFrame()
		reply.Type = frame.TypeAgentDisconnect
		frametest.Add(reply, "status-code", uint32(99))
		frametest.Add(reply, "message", "no such user")

		_, err := reply.Encode(agent)
		assert.NoError(t, err)
	}()

	actual, err := c.Send(t.Context(), 542, 3, nil)

	assert.Nil(t, actual)
	assert.Equal(t, &spop.DisconnectError{Status: spop.StatusUnknown, Message: "no such user"}, err)
}
