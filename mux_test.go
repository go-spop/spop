// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMuxHandle(t *testing.T) {
	errHandler := errors.New("no such user")

	testCases := []struct {
		name     string
		have     []string
		handlers []string
		failing  string
		other    bool
		expected []string
		err      string
		is       error
	}{
		{"ShouldCallHandlerOfMessage", []string{"check-request"}, []string{"check-request"}, "", false, []string{"check-request"}, "", nil},
		{"ShouldCallHandlerOfEachMessageInOrder", []string{"check-response", "check-request"}, []string{"check-request", "check-response"}, "", false, []string{"check-response", "check-request"}, "", nil},
		{"ShouldCallHandlerForEachMessageOfSameName", []string{"check-request", "check-request"}, []string{"check-request"}, "", false, []string{"check-request", "check-request"}, "", nil},
		{"ShouldNotCallHandlerOfMessageThatIsNotThere", []string{"check-request"}, []string{"check-request", "check-response"}, "", false, []string{"check-request"}, "", nil},
		{"ShouldDoNothingWithoutMessages", nil, []string{"check-request"}, "", false, nil, "", nil},
		{"ShouldFailUnknownMessage", []string{"check-request", "log"}, []string{"check-request"}, "", false, []string{"check-request"}, `unknown message: "log"`, ErrUnknownMessage},
		{"ShouldFailUnknownMessageWithoutHandlers", []string{"log"}, nil, "", false, nil, `unknown message: "log"`, ErrUnknownMessage},
		{"ShouldCallOtherForUnknownMessage", []string{"check-request", "log"}, []string{"check-request"}, "", true, []string{"check-request", "other:log"}, "", nil},
		{"ShouldNotCallOtherForKnownMessage", []string{"check-request"}, []string{"check-request"}, "", true, []string{"check-request"}, "", nil},
		{"ShouldStopAtFirstError", []string{"check-request", "check-response"}, []string{"check-request", "check-response"}, "check-request", false, []string{"check-request"}, `message "check-request": no such user`, errHandler},
		{"ShouldReturnErrorOfLaterMessage", []string{"check-request", "check-response"}, []string{"check-request", "check-response"}, "check-response", false, []string{"check-request", "check-response"}, `message "check-response": no such user`, errHandler},
		{"ShouldReturnErrorOfOther", []string{"log"}, nil, "log", true, []string{"other:log"}, `message "log": no such user`, errHandler},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var actual []string

			handler := func(prefix string) MessageHandler {
				return func(_ context.Context, req *Request, message *Message) error {
					actual = append(actual, prefix+message.Name)

					if message.Name == tc.failing {
						return errHandler
					}

					req.Actions.SetVar(ScopeTransaction, message.Name, true)

					return nil
				}
			}

			mux := NewMux()

			for _, name := range tc.handlers {
				mux.Message(name, handler(""))
			}

			if tc.other {
				mux.Other(handler("other:"))
			}

			req := &Request{}

			for _, name := range tc.have {
				req.Messages.Add(name)
			}

			err := mux.Handle(t.Context(), req)

			assert.Equal(t, tc.expected, actual)

			if tc.err == "" {
				require.NoError(t, err)
				assert.Equal(t, len(tc.have), req.Actions.Len())

				return
			}

			require.EqualError(t, err, tc.err)
			assert.ErrorIs(t, err, tc.is)
		})
	}
}

func TestMuxPanics(t *testing.T) {
	handler := func(context.Context, *Request, *Message) error { return nil }

	testCases := []struct {
		name     string
		have     func(mux *Mux)
		expected string
	}{
		{"ShouldPanicWithoutName", func(mux *Mux) { mux.Message("", handler) }, "spop: message without a name"},
		{"ShouldPanicWithNilHandler", func(mux *Mux) { mux.Message("check-request", nil) }, "spop: nil handler for message check-request"},
		{"ShouldPanicWithSecondHandler", func(mux *Mux) {
			mux.Message("check-request", handler)
			mux.Message("check-request", handler)
		}, "spop: more than one handler for message check-request"},
		{"ShouldPanicWithNilOther", func(mux *Mux) { mux.Other(nil) }, "spop: nil handler for other messages"},
		{"ShouldPanicWithSecondOther", func(mux *Mux) {
			mux.Other(handler)
			mux.Other(handler)
		}, "spop: more than one handler for other messages"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.PanicsWithValue(t, tc.expected, func() { tc.have(NewMux()) })
		})
	}
}
