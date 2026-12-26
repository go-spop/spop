// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorkerIdleTimeout(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected []frame.Type
	}{
		{"ShouldWaitForHandler", nil, []frame.Type{frame.TypeAgentAck, frame.TypeAgentDisconnect}},
		{"ShouldNotWaitInsideFrame", []byte{0x00, 0x00}, []frame.Type{frame.TypeAgentDisconnect}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				conn, server := net.Pipe()
				defer conn.Close()

				require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

				go Handle(transport.NewConn(server), Config{
					Handler: func(ctx context.Context, _ *request.Request) {
						select {
						case <-ctx.Done():
						case <-time.After(200 * time.Millisecond):
						}
					},
					Logger:   &recordingLogger{},
					Timeouts: Timeouts{Idle: 50 * time.Millisecond},
				})

				reader := bufio.NewReader(conn)

				hello := haproxyHello(t)
				defer frame.ReleaseFrame(hello)

				_, err := hello.Encode(conn)
				require.NoError(t, err)
				readAgentFrame(t, reader)

				writeNotify(t, conn, 1, 1)

				if tc.have != nil {
					_, err = conn.Write(tc.have)
					require.NoError(t, err)
				}

				for _, expected := range tc.expected {
					require.Equal(t, expected, readAgentFrame(t, reader).frameType)
				}

				assertConnectionClosed(t, conn, reader)
			})
		})
	}
}

func TestWorkerDoesNotLogItsOwnClose(t *testing.T) {
	conn, server := net.Pipe()
	defer conn.Close()

	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	var log recordingLogger

	done := make(chan struct{})

	go func() {
		defer close(done)

		Handle(transport.NewConn(server), Config{
			Handler: func(_ context.Context, r *request.Request) {
				r.Actions = append(r.Actions, action.NewSetVar(action.ScopeProcess, "answer", struct{}{}))
			},
			Logger: &log,
		})
	}()

	reader := bufio.NewReader(conn)

	hello := haproxyHello(t)
	defer frame.ReleaseFrame(hello)

	_, err := hello.Encode(conn)
	require.NoError(t, err)
	readAgentFrame(t, reader)

	writeNotify(t, conn, 1, 1)
	assert.Equal(t, frame.TypeAgentDisconnect, readAgentFrame(t, reader).frameType)

	<-done

	require.Len(t, log.lines, 1)
	assert.Contains(t, log.lines[0], "ack frame write failed")
}
