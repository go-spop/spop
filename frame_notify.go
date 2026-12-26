// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"errors"
	"fmt"
	"slices"

	"github.com/go-spop/spop/internal/frame"
)

// processNotify answers the NOTIFY of that stream and frame.
func (w *worker) processNotify(streamID, frameID uint64, messages Messages) {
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

	req := &Request{
		EngineID:     w.engineID,
		StreamID:     streamID,
		FrameID:      frameID,
		MaxFrameSize: w.frameLimit(),
		Messages:     messages,
	}

	// Not those of req, which a handler can write to.
	if err := w.answer(notify{streamID, frameID}, req); err != nil {
		// Not a failure: the connection said goodbye while this handler was
		// working, and holding the ACK back is what that goodbye promised. The
		// teardown that sent it is already under way.
		if errors.Is(err, errAfterDisconnect) {
			return
		}

		w.logger.Warn("ack frame write failed", "error", err)

		// A write that failed part way through has put a partial frame on the wire,
		// and every frame after it would be read against the wrong offset. Reading on
		// as if nothing had happened is the one thing this connection cannot do.
		//
		// The disconnect goes first, while the socket may still carry it. When it
		// can't, that write fails in turn and is logged, which costs nothing:
		// disconnectOnce means the peer is owed no second attempt.
		w.disconnect(statusCodeIOError, err.Error())
		w.close()
	}
}

// answer calls the handler, and sends its actions. If it fails, or if they can't be
// sent, they are dropped. SPOP can't refuse a single NOTIFY, to disconnect would fail all
// others that wait for an answer on this connection, and HAProxy takes an ACK without
// actions for a success. So the answer is then the variable for errors, with what the
// error handler adds if that can be sent too.
func (w *worker) answer(id notify, req *Request) error {
	err := w.handler(w.ctx, req)
	if err == nil {
		if err = w.sendAck(id, req.Actions); !errors.Is(err, errUnsendable) {
			return err
		}
	}

	w.logger.ErrorContext(w.ctx, "request failed", "error", err, "stream", req.StreamID, "frame", req.FrameID)
	req.Actions.Reset()

	failed := Actions{NewSetVar(ScopeTransaction, w.errorVariable, errorCode(err))}

	if w.errorHandler != nil {
		w.errorHandler(w.ctx, req, err)

		// The variable goes first, so that the handler can give it another value, but
		// not unset it.
		req.Actions = slices.DeleteFunc(req.Actions, func(a Action) bool {
			return a.Scope == ScopeTransaction && a.Name == w.errorVariable && (a.Type == ActionUnsetVar || a.Value.IsNull())
		})

		if err = w.sendAck(id, append(failed, req.Actions...)); !errors.Is(err, errUnsendable) {
			return err
		}

		w.logger.ErrorContext(w.ctx, "the answer of the error handler was dropped", "error", err, "stream", req.StreamID, "frame", req.FrameID)
	}

	return w.sendAck(id, failed)
}

// errorCode returns what HAProxy sets the variable of "option set-on-error" to if an
// agent disconnects because of err.
func errorCode(err error) int64 {
	if errors.Is(err, frame.ErrFrameTooBig) {
		return errorCodeAgent + int64(statusCodeFrameTooBig)
	}

	return errorCodeAgent + int64(statusCodeUnknown)
}

// notify is the STREAM-ID and the FRAME-ID of a NOTIFY, which section 3.2.7 has its
// ACK repeat.
type notify struct {
	streamID uint64
	frameID  uint64
}

// appendAck appends the ACK for id with actions to buf, or returns an error if one
// has a type that SPOP doesn't have, or if they are larger than what the connection
// agreed on. That is checked after each action, so that an answer which is far too
// large is not encoded in full first.
func (w *worker) appendAck(buf []byte, id notify, actions Actions) ([]byte, error) {
	start := len(buf)
	limit := w.frameLimit()

	buf = frame.AppendHeader(buf, frame.TypeAgentAck, id.streamID, id.frameID)

	var err error

	for i := range actions {
		if buf, err = actions[i].AppendBinary(buf); err != nil {
			return nil, err
		}

		if length := frame.Length(buf[start:]); length > limit {
			return nil, fmt.Errorf("%w: %d of the %d actions have %d bytes, which exceeds the %d byte maximum", frame.ErrFrameTooBig, i+1, len(actions), length, limit)
		}
	}

	frame.SetLength(buf[start:])

	return buf, nil
}

// sendAck sends the ACK for id with actions, unless this connection has already said
// goodbye. The error is errUnsendable if nothing was sent because of the actions.
//
// The lock spans the check and the write so the two cannot interleave with
// sendAgentDisconnect, which takes the same lock: section 3.2.9 makes the
// AGENT-DISCONNECT the last frame on the connection, and an ACK that passed an
// unlocked check could still land behind it. It is encoded in there as well, so that a
// peer which reads slowly has one encoded ACK waiting for it, and not one for every
// request.
//
// Every frame goes out on the connection it belongs to. Section 3.2.1's "async"
// capability would have allowed an ACK to leave on a sibling of the same engine; this
// agent does not advertise it, so an ACK whose own connection has gone is dropped
// rather than rerouted.
func (w *worker) sendAck(id notify, actions Actions) error {
	w.sendMu.Lock()
	defer w.sendMu.Unlock()

	if w.goodbyeSent {
		return errAfterDisconnect
	}

	ack, err := w.appendAck(w.ack[:0], id, actions)
	if err != nil {
		return fmt.Errorf("%w: %w", errUnsendable, err)
	}

	// Kept for the next one, which the lock makes safe: the write is over when
	// WriteFrame returns.
	w.ack = ack

	return w.conn.WriteFrame(ack)
}
