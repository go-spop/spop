// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package client

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/internal/frametest"
	"github.com/go-spop/spop/message"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
	"github.com/go-spop/spop/worker"
)

func TestClientSend(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected action.Actions
	}{
		{
			"ShouldReturnActions",
			"john",
			action.Actions{
				action.NewSetVar(action.ScopeTransaction, "user", "john"),
				action.NewUnsetVar(action.ScopeSession, "old"),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn, server := net.Pipe()
			defer conn.Close()

			// A worker that doesn't answer fails the test, instead of keeping it waiting.
			require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

			go worker.Handle(transport.NewConn(server), worker.Config{
				Handler: func(_ context.Context, req *request.Request) error {
					m, err := req.Messages.GetByName("auth")
					if !assert.NoError(t, err) {
						return err
					}

					cookie, _ := m.KV.Get("cookie")
					assert.Equal(t, "session=1", cookie)

					req.Actions = append(req.Actions, action.NewSetVar(action.ScopeTransaction, "user", tc.have))
					req.Actions.UnsetVar(action.ScopeSession, "old")

					return nil
				},
				Logger: slog.New(slog.DiscardHandler),
			})

			c := NewClient(conn)
			require.NoError(t, c.Init())

			messages := message.NewMessages()
			messages.Add("auth").KV.Add("cookie", "session=1")

			actual, err := c.Send(542, 3, messages)

			assert.Equal(t, tc.expected, actual)

			require.NoError(t, err)
			require.NoError(t, c.Stop())
		})
	}
}

func TestClientSendTakesNilForNoMessages(t *testing.T) {
	conn, server := net.Pipe()
	defer conn.Close()

	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	go worker.Handle(transport.NewConn(server), worker.Config{
		Handler: func(_ context.Context, req *request.Request) error {
			assert.Empty(t, *req.Messages)

			req.Actions.SetVar(action.ScopeTransaction, "seen", true)

			return nil
		},
		Logger: slog.New(slog.DiscardHandler),
	})

	c := NewClient(conn)
	require.NoError(t, c.Init())

	actual, err := c.Send(1, 1, nil)

	require.NoError(t, err)
	assert.Equal(t, action.Actions{action.NewSetVar(action.ScopeTransaction, "seen", true)}, actual)
	require.NoError(t, c.Stop())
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

	actual, err := c.Send(542, 3, message.NewMessages())

	assert.Nil(t, actual)
	assert.Equal(t, &DisconnectError{99, "no such user"}, err)
}
