// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
)

// Handler answers req with its actions. If it returns an error, they are dropped and
// HAProxy is told that the request failed. The same goes for actions that can't be sent.
// Other requests on the connection are not affected.
type Handler func(ctx context.Context, req *Request) error

// ErrorHandler adds actions to the answer of a req that failed. err is what the Handler
// returned, or why its actions couldn't be sent: ErrFrameTooBig if they were too
// large. Those are gone when it is called.
type ErrorHandler func(ctx context.Context, req *Request, err error)

// Request is a NOTIFY frame as a handler sees it, and what to answer it with.
type Request struct {
	EngineID string
	StreamID uint64
	FrameID  uint64

	// MaxFrameSize is what was agreed on for this connection. Actions that don't fit
	// in one frame of this size can't be sent, and count as an error of the handler.
	MaxFrameSize uint32

	// Messages is BORROWED from the frame this request describes. The frame
	// owns them and releases them; a Request must never reset them, because
	// Messages.Reset returns every entry to the message pool; doing it here
	// would release the frame's messages out from under the frame. Valid only
	// for the duration of the handler call.
	Messages *Messages

	Actions Actions
}

func newRequest() *Request {
	// Messages is deliberately not allocated: it is always assigned from the
	// frame being handled, so anything allocated here would be discarded.
	m := &Request{
		Actions: make(Actions, 0, 1),
	}

	return m
}

// acquireRequest returns an empty request from the pool.
func acquireRequest() *Request {
	return requestPool.Get()
}

// releaseRequest returns m to the pool. It must not be used afterwards.
func releaseRequest(m *Request) {
	m.reset()
	requestPool.Put(m)
}

// reset empties the request.
func (req *Request) reset() {
	// Dropped, not reset: see the field's comment. Dropping also stops a
	// pooled Request from retaining a pointer into a frame that has since gone
	// back to the frame pool.
	req.Messages = nil

	req.Actions.Reset()

	req.EngineID = ""
	req.StreamID = 0
	req.FrameID = 0
	req.MaxFrameSize = 0
}
