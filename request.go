// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
)

// Handler answers req with its actions. If it returns an error, they are dropped and
// HAProxy is told that the request failed. The same goes for actions that can't be sent,
// and for a Handler that panics, whose error is a [*PanicError]. Other requests on the
// connection are not affected.
//
// ctx is done when the answer has nowhere to go anymore, or shouldn't be waited for.
// [context.Cause] says which: [ErrConnectionClosed] if the connection ended,
// [ErrShutdown] if Shutdown stopped waiting, and [context.DeadlineExceeded] after the
// time of [WithHandlerTimeout].
type Handler func(ctx context.Context, req *Request) error

// ErrorHandler adds actions to the answer of a req that failed. err is what the Handler
// returned, a [*PanicError] if it panicked, or why its actions couldn't be sent:
// ErrFrameTooBig if they were too large. Those are gone when it is called. If it
// panics itself, what it added is dropped.
type ErrorHandler func(ctx context.Context, req *Request, err error)

// Request is a NOTIFY frame as a handler sees it, and what to answer it with.
type Request struct {
	EngineID string
	StreamID uint64
	FrameID  uint64

	// MaxFrameSize is what was agreed on for this connection. Actions that don't fit
	// in one frame of this size can't be sent, and count as an error of the handler.
	MaxFrameSize uint32

	// Messages are those of the NOTIFY frame.
	Messages Messages

	// Actions are what the frame is answered with.
	Actions Actions
}
