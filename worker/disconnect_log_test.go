// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorkerLogsDisconnect(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		message  string
		expected []string
	}{
		{"ShouldLogError", uint32(4), "reason", []string{`HAProxy closed the connection: "status code 4: reason"`}},
		{"ShouldNotLogNormal", uint32(0), "reason", nil},
		{"ShouldEscapeMessage", uint32(4), "a\nb", []string{`HAProxy closed the connection: "status code 4: a\nb"`}},
		{"ShouldEscapeStatusCode", "4\n5", "reason", []string{`HAProxy closed the connection: "status code 4\n5: reason"`}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn, server := net.Pipe()
			defer conn.Close()

			var log recordingLogger

			done := make(chan struct{})

			go func() {
				defer close(done)

				Handle(transport.NewConn(server), Config{Handler: func(context.Context, *request.Request) error { return nil }, Logger: &log})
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
			disconnect.KV.Add("message", tc.message)

			_, err = disconnect.Encode(conn)
			require.NoError(t, err)
			assert.Equal(t, frame.TypeAgentDisconnect, readAgentFrame(t, reader).frameType)

			<-done
			assert.Equal(t, tc.expected, log.lines)
		})
	}
}

func TestWorkerAnswersDisconnectBeforeItLogs(t *testing.T) {
	conn, server := net.Pipe()
	defer conn.Close()

	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	log := waitingLogger{make(chan struct{})}
	defer close(log.release)

	go Handle(transport.NewConn(server), Config{Handler: func(context.Context, *request.Request) error { return nil }, Logger: log})

	reader := bufio.NewReader(conn)

	hello := haproxyHello(t)
	defer frame.ReleaseFrame(hello)

	_, err := hello.Encode(conn)
	require.NoError(t, err)
	readAgentFrame(t, reader)

	disconnect := frame.AcquireFrame()
	defer frame.ReleaseFrame(disconnect)

	disconnect.Type = frame.TypeHAProxyDisconnect
	disconnect.KV.Add("status-code", uint32(4))
	disconnect.KV.Add("message", "reason")

	_, err = disconnect.Encode(conn)
	require.NoError(t, err)
	assert.Equal(t, frame.TypeAgentDisconnect, readAgentFrame(t, reader).frameType)
}

type waitingLogger struct {
	release chan struct{}
}

func (l waitingLogger) Errorf(string, ...any) {
	<-l.release
}

type recordingLogger struct {
	lines []string
}

func (l *recordingLogger) Errorf(format string, args ...any) {
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}
