// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"

	"github.com/go-spop/spop/internal/frame"
)

// processNotify answers the NOTIFY of that stream and frame.
func (w *worker) processNotify(streamID, frameID uint64, messages Messages) {
	defer w.inflight.Done()

	defer func() {
		// In this order, so that idleExpired sees one or the other.
		w.touch()
		w.owed.Add(-1)
	}()

	// Not dispatching it is the same policy as for a NOTIFY that arrives after the
	// drain starts. If the connection ended, there is nobody to answer.
	if !w.acquireSlot() {
		return
	}

	// Released once the handler has returned and its ACK is with the writer, which
	// has a handler wait if the peer doesn't read what it is sent.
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

		// Not even the answer which says that the request failed can be sent, as
		// the name of its variable alone is too long for a frame. HAProxy would wait
		// for an ACK until "timeout processing", so the connection ends instead,
		// which fails the request at once.
		w.logger.Warn("ack frame can't be sent", "error", err)

		w.disconnect(statusCodeIOError, err.Error())
		w.close()
	}
}

// answer calls the handler, and sends its actions. If it fails, or if they can't be
// sent, they are dropped. SPOP can't refuse a single NOTIFY, to disconnect would fail all
// others that wait for an answer on this connection, and HAProxy takes an ACK without
// actions for a success. So the answer is then the variable for errors, with what the
// error handler adds if that can be sent too.
//
// A handler that panics has failed like one that returns an error. The process goes
// on, and so do the other requests of this connection.
func (w *worker) answer(id notify, req *Request) error {
	ctx := w.ctx

	if w.timeouts.Handler > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, w.timeouts.Handler)
		defer cancel()
	}

	err := w.handle(ctx, req)
	if err == nil {
		if err = w.sendAck(id, req.Actions); !errors.Is(err, errUnsendable) {
			return err
		}
	}

	w.logFailed(ctx, "request failed", req, err)
	req.Actions.Reset()

	failed := Actions{NewSetVar(ScopeTransaction, w.errorVariable, errorCode(err))}

	if w.errorHandler != nil {
		if err = w.handleError(ctx, req, err); err != nil {
			w.logFailed(ctx, "error handler failed", req, err)

			return w.sendAck(id, failed)
		}

		// The variable goes first, so that the handler can give it another value, but
		// not unset it.
		req.Actions = slices.DeleteFunc(req.Actions, func(a Action) bool {
			return a.Scope == ScopeTransaction && a.Name == w.errorVariable && (a.Type == ActionUnsetVar || a.Value.IsNull())
		})

		if err = w.sendAck(id, append(failed, req.Actions...)); !errors.Is(err, errUnsendable) {
			return err
		}

		w.logFailed(ctx, "the answer of the error handler was dropped", req, err)
	}

	return w.sendAck(id, failed)
}

// handle calls the handler, with a panic of it as its error.
func (w *worker) handle(ctx context.Context, req *Request) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = &PanicError{Value: v, Stack: debug.Stack()}
		}
	}()

	return w.handler(ctx, req)
}

// handleError calls the error handler for the request that failed with failure. The
// error is a panic of it, which leaves the answer without what it added.
func (w *worker) handleError(ctx context.Context, req *Request, failure error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = &PanicError{Value: v, Stack: debug.Stack()}
		}
	}()

	w.errorHandler(ctx, req, failure)

	return nil
}

// logFailed logs err for the request, with the stack if it is a panic.
func (w *worker) logFailed(ctx context.Context, msg string, req *Request, err error) {
	attrs := []any{"error", err, "stream", req.StreamID, "frame", req.FrameID}

	// Only what handle and handleError return, which is not wrapped. To look further
	// would call methods of an error that is not of this package, which can panic.
	if panicked, ok := err.(*PanicError); ok {
		attrs = append(attrs, "stack", string(panicked.Stack))
	}

	w.logger.ErrorContext(ctx, msg, attrs...)
}

// errorCode returns what HAProxy sets the variable of "option set-on-error" to if an
// agent disconnects because of err, or if it is a timeout, when HAProxy waits too long.
// A method of err that panics when it is looked at, as one with a nil pointer can, has
// it be one that is not known.
func errorCode(err error) (code int64) {
	defer func() {
		if recover() != nil {
			code = errorCodeAgent + int64(statusCodeUnknown)
		}
	}()

	if errors.Is(err, context.DeadlineExceeded) {
		return errorCodeTimeout
	}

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

// sendAck gives the ACK of a NOTIFY to the writer, with the actions that answer it.
// The error is errUnsendable if they can't be encoded for this connection, in which
// case nothing is sent, and errAfterDisconnect if the connection has said goodbye.
//
// Every frame goes out on the connection it belongs to. Section 3.2.1's "async"
// capability would have allowed an ACK to leave on a sibling of the same engine; this
// agent does not advertise it, so an ACK whose own connection has gone is dropped
// rather than rerouted.
func (w *worker) sendAck(id notify, actions Actions) error {
	if w.out.isStopped() {
		return errAfterDisconnect
	}

	ack, err := w.appendAck(w.out.buffer(), id, actions)
	if err != nil {
		return fmt.Errorf("%w: %w", errUnsendable, err)
	}

	return w.out.send(ack)
}
