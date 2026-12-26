// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"runtime/debug"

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
		EngineID: w.engineID,
		StreamID: streamID,
		FrameID:  frameID,
		Messages: messages,
		Actions:  newActions(w.out.buffer(), notify{streamID, frameID}, w.frameLimit()),
	}

	if err := w.answer(req); err != nil {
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

		w.disconnect(StatusIO, err.Error())
		w.close()
	}
}

// answer calls the handler, and sends its actions. If it fails, or if one of them
// could not be added, they are dropped. SPOP can't refuse a single NOTIFY, to disconnect
// would fail all others that wait for an answer on this connection, and HAProxy takes
// an ACK without actions for a success. So the answer is then the variable for errors,
// with what the error handler adds if that fits too.
//
// A handler that panics has failed like one that returns an error. The process goes
// on, and so do the other requests of this connection.
func (w *worker) answer(req *Request) error {
	ctx := w.ctx

	if w.timeouts.Handler > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, w.timeouts.Handler)
		defer cancel()
	}

	actions := &req.Actions

	err := cmp.Or(w.handle(ctx, req), actions.Err())
	if err == nil {
		return w.out.send(actions.ack())
	}

	w.logFailed(ctx, "request failed", req, err)

	actions.Reset()
	actions.SetVar(ScopeTransaction, w.errorVariable, errorCode(err))

	if unsendable := actions.Err(); unsendable != nil {
		return fmt.Errorf("%w: %w", errUnsendable, unsendable)
	}

	if w.errorHandler != nil {
		size, count := len(actions.buf), actions.count

		// The variable is there, so the handler can give it another value, but not
		// unset it.
		actions.keep = w.errorVariable
		panicked := w.handleError(ctx, req, err)
		actions.keep = ""

		switch {
		case panicked != nil:
			w.logFailed(ctx, "error handler failed", req, panicked)
		case actions.Err() != nil:
			w.logFailed(ctx, "the answer of the error handler was dropped", req, actions.Err())
		default:
			return w.out.send(actions.ack())
		}

		actions.truncate(size, count)
	}

	return w.out.send(actions.ack())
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

	if panicked, ok := errors.AsType[*PanicError](err); ok {
		attrs = append(attrs, "stack", string(panicked.Stack))
	}

	w.logger.ErrorContext(ctx, msg, attrs...)
}

// errorCode returns what HAProxy sets the variable of "option set-on-error" to if an
// agent disconnects because of err, or if it is a timeout, when HAProxy waits too long.
func errorCode(err error) int64 {
	if errors.Is(err, context.DeadlineExceeded) {
		return errorCodeTimeout
	}

	if errors.Is(err, frame.ErrFrameTooBig) {
		return errorCodeAgent + int64(StatusTooBig)
	}

	return errorCodeAgent + int64(StatusUnknown)
}

// notify is the STREAM-ID and the FRAME-ID of a NOTIFY, which section 3.2.7 has its
// ACK repeat.
type notify struct {
	streamID uint64
	frameID  uint64
}
