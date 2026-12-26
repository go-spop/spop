// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/internal/logtest"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorkerLogsDisconnect(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		message  string
		engine   string
		expected []string
	}{
		{"ShouldLogError", uint32(4), "reason", "", []string{`level=WARN msg="HAProxy closed the connection" remote=pipe status=4 message=reason`}},
		{"ShouldNotLogNormal", uint32(0), "reason", "", nil},
		{"ShouldEscapeMessage", uint32(4), "a\nb", "", []string{`level=WARN msg="HAProxy closed the connection" remote=pipe status=4 message="a\nb"`}},
		{"ShouldEscapeStatusCode", "4\n5", "reason", "", []string{`level=WARN msg="HAProxy closed the connection" remote=pipe status="4\n5" message=reason`}},
		{"ShouldLogEngine", uint32(4), "reason", "a\nb", []string{`level=WARN msg="HAProxy closed the connection" remote=pipe engine="a\nb" status=4 message=reason`}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn, server := net.Pipe()
			defer conn.Close()

			var log logtest.Recorder

			done := make(chan struct{})

			go func() {
				defer close(done)

				Handle(transport.NewConn(server), Config{Handler: func(context.Context, *request.Request) error { return nil }, Logger: log.Logger()})
			}()

			reader := bufio.NewReader(conn)

			hello := haproxyHello(t)
			defer frame.ReleaseFrame(hello)

			if tc.engine != "" {
				hello.KV.Add("engine-id", tc.engine)
			}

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
			assert.Equal(t, tc.expected, log.Lines())
		})
	}
}

func TestWorkerAnswersDisconnectBeforeItLogs(t *testing.T) {
	conn, server := net.Pipe()
	defer conn.Close()

	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	log := waitingHandler{make(chan struct{})}
	defer close(log.release)

	go Handle(transport.NewConn(server), Config{Handler: func(context.Context, *request.Request) error { return nil }, Logger: slog.New(log)})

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

type waitingHandler struct {
	release chan struct{}
}

func (h waitingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h waitingHandler) Handle(context.Context, slog.Record) error {
	<-h.release

	return nil
}

func (h waitingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h waitingHandler) WithGroup(string) slog.Handler { return h }
