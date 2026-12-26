// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package client

import (
	"net"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/internal/frametest"
	"github.com/go-spop/spop/message"
)

func TestClientMaxFrameSize(t *testing.T) {
	// Section 3.2.5: the value of the agent must be lower or equal, and is used for all subsequent frames.
	testCases := []struct {
		name     string
		options  []Option
		agreed   any
		argument int
		ack      int
		init     error
		expected error
	}{
		{"ShouldSendUpToMaximum", nil, uint32(300), 282, 0, nil, nil},
		{"ShouldNotSendMoreThanMaximum", nil, uint32(300), 283, 0, nil, frame.ErrFrameTooBig},
		{"ShouldNotReadMoreThanMaximum", nil, uint32(300), 1, 400, nil, frame.ErrFrameTooBig},
		{"ShouldRefuseMoreThanOffered", nil, uint32(16385), 0, 0, ErrMaxFrameSize, nil},
		{"ShouldRefuseZero", nil, uint32(0), 0, 0, ErrMaxFrameSize, nil},
		{"ShouldRefuseLessThanMinimum", nil, uint32(255), 0, 0, ErrMaxFrameSize, nil},
		{"ShouldAcceptMinimum", nil, uint32(256), 238, 0, nil, nil},
		{"ShouldRefuseOtherType", nil, "300", 0, 0, ErrMaxFrameSize, nil},
		{"ShouldRefuseOtherInteger", nil, uint64(300), 0, 0, ErrMaxFrameSize, nil},
		{"ShouldAcceptOtherInteger", []Option{WithAnyInteger()}, uint64(300), 282, 0, nil, nil},
		{"ShouldKeepToOtherInteger", []Option{WithAnyInteger()}, int64(300), 283, 0, nil, frame.ErrFrameTooBig},
		{"ShouldRefuseNegativeInteger", []Option{WithAnyInteger()}, int32(-1), 0, 0, ErrMaxFrameSize, nil},
		{"ShouldRefuseTextAsInteger", []Option{WithAnyInteger()}, "300", 0, 0, ErrMaxFrameSize, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn, server := net.Pipe()
			defer conn.Close()

			go func() {
				defer server.Close()

				f := frame.NewFrame()
				if !assert.NoError(t, f.Read(server)) {
					return
				}

				hello := frame.NewFrame()
				hello.Type = frame.TypeAgentHello
				frametest.Add(hello, "version", "2.0")
				frametest.Add(hello, "max-frame-size", tc.agreed)
				frametest.Add(hello, "capabilities", "")

				if _, err := hello.Encode(server); !assert.NoError(t, err) {
					return
				}

				if f.Read(server) != nil {
					return
				}

				ack := frame.NewFrame()
				ack.Type = frame.TypeAgentAck
				ack.StreamID, ack.FrameID = 1, 1

				if tc.ack > 0 {
					frametest.SetActions(ack, action.Actions{action.NewSetVar(action.ScopeTransaction, "v", strings.Repeat("a", tc.ack))})
				}

				_, _ = ack.Encode(server)
			}()

			c := NewClient(conn, tc.options...)
			require.ErrorIs(t, c.Init(), tc.init)

			if tc.init != nil {
				return
			}

			messages := message.NewMessages()
			messages.Add("echo").KV.Add("v", strings.Repeat("a", tc.argument))

			_, err := c.Send(1, 1, messages)
			assert.ErrorIs(t, err, tc.expected)
		})
	}
}
