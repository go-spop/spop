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
	unknown := Action{Type: ActionSetVar, Scope: 0x7f, Name: "url"}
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
		expected []Action
		log      []string
	}{
		{"ShouldSetErrorVariable", small, errHandler, nil, []Action{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldEscapeErrorInLog", small, errors.New("a\nb"), nil, []Action{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="a\nb"`}},
		{"ShouldSetErrorVariableWhenTooBig", tooBig, nil, nil, []Action{failedTooBig}, []string{`level=ERROR msg="request failed" remote=pipe error="frame is too big: the answer has`}},
		{"ShouldSetErrorVariableWhenActionIsUnknown", unknown, nil, nil, []Action{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="malformed action: unknown scope 127`}},
		{"ShouldAddErrorHandler", small, errHandler, []Action{small}, []Action{failed, small}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldAddErrorHandlerWhenTooBig", tooBig, nil, []Action{small}, []Action{failedTooBig, small}, []string{`level=ERROR msg="request failed" remote=pipe error="frame is too big: the answer has`}},
		{"ShouldLetErrorHandlerChangeValue", small, errHandler, []Action{other}, []Action{failed, other}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerUnsets", small, errHandler, []Action{NewUnsetVar(ScopeTransaction, "error"), small}, []Action{failed, small}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerSetsNil", small, errHandler, []Action{small, NewSetVar(ScopeTransaction, "error", Value{})}, []Action{failed, small}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldLetErrorHandlerUnsetOthers", small, errHandler, []Action{NewUnsetVar(ScopeSession, "error"), NewUnsetVar(ScopeTransaction, "status")}, []Action{failed, NewUnsetVar(ScopeSession, "error"), NewUnsetVar(ScopeTransaction, "status")}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerIsTooBig", small, errHandler, []Action{tooBig}, []Action{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`, `level=ERROR msg="the answer of the error handler was dropped" remote=pipe error="frame is too big: the answer has`}},
		{"ShouldKeepErrorVariableWhenErrorHandlerActionIsUnknown", small, errHandler, []Action{unknown}, []Action{failed}, []string{`level=ERROR msg="request failed" remote=pipe error="no such user"`, `level=ERROR msg="the answer of the error handler was dropped" remote=pipe error="malformed action: unknown scope 127`}},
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

					addActions(&req.Actions, tc.have)

					return tc.err
				}}

				if tc.added != nil {
					config.ErrorHandler = func(_ context.Context, req *Request, err error) {
						assert.Equal(t, 1, req.Actions.Len())
						assert.Error(t, err)

						addActions(&req.Actions, tc.added...)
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

func TestWorkerKeepsTheFrameOfAnAnswer(t *testing.T) {
	errHandler := errors.New("no such user")
	small := NewSetVar(ScopeTransaction, "status", int64(500))
	other := NewSetVar(ScopeTransaction, "other", int64(355))
	failed := NewSetVar(ScopeTransaction, "error", int64(355))
	failedTooBig := NewSetVar(ScopeTransaction, "error", int64(259))
	unset := NewUnsetVar(ScopeTransaction, "error")

	replace := func(actions ...Action) func(req *Request) {
		return func(req *Request) {
			var list Actions

			addActions(&list, actions...)

			req.Actions = list
		}
	}

	unmarshal := func(actions ...Action) func(req *Request) {
		return func(req *Request) {
			var list Actions

			addActions(&list, actions...)

			buf, err := list.AppendBinary(nil)
			assert.NoError(t, err)

			_ = req.Actions.UnmarshalBinary(buf)
		}
	}

	reset := func(actions ...Action) func(req *Request) {
		return func(req *Request) {
			req.Actions.Reset()

			addActions(&req.Actions, actions...)
		}
	}

	large := NewSetVar(ScopeTransaction, "url", strings.Repeat("a", 20000))

	testCases := []struct {
		name     string
		have     func(req *Request)
		added    func(req *Request)
		panics   bool
		expected []Action
	}{
		{"ShouldAnswerWithEmptyList", replace(), nil, false, []Action{}},
		{"ShouldAnswerWithOtherList", replace(small), nil, false, []Action{small}},
		{"ShouldAnswerWithListOfOtherFrame", func(req *Request) {
			req.Actions = newActions(nil, notify{streamID: 9, frameID: 9}, frame.MaxFrameSize)
			addActions(&req.Actions, small)
		}, nil, false, []Action{small}},
		{"ShouldRefuseOtherListAboveTheLimit", replace(large), nil, false, []Action{failedTooBig}},
		{"ShouldFailRequestOfOtherListWithError", replace(NewSetVar(Scope(127), "status", int64(500))), nil, false, []Action{failed}},
		{"ShouldAnswerWithEmptyUnmarshalledList", unmarshal(), nil, false, []Action{}},
		{"ShouldAnswerWithUnmarshalledList", unmarshal(small), nil, false, []Action{small}},
		{"ShouldRefuseUnmarshalledListAboveTheLimit", unmarshal(large), nil, false, []Action{failedTooBig}},
		{"ShouldIgnoreOtherIdentifiers", func(req *Request) { req.StreamID, req.FrameID = 7, 7 }, nil, false, []Action{}},
		{"ShouldKeepErrorVariableWhenErrorHandlerResets", nil, reset(), false, []Action{failed}},
		{"ShouldKeepErrorVariableWhenErrorHandlerResetsAndAdds", nil, reset(small), false, []Action{failed, small}},
		{"ShouldKeepErrorVariableWhenErrorHandlerReplaces", nil, replace(small, unset), false, []Action{failed, small}},
		{"ShouldKeepErrorVariableWhenErrorHandlerUnmarshals", nil, unmarshal(unset, small), false, []Action{failed, small}},
		{"ShouldKeepErrorVariableWhenErrorHandlerReplacesAboveTheLimit", nil, replace(large), false, []Action{failed}},
		{"ShouldKeepErrorVariableWhenErrorHandlerResetsAndPanics", nil, reset(other), true, []Action{failed}},
		{"ShouldKeepErrorVariableWhenErrorHandlerReplacesAndPanics", nil, replace(other), true, []Action{failed}},
		{"ShouldKeepErrorVariableWhenErrorHandlerIsTooBigAfterReset", nil, reset(other, large), false, []Action{failed}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				conn, server := net.Pipe()
				defer conn.Close()

				config := connConfig{Logger: slog.New(slog.DiscardHandler), Handler: func(_ context.Context, req *Request) error {
					if tc.have == nil {
						return errHandler
					}

					tc.have(req)

					return nil
				}}

				if tc.added != nil {
					config.ErrorHandler = func(_ context.Context, req *Request, _ error) {
						tc.added(req)

						if tc.panics {
							panic("nil map")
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

				actual, err := actionsOf(ack)
				require.NoError(t, err)
				assert.Equal(t, tc.expected, actual)
			})
		})
	}
}

func TestWorkerKeepsTheErrorVariableFromAnEarlierCopy(t *testing.T) {
	failed := NewSetVar(ScopeTransaction, "error", int64(355))
	other := NewSetVar(ScopeTransaction, "other", int64(355))

	client, w := newObservedWorker(t)

	var kept Actions

	w.errorVariable = "error"
	w.handler = func(_ context.Context, req *Request) error {
		kept = req.Actions

		return errors.New("no such user")
	}
	w.errorHandler = func(context.Context, *Request, error) { addActions(&kept, other) }

	req := &Request{Actions: newActions(make([]byte, 0, 256), notify{streamID: 2, frameID: 5}, frame.MaxFrameSize)}

	require.NoError(t, w.answer(req))

	ack := frame.NewFrame()

	require.NoError(t, ack.Read(client))

	actual, err := actionsOf(ack)
	require.NoError(t, err)
	assert.Equal(t, []Action{failed, other}, actual)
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
		expected []Action
		value    any
		log      []string
	}{
		{"ShouldFailRequestOfPanic", "index out of range", false, nil, []Action{failed}, nil, []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: index out of range" stream=2 frame=5 stack="goroutine `}},
		{"ShouldFailRequestOfPanicWithError", errHandler, false, nil, []Action{failed}, nil, []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: no such user" stream=2 frame=5 stack="goroutine `}},
		{"ShouldGivePanicToErrorHandler", "index out of range", true, nil, []Action{failed, small}, "index out of range", []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: index out of range"`}},
		{"ShouldGivePanicWithErrorToErrorHandler", errHandler, true, nil, []Action{failed, small}, errHandler, []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: no such user"`}},
		{"ShouldDropAnswerOfErrorHandlerThatPanics", errHandler, true, "nil map", []Action{failed}, errHandler, []string{`level=ERROR msg="request failed" remote=pipe error="handler panicked: no such user"`, `level=ERROR msg="error handler failed" remote=pipe error="handler panicked: nil map" stream=2 frame=5 stack="goroutine `}},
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

					addActions(&req.Actions, small)

					panic(tc.have)
				}}

				var actual *PanicError

				if tc.handler {
					config.ErrorHandler = func(_ context.Context, req *Request, err error) {
						actual, _ = errors.AsType[*PanicError](err)

						addActions(&req.Actions, small)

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
				assert.Equal(t, []Action{NewSetVar(ScopeTransaction, "error", int64(355))}, actual)
				assert.Len(t, log.Lines(), 1)
			})
		})
	}
}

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

type brokenError struct{ err error }

func (e *brokenError) Error() string { return e.err.Error() }

func (e *brokenError) Unwrap() error { return e.err }

func (e *brokenError) As(any) bool { return e.err != nil }
