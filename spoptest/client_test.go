// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/frametest"
)

func TestClientInitAcceptsAnAgentHello(t *testing.T) {
	c, agent := newTestClient(t)

	replied := make(chan struct{})

	go func() {
		defer close(replied)

		read(t, agent)

		reply := frame.NewFrame()
		reply.Type = frame.TypeAgentHello
		frametest.Add(reply, "version", "2.0")
		frametest.Add(reply, "max-frame-size", uint32(16384))
		frametest.Add(reply, "capabilities", "pipelining")

		_, err := reply.Encode(agent)
		assert.NoError(t, err)
	}()

	require.NoError(t, c.Hello(t.Context()))

	<-replied
}

func TestClientInitReportsAnUnreadableReply(t *testing.T) {
	c, agent := newTestClient(t)

	go func() {
		read(t, agent)

		_, err := agent.Write([]byte{0x00, 0x00, 0x00, 0x06, 0x65, 0x00, 0x00, 0x00, 0x01, 0xff})
		assert.NoError(t, err)
	}()

	require.Error(t, c.Hello(t.Context()))
}

func TestClientNotifyReportsAnUnreadableReply(t *testing.T) {
	c, agent := newTestClient(t)

	go func() {
		read(t, agent)

		_, err := agent.Write([]byte{0x00, 0x00, 0x00, 0x08, 0x67, 0x00, 0x00, 0x00, 0x01, 0x07, 0x09, 0x7f})
		assert.NoError(t, err)
	}()

	require.Error(t, c.Notify(t.Context()))
}

func newTestClient(t *testing.T) (*Client, net.Conn) {
	t.Helper()

	clientConn, agent := net.Pipe()

	t.Cleanup(func() {
		clientConn.Close()
		agent.Close()
	})

	require.NoError(t, clientConn.SetDeadline(time.Now().Add(5*time.Second)))

	require.NoError(t, agent.SetDeadline(time.Now().Add(5*time.Second)))

	return NewClient(clientConn), agent
}

func read(t *testing.T, conn net.Conn) {
	t.Helper()

	f := frame.NewFrame()
	assert.NoError(t, f.Read(conn))
}
