// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package request

import (
	"fmt"
	"io"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/message"
)

// Request is a NOTIFY frame as a handler sees it, and what to answer it with.
type Request struct {
	EngineID string
	StreamID uint64
	FrameID  uint64

	// MaxFrameSize is what was agreed on for this connection. The ACK frame with
	// the actions must not be larger: see Check.
	MaxFrameSize uint32

	// Messages is BORROWED from the frame this request describes. The frame
	// owns them and releases them; a Request must never reset them, because
	// Messages.Reset returns every entry to the message pool; doing it here
	// would release the frame's messages out from under the frame. Valid only
	// for the duration of the handler call.
	Messages *message.Messages

	Actions action.Actions
}

func newRequest() *Request {
	// Messages is deliberately not allocated: it is always assigned from the
	// frame being handled, so anything allocated here would be discarded.
	m := &Request{
		Actions: make(action.Actions, 0, 1),
	}

	return m
}

// AcquireRequest returns an empty request from the pool.
func AcquireRequest() *Request {
	m := requestPool.Get()
	if m == nil {
		return newRequest()
	}

	return m.(*Request)
}

// ReleaseRequest returns m to the pool. It must not be used afterwards.
func ReleaseRequest(m *Request) {
	m.Reset()
	requestPool.Put(m)
}

// Reset empties the request.
func (req *Request) Reset() {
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

// Check returns an error if the actions can't be sent: frame.ErrFrameTooBig if they
// don't fit in one frame, or another one if a value has a type that SPOP lacks.
//
// Payloads can't be fragmented (SPOE section 3.2), and there is no way to refuse a
// single NOTIFY, so without this check such an answer ends the connection, and all
// other requests on it fail as well. Call it last in a handler that sends anything
// a client has a say in, such as a URL to return to, and answer with less if it
// fails:
//
//	if err := req.Check(); err != nil {
//		req.Actions.Reset()
//		req.Actions.SetVar(action.ScopeTransaction, "status", 400)
//	}
func (req *Request) Check() error {
	ack := frame.AcquireFrame()
	defer frame.ReleaseFrame(ack)

	ack.Type = frame.TypeAgentAck
	ack.StreamID = req.StreamID
	ack.FrameID = req.FrameID
	ack.Actions = req.Actions

	if _, err := ack.Encode(io.Discard); err != nil {
		return err
	}

	if ack.Len > req.MaxFrameSize {
		return fmt.Errorf("%w: %d exceeds the %d byte maximum", frame.ErrFrameTooBig, ack.Len, req.MaxFrameSize)
	}

	return nil
}
