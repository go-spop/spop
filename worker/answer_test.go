// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/internal/frametest"
	"github.com/go-spop/spop/internal/logtest"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorkerFailedRequest(t *testing.T) {
	tooBig := action.NewSetVar(action.ScopeTransaction, "url", strings.Repeat("a", 16384))
	unsupported := action.NewSetVar(action.ScopeTransaction, "url", struct{}{})
	small := action.NewSetVar(action.ScopeTransaction, "status", int64(500))
	errHandler := errors.New("no such user")

	failed := action.NewSetVar(action.ScopeTransaction, "error", int64(355))
	failedTooBig := action.NewSetVar(action.ScopeTransaction, "error", int64(259))
	other := action.NewSetVar(action.ScopeTransaction, "error", int64(1000))

	testCases := []struct {
		name     string
		have     action.Action
		err      error
		added    []action.Action
		expected action.Actions
		log      []string
	}{
		{"ShouldSetErrorVariable", small, errHandler, nil, action.Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldEscapeErrorInLog", small, errors.New("a\nb"), nil, action.Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="a\nb"`}},
		{"ShouldSetErrorVariableWhenTooBig", tooBig, nil, nil, action.Actions{failedTooBig}, []string{`level=ERROR msg="request failed" remote=pipe error="the answer can't be sent: frame is too big`}},
		{"ShouldSetErrorVariableWhenUnsupported", unsupported, nil, nil, action.Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="the answer can't be sent: type not supported`}},
		{"ShouldAddErrorHandler", small, errHandler, []action.Action{small}, action.Actions{failed, small}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldAddErrorHandlerWhenTooBig", tooBig, nil, []action.Action{small}, action.Actions{failedTooBig, small}, []string{`level=ERROR msg="request failed" remote=pipe error="the answer can't be sent: frame is too big`}},
		{"ShouldLetErrorHandlerChangeValue", small, errHandler, []action.Action{other}, action.Actions{failed, other}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerUnsets", small, errHandler, []action.Action{action.NewUnsetVar(action.ScopeTransaction, "error"), small}, action.Actions{failed, small}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerSetsNil", small, errHandler, []action.Action{small, action.NewSetVar(action.ScopeTransaction, "error", nil)}, action.Actions{failed, small}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldLetErrorHandlerUnsetOthers", small, errHandler, []action.Action{action.NewUnsetVar(action.ScopeSession, "error"), action.NewUnsetVar(action.ScopeTransaction, "status")}, action.Actions{failed, action.NewUnsetVar(action.ScopeSession, "error"), action.NewUnsetVar(action.ScopeTransaction, "status")}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerIsTooBig", small, errHandler, []action.Action{tooBig}, action.Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`, `level=ERROR msg="the answer of the error handler was dropped" remote=pipe error="the answer can't be sent: frame is too big`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerIsUnsupported", small, errHandler, []action.Action{unsupported}, action.Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`, `level=ERROR msg="the answer of the error handler was dropped" remote=pipe error="the answer can't be sent: type not supported`}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				conn, server := net.Pipe()
				defer conn.Close()

				var log logtest.Recorder

				waiting := make(chan struct{})
				config := Config{Logger: log.Logger(), Handler: func(_ context.Context, req *request.Request) error {
					if req.StreamID == 1 {
						<-waiting

						return nil
					}

					req.Actions = append(req.Actions, tc.have)

					return tc.err
				}}

				if tc.added != nil {
					config.ErrorHandler = func(_ context.Context, req *request.Request, err error) {
						assert.Empty(t, req.Actions)
						assert.Error(t, err)

						req.Actions = append(req.Actions, tc.added...)
					}
				}

				go Handle(transport.NewConn(server), config)

				reader := bufio.NewReader(conn)

				hello := haproxyHello(t)

				_, err := hello.Encode(conn)
				require.NoError(t, err)
				readAgentFrame(t, reader)

				writeNotify(t, conn, 1, 1)
				writeNotify(t, conn, 2, 5)

				actual := frame.NewFrame()

				require.NoError(t, actual.Read(reader))
				assert.Equal(t, frame.TypeAgentAck, actual.Type)
				assert.Equal(t, uint64(2), actual.StreamID)
				assert.Equal(t, uint64(5), actual.FrameID)

				actions, err := frametest.Actions(actual)
				require.NoError(t, err)
				assert.Equal(t, tc.expected, actions)

				close(waiting)

				waited := readAck(t, reader)
				assert.Equal(t, uint64(1), waited.streamID)

				synctest.Wait()

				lines := log.Lines()
				require.Len(t, lines, len(tc.log))

				for i, expected := range tc.log {
					assert.Contains(t, lines[i], expected)
				}
			})
		})
	}
}

func TestWorkerDisconnectsWithoutErrorVariable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn, server := net.Pipe()
		defer conn.Close()

		go Handle(transport.NewConn(server), Config{
			Handler:       func(context.Context, *request.Request) error { return errors.New("no such user") },
			ErrorVariable: strings.Repeat("a", 16384),
			Logger:        slog.New(slog.DiscardHandler),
		})

		reader := bufio.NewReader(conn)

		hello := haproxyHello(t)

		_, err := hello.Encode(conn)
		require.NoError(t, err)
		readAgentFrame(t, reader)

		writeNotify(t, conn, 1, 1)

		assert.Equal(t, frame.TypeAgentDisconnect, readAgentFrame(t, reader).frameType)
	})
}
