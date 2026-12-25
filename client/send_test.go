// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package client

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/logger"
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
		err      error
	}{
		{
			"ShouldReturnActions",
			"john",
			action.Actions{
				action.NewSetVar(action.ScopeTransaction, "user", "john"),
				action.NewUnsetVar(action.ScopeSession, "old"),
			},
			nil,
		},
		{
			"ShouldReturnDisconnect",
			struct{}{},
			nil,
			&DisconnectError{99, "cannot marshal frame: type not supported for encode to TypedData: struct {}"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn, server := net.Pipe()
			defer conn.Close()

			// A worker that doesn't answer fails the test, instead of keeping it waiting.
			require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

			go worker.Handle(transport.NewConn(server), worker.Config{
				Handler: func(_ context.Context, req *request.Request) {
					m, err := req.Messages.GetByName("auth")
					if !assert.NoError(t, err) {
						return
					}

					cookie, _ := m.KV.Get("cookie")
					assert.Equal(t, "session=1", cookie)

					req.Actions = append(req.Actions, action.NewSetVar(action.ScopeTransaction, "user", tc.have))
					req.Actions.UnsetVar(action.ScopeSession, "old")
				},
				Logger: logger.NewNop(),
			})

			c := NewClient(conn)
			require.NoError(t, c.Init())

			messages := message.NewMessages()
			messages.Add("auth").KV.Add("cookie", "session=1")

			actual, err := c.Send(542, 3, messages)

			assert.Equal(t, tc.expected, actual)

			if tc.err != nil {
				assert.Equal(t, tc.err, err)

				return
			}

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
		Handler: func(_ context.Context, req *request.Request) {
			assert.Empty(t, *req.Messages)

			req.Actions.SetVar(action.ScopeTransaction, "seen", true)
		},
		Logger: logger.NewNop(),
	})

	c := NewClient(conn)
	require.NoError(t, c.Init())

	actual, err := c.Send(1, 1, nil)

	require.NoError(t, err)
	assert.Equal(t, action.Actions{action.NewSetVar(action.ScopeTransaction, "seen", true)}, actual)
	require.NoError(t, c.Stop())
}
