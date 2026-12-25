// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/request"
)

func (w *worker) processNotifyFrame(f *frame.Frame) {
	defer w.inflight.Done()

	defer func() {
		// In this order, so that awaitFrame sees one or the other.
		w.acked.Store(true)
		w.owed.Add(-1)
	}()

	// Released once the handler has returned AND its ACK has been written.
	// Releasing at handler return would admit a new NOTIFY while the previous
	// ACK was still going out, which is not what "in flight" means.
	defer w.releaseSlot()

	defer frame.ReleaseFrame(f)

	req := request.AcquireRequest()
	defer request.ReleaseRequest(req)

	req.StreamID = f.StreamID
	req.FrameID = f.FrameID
	req.EngineID = w.engineID
	req.MaxFrameSize = w.frameLimit()
	req.Messages = f.Messages

	w.handler(w.ctx, req)

	ackFrame := frame.AcquireFrame()
	defer frame.ReleaseFrame(ackFrame)

	ackFrame.Type = frame.TypeAgentAck
	ackFrame.StreamID = f.StreamID
	ackFrame.FrameID = f.FrameID
	ackFrame.Actions = req.Actions

	err := w.writeFrame(ackFrame)
	if err != nil {
		// Not a failure: the connection said goodbye while this handler was
		// working, and holding the ACK back is what that goodbye promised. The
		// teardown that sent it is already under way.
		if errors.Is(err, errAfterDisconnect) {
			return
		}

		w.logger.Errorf("ack frame write failed: %v", err)

		// However it failed, this ACK is not arriving, and section 3.2.9 has
		// the agent report an error rather than leave HAProxy waiting on a
		// frame that is not coming. Closing is not only about the one ACK: a
		// write that failed part way through has put a partial frame on the
		// wire, and every frame after it would be read against the wrong
		// offset. Reading on as if nothing had happened is the one thing this
		// connection cannot do.
		//
		// The disconnect goes first, while the socket may still carry it. When
		// the failure was the socket itself, that write fails in turn and is
		// logged, which costs nothing: disconnectOnce means the peer is owed no
		// second attempt.
		switch {
		// An ACK the handler made too large cannot be fragmented, so it cannot
		// be sent at all.
		case errors.Is(err, frame.ErrFrameTooBig):
			w.disconnect(statusCodeFrameTooBig, err.Error())

		// The frame never reached the wire: the handler produced actions this
		// agent cannot encode. Section 3.5 has no code for an agent-side bug,
		// so it is reported as the unknown error it is rather than as the I/O
		// error it is not.
		case errors.Is(err, errEncodeFrame):
			w.disconnect(statusCodeUnknown, err.Error())

		default:
			w.disconnect(statusCodeIOError, err.Error())
		}

		w.close()
	}
}

// writeFrame writes an ACK, unless this connection has already said goodbye.
//
// The lock spans the check and the write so the two cannot interleave with
// sendAgentDisconnect, which takes the same lock: section 3.2.9 makes the
// AGENT-DISCONNECT the last frame on the connection, and an ACK that passed an
// unlocked check could still land behind it.
func (w *worker) writeFrame(f *frame.Frame) error {
	w.sendMu.Lock()
	defer w.sendMu.Unlock()

	if w.goodbyeSent {
		return errAfterDisconnect
	}

	buf := bytes.NewBuffer(make([]byte, 0))

	n, err := f.Encode(buf)
	if err != nil {
		return fmt.Errorf("%w: %w", errEncodeFrame, err)
	}

	// FRAME-LENGTH excludes its own 4 prefix bytes, so the negotiated ceiling
	// is compared against the same quantity Read checks on the way in. This is
	// the ceiling of the connection the NOTIFY arrived on: an ACK too big for
	// that session is a handler error, not something to reroute past.
	if length := uint32(n - frameLengthPrefix); length > w.frameLimit() { //nolint:gosec
		return fmt.Errorf("%w: %d exceeds the %d byte maximum", frame.ErrFrameTooBig, length, w.frameLimit())
	}

	// Every frame goes out on the connection it belongs to. Section 3.2.1's
	// "async" capability would have allowed an ACK to leave on a sibling of the
	// same engine; this agent does not advertise it, so an ACK whose own
	// connection has gone is dropped rather than rerouted.
	return w.conn.WriteFrame(buf.Bytes())
}
