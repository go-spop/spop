// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
)

func TestWorkerAgentHelloForcesZeroIdentifiers(t *testing.T) {
	conn := startWorker(t)
	reader := bufio.NewReader(conn)

	hello := helloWith(t,
		kvItem{"supported-versions", "2.0"},
		kvItem{"max-frame-size", uint32(16384)},
		kvItem{"capabilities", "pipelining"},
	)

	hello.StreamID = 42
	hello.FrameID = 99

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	actual := readAgentFrame(t, reader)

	require.Equal(t, frame.TypeAgentHello, actual.frameType)

	assert.Equal(t, uint64(0), actual.streamID)
	assert.Equal(t, uint64(0), actual.frameID)
}

func TestWorkerAcksWithTheIdentifiersOfTheNotify(t *testing.T) {
	conn := startWorkerWith(t, func(_ context.Context, req *Request) error {
		req.StreamID, req.FrameID = 1, 2

		return nil
	})
	reader := bufio.NewReader(conn)

	_, err := haproxyHello(t).Encode(conn)
	require.NoError(t, err)
	readAgentFrame(t, reader)

	writeNotify(t, conn, 7, 9)

	actual := readAck(t, reader)
	assert.Equal(t, uint64(7), actual.streamID)
	assert.Equal(t, uint64(9), actual.frameID)
}

func TestWorkerKeepsMessagesWhenTheNextFrameIsRead(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	seen := make(chan []byte, 2)

	conn := startWorkerWith(t, func(_ context.Context, req *Request) error {
		m, ok := req.Messages.Get("check")
		if !ok {
			return errors.New("no check message")
		}

		entered <- struct{}{}

		<-release

		data, err := m.Args.GetAs[[]byte]("data")
		seen <- data

		return err
	})
	reader := bufio.NewReader(conn)

	_, err := haproxyHello(t).Encode(conn)
	require.NoError(t, err)
	readAgentFrame(t, reader)

	for i, data := range []string{"first", "other"} {
		messages := NewMessages()
		messages.Add("check").Args.Add("data", []byte(data))

		notify := frame.NewFrame()
		notify.Type = frame.TypeNotify
		notify.StreamID = uint64(i + 1)
		setMessages(notify, messages)

		_, err = notify.Encode(conn)
		require.NoError(t, err)

		<-entered
	}

	close(release)

	assert.ElementsMatch(t, [][]byte{[]byte("first"), []byte("other")}, [][]byte{<-seen, <-seen})

	readAck(t, reader)
	readAck(t, reader)
}
