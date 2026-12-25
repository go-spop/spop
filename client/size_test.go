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

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/message"
)

func TestClientMaxFrameSize(t *testing.T) {
	// Section 3.2.5: the value of the agent must be lower or equal, and is used for all subsequent frames.
	testCases := []struct {
		name     string
		agreed   any
		argument int
		ack      int
		init     error
		expected error
	}{
		{"ShouldSendUpToMaximum", uint32(300), 282, 0, nil, nil},
		{"ShouldNotSendMoreThanMaximum", uint32(300), 283, 0, nil, frame.ErrFrameTooBig},
		{"ShouldNotReadMoreThanMaximum", uint32(300), 1, 400, nil, frame.ErrFrameTooBig},
		{"ShouldRefuseMoreThanOffered", uint32(16385), 0, 0, ErrMaxFrameSize, nil},
		{"ShouldRefuseZero", uint32(0), 0, 0, ErrMaxFrameSize, nil},
		{"ShouldRefuseOtherType", "300", 0, 0, ErrMaxFrameSize, nil},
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
				hello.KV.Add("version", "2.0")
				hello.KV.Add("max-frame-size", tc.agreed)
				hello.KV.Add("capabilities", "")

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
					ack.Actions.SetVar(2, "v", strings.Repeat("a", tc.ack))
				}

				_, _ = ack.Encode(server)
			}()

			c := NewClient(conn)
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
