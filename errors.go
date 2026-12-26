// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"errors"
	"fmt"

	"github.com/go-spop/spop/internal/frame"
)

// ErrFrameTooBig reports a frame that is larger than what the connection agreed on:
// one that HAProxy sent, or the answer of a handler.
var ErrFrameTooBig = frame.ErrFrameTooBig

// ErrShutdown is what Serve returns once Shutdown has been called, so a caller
// can tell a deliberate stop from a listener that broke. It is also the cause that
// the context of a handler is cancelled with when Shutdown stops waiting for it.
var ErrShutdown = errors.New("agent: shutdown")

// ErrConnectionClosed is the cause that the context of a handler is cancelled with
// when its connection ends before it has answered: HAProxy closed it, or it failed.
// The answer has nowhere to go. See [context.Cause].
var ErrConnectionClosed = errors.New("agent: connection closed")

// DisconnectError is why a connection ends, as a DISCONNECT frame says it (section
// 3.2.8 and 3.2.9): what the agent tells HAProxy, and for a client what an agent told
// it.
type DisconnectError struct {
	Status  Status
	Message string
}

// Error returns the message with the status.
func (e *DisconnectError) Error() string {
	return fmt.Sprintf("%s (status code %d)", e.Message, uint32(e.Status))
}

// PanicError is the error of a request whose handler panicked. The agent recovers
// from that, and the request fails as it does with any other error.
type PanicError struct {
	// Value is what the handler panicked with.
	Value any

	// Stack is the stack of the goroutine that panicked, as [debug.Stack] has it.
	Stack []byte
}

// Error returns what the handler panicked with, as text.
func (e *PanicError) Error() string {
	return fmt.Sprintf("handler panicked: %v", e.Value)
}

// Unwrap returns what the handler panicked with, if that is an error.
func (e *PanicError) Unwrap() error {
	err, _ := e.Value.(error)

	return err
}

// errAfterDisconnect reports a frame abandoned because this connection had
// already said goodbye. Not a failure to report to the peer: the peer has been
// told the connection is over, and this is the agent honouring that.
var errAfterDisconnect = errors.New("frame not sent: the AGENT-DISCONNECT has already gone out")

// errUnsendable reports a request that failed, and for which the variable for errors
// alone is larger than what the connection agreed on. Nothing was sent.
var errUnsendable = errors.New("the answer can't be sent")

// ErrMalformedAction reports a LIST-OF-ACTIONS that does not parse against
// section 3.4's grammar, and an action with a scope that section 3.4 doesn't have.
var ErrMalformedAction = errors.New("malformed action")

// ErrTooManyArguments reports a message with more arguments than NB-ARGS, which is
// one byte (section 3.2), can count.
var ErrTooManyArguments = errors.New("message has more than 255 arguments")

// ErrUnknownMessage reports a message that a [Mux] has no function for.
var ErrUnknownMessage = errors.New("unknown message")

// ErrNotFound reports that a list has no item with the name.
var ErrNotFound = errors.New("item not found")

// ErrType reports that an item has a value of another type than was asked for.
var ErrType = errors.New("item has another type")

// ErrIntegerRange reports an integer that is not one of the type it was sent as: an
// INT32 or a UINT32 that needs more than 32 bits.
var ErrIntegerRange = errors.New("integer does not fit its type")

// ErrEmptyBuffer reports an empty buffer passed to Decode..
var ErrEmptyBuffer = errors.New("empty buffer for decode")

// ErrDecodingBufferTooSmall reports a value that is longer than the buffer it is in..
var ErrDecodingBufferTooSmall = errors.New("decoding buffer too small")

// ErrTruncatedVarint reports a varint whose continuation bytes are missing..
var ErrTruncatedVarint = errors.New("truncated varint")
