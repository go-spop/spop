// SPDX-FileCopyrightText: 2026 The go-spop Authors
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorkerLogsDisconnect(t *testing.T) {
	testCases := []struct {
		name     string
		have     uint32
		expected []string
	}{
		{"ShouldLogError", 4, []string{"HAProxy closed the connection: status code 4: reason"}},
		{"ShouldNotLogNormal", 0, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn, server := net.Pipe()
			defer conn.Close()

			var log recordingLogger

			done := make(chan struct{})

			go func() {
				defer close(done)

				Handle(transport.NewConn(server), Config{Handler: func(context.Context, *request.Request) {}, Logger: &log})
			}()

			reader := bufio.NewReader(conn)

			hello := haproxyHello(t)
			defer frame.ReleaseFrame(hello)

			_, err := hello.Encode(conn)
			require.NoError(t, err)
			readAgentFrame(t, reader)

			disconnect := frame.AcquireFrame()
			defer frame.ReleaseFrame(disconnect)

			disconnect.Type = frame.TypeHAProxyDisconnect
			disconnect.KV.Add("status-code", tc.have)
			disconnect.KV.Add("message", "reason")

			_, err = disconnect.Encode(conn)
			require.NoError(t, err)
			assert.Equal(t, frame.TypeAgentDisconnect, readAgentFrame(t, reader).frameType)

			<-done
			assert.Equal(t, tc.expected, log.lines)
		})
	}
}

type recordingLogger struct {
	lines []string
}

func (l *recordingLogger) Errorf(format string, args ...any) {
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}
