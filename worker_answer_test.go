// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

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

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/logtest"
	"github.com/go-spop/spop/internal/transport"
)

func TestWorkerFailedRequest(t *testing.T) {
	tooBig := NewSetVar(ScopeTransaction, "url", strings.Repeat("a", 16384))
	unknown := Action{Type: 0x7f, Scope: ScopeTransaction, Name: "url"}
	small := NewSetVar(ScopeTransaction, "status", int64(500))
	errHandler := errors.New("no such user")

	failed := NewSetVar(ScopeTransaction, "error", int64(355))
	failedTooBig := NewSetVar(ScopeTransaction, "error", int64(259))
	other := NewSetVar(ScopeTransaction, "error", int64(1000))

	testCases := []struct {
		name     string
		have     Action
		err      error
		added    []Action
		expected Actions
		log      []string
	}{
		{"ShouldSetErrorVariable", small, errHandler, nil, Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldEscapeErrorInLog", small, errors.New("a\nb"), nil, Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="a\nb"`}},
		{"ShouldSetErrorVariableWhenTooBig", tooBig, nil, nil, Actions{failedTooBig}, []string{`level=ERROR msg="request failed" remote=pipe error="the answer can't be sent: frame is too big`}},
		{"ShouldSetErrorVariableWhenActionIsUnknown", unknown, nil, nil, Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="the answer can't be sent: unexpected action type`}},
		{"ShouldAddErrorHandler", small, errHandler, []Action{small}, Actions{failed, small}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldAddErrorHandlerWhenTooBig", tooBig, nil, []Action{small}, Actions{failedTooBig, small}, []string{`level=ERROR msg="request failed" remote=pipe error="the answer can't be sent: frame is too big`}},
		{"ShouldLetErrorHandlerChangeValue", small, errHandler, []Action{other}, Actions{failed, other}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerUnsets", small, errHandler, []Action{NewUnsetVar(ScopeTransaction, "error"), small}, Actions{failed, small}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerSetsNil", small, errHandler, []Action{small, NewSetVar(ScopeTransaction, "error", Value{})}, Actions{failed, small}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldLetErrorHandlerUnsetOthers", small, errHandler, []Action{NewUnsetVar(ScopeSession, "error"), NewUnsetVar(ScopeTransaction, "status")}, Actions{failed, NewUnsetVar(ScopeSession, "error"), NewUnsetVar(ScopeTransaction, "status")}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerIsTooBig", small, errHandler, []Action{tooBig}, Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`, `level=ERROR msg="the answer of the error handler was dropped" remote=pipe error="the answer can't be sent: frame is too big`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerActionIsUnknown", small, errHandler, []Action{unknown}, Actions{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`, `level=ERROR msg="the answer of the error handler was dropped" remote=pipe error="the answer can't be sent: unexpected action type`}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				conn, server := net.Pipe()
				defer conn.Close()

				var log logtest.Recorder

				waiting := make(chan struct{})
				config := connConfig{Logger: log.Logger(), Handler: func(_ context.Context, req *Request) error {
					if req.StreamID == 1 {
						<-waiting

						return nil
					}

					req.Actions = append(req.Actions, tc.have)

					return tc.err
				}}

				if tc.added != nil {
					config.ErrorHandler = func(_ context.Context, req *Request, err error) {
						assert.Empty(t, req.Actions)
						assert.Error(t, err)

						req.Actions = append(req.Actions, tc.added...)
					}
				}

				go serve(transport.NewConn(server), config)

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

				actions, err := actionsOf(actual)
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

func TestWorkerRecoversFromAPanic(t *testing.T) {
	errHandler := errors.New("no such user")
	small := NewSetVar(ScopeTransaction, "status", int64(500))
	failed := NewSetVar(ScopeTransaction, "error", int64(355))

	testCases := []struct {
		name     string
		have     any
		handler  bool
		added    any
		expected Actions
		value    any
		log      []string
	}{
		{"ShouldFailRequestOfPanic", "index out of range", false, nil, Actions{failed}, nil, []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: index out of range" stream=2 frame=5 stack="goroutine `}},
		{"ShouldFailRequestOfPanicWithError", errHandler, false, nil, Actions{failed}, nil, []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: no such user" stream=2 frame=5 stack="goroutine `}},
		{"ShouldGivePanicToErrorHandler", "index out of range", true, nil, Actions{failed, small}, "index out of range", []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: index out of range"`}},
		{"ShouldGivePanicWithErrorToErrorHandler", errHandler, true, nil, Actions{failed, small}, errHandler, []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: no such user"`}},
		{"ShouldDropAnswerOfErrorHandlerThatPanics", errHandler, true, "nil map", Actions{failed}, errHandler, []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: no such user"`, `level=ERROR msg="error handler failed" remote=pipe error="handler panicked: nil map" stream=2 frame=5 stack="goroutine `}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				conn, server := net.Pipe()
				defer conn.Close()

				var log logtest.Recorder

				config := connConfig{Logger: log.Logger(), Handler: func(_ context.Context, req *Request) error {
					if req.StreamID == 1 {
						return nil
					}

					req.Actions = append(req.Actions, small)

					panic(tc.have)
				}}

				var actual *PanicError

				if tc.handler {
					config.ErrorHandler = func(_ context.Context, req *Request, err error) {
						actual, _ = errors.AsType[*PanicError](err)

						req.Actions = append(req.Actions, small)

						if tc.added != nil {
							panic(tc.added)
						}
					}
				}

				go serve(transport.NewConn(server), config)

				reader := bufio.NewReader(conn)

				hello := haproxyHello(t)

				_, err := hello.Encode(conn)
				require.NoError(t, err)
				readAgentFrame(t, reader)

				writeNotify(t, conn, 2, 5)

				ack := frame.NewFrame()

				require.NoError(t, ack.Read(reader))
				assert.Equal(t, frame.TypeAgentAck, ack.Type)
				assert.Equal(t, uint64(2), ack.StreamID)
				assert.Equal(t, uint64(5), ack.FrameID)

				actions, err := actionsOf(ack)
				require.NoError(t, err)
				assert.Equal(t, tc.expected, actions)

				writeNotify(t, conn, 1, 1)

				next := readAck(t, reader)
				assert.Equal(t, uint64(1), next.streamID)

				if tc.handler {
					require.NotNil(t, actual)
					assert.Equal(t, tc.value, actual.Value)
					assert.Contains(t, string(actual.Stack), "TestWorkerRecoversFromAPanic")

					if expected, ok := tc.value.(error); ok {
						assert.ErrorIs(t, actual, expected)
					}
				}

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

func TestWorkerAnswersWhenTheErrorPanics(t *testing.T) {
	testCases := []struct {
		name string
		have Handler
	}{
		{"ShouldFailRequestOfReturnedError", func(context.Context, *Request) error { return (*brokenError)(nil) }},
		{"ShouldFailRequestOfPanicWithError", func(context.Context, *Request) error { panic((*brokenError)(nil)) }},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				conn, server := net.Pipe()
				defer conn.Close()

				var log logtest.Recorder

				go serve(transport.NewConn(server), connConfig{Logger: log.Logger(), Handler: tc.have})

				reader := bufio.NewReader(conn)

				hello := haproxyHello(t)

				_, err := hello.Encode(conn)
				require.NoError(t, err)
				readAgentFrame(t, reader)

				writeNotify(t, conn, 2, 5)

				ack := frame.NewFrame()

				require.NoError(t, ack.Read(reader))
				require.Equal(t, frame.TypeAgentAck, ack.Type)

				actual, err := actionsOf(ack)
				require.NoError(t, err)
				assert.Equal(t, Actions{NewSetVar(ScopeTransaction, "error", int64(355))}, actual)
				assert.Len(t, log.Lines(), 1)
			})
		})
	}
}

type brokenError struct{ err error }

func (e *brokenError) Error() string { return e.err.Error() }

func (e *brokenError) Unwrap() error { return e.err }

func (e *brokenError) As(any) bool { return e.err != nil }

func TestWorkerDisconnectsWithoutErrorVariable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn, server := net.Pipe()
		defer conn.Close()

		go serve(transport.NewConn(server), connConfig{
			Handler:       func(context.Context, *Request) error { return errors.New("no such user") },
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
