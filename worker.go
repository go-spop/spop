// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/transport"
)

// timeouts bound how long a connection may block. Zero disables a timeout,
// matching [net.Conn] deadline semantics.
//
// Section 2.2 defines "timeout hello" and "timeout idle" as HAProxy-side
// configuration naming two agent actions: emitting the AGENT-HELLO, and closing
// an idle connection. Neither imposes an agent-side deadline, so these values
// are the library's own policy rather than a conformance requirement.
type timeouts struct {
	// Handshake bounds the HELLO exchange, from accept until the handshake
	// completes.
	Handshake time.Duration

	// Idle closes a connection that has carried no frame in either direction for
	// this long. One that still has a handler running isn't idle: it stays open
	// until the handler returns, however long that takes.
	Idle time.Duration

	// Handler bounds how long a handler has for one request. Zero is no limit.
	Handler time.Duration

	// Write bounds a single payload write. Applied by transport.Conn.
	Write time.Duration
}

// connConfig is everything a worker needs beyond its connection.
type connConfig struct {
	Handler Handler

	// ErrorVariable is the variable of the transaction that is set if a request
	// fails. Empty means DefaultErrorVariable, as HAProxy would take an answer without
	// it for a success. If the answer that sets it doesn't fit in a frame, a request
	// that fails closes the connection.
	ErrorVariable string

	// ErrorHandler adds to the answer of a request that failed. Nil adds nothing.
	ErrorHandler ErrorHandler

	// Logger is what the connection logs to, with the address of its peer. Nil
	// means slog.Default().
	Logger   *slog.Logger
	timeouts timeouts

	// BaseContext is the parent of this connection's context. Nil means
	// context.Background(), so a zero-value connConfig behaves as it always has.
	BaseContext context.Context

	// Done is closed when the agent begins draining. Nil means this worker
	// never drains: a non-blocking receive on a nil channel always takes the
	// default branch, so a zero-value connConfig behaves as it always has.
	Done <-chan struct{}

	// MaxFrameSize is the largest frame that this connection agrees to. Zero means
	// frame.MaxFrameSize, so a zero-value connConfig behaves as it always has.
	MaxFrameSize uint32

	// MaxInFlight bounds how many NOTIFY handlers this connection may run at
	// once, and how many more NOTIFY frames may wait for their turn. Zero or less
	// means unlimited, so a zero-value connConfig behaves as it always has.
	MaxInFlight int
}

// serve serves conn until it is closed..
func serve(conn *transport.Conn, cfg connConfig) {
	base := cfg.BaseContext
	if base == nil {
		base = context.Background()
	}

	ctx, cancel := context.WithCancelCause(base)

	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}

	if addr := conn.RemoteAddr(); addr != nil {
		log = log.With("remote", addr.String())
	}

	w := &worker{
		conn:          conn,
		handler:       cfg.Handler,
		errorVariable: cmp.Or(cfg.ErrorVariable, DefaultErrorVariable),
		errorHandler:  cfg.ErrorHandler,
		logger:        log,
		timeouts:      cfg.timeouts,
		started:       time.Now(),

		allowedFrameSize: cmp.Or(cfg.MaxFrameSize, frame.MaxFrameSize),

		ctx:    ctx,
		cancel: cancel,
		done:   cfg.Done,
	}

	w.out = newWriter(conn, w.writeFailed)

	// Nil when unlimited. Built here rather than in the literal because a
	// non-positive value must leave it nil, not produce a zero-capacity
	// channel that would block on the first acquire.
	if cfg.MaxInFlight > 0 {
		w.slots = make(chan struct{}, cfg.MaxInFlight)
		w.backlog = make(chan struct{}, cfg.MaxInFlight)
	}

	if err := w.run(); err != nil {
		log.Warn("connection failed", "error", err)
	}
}

type worker struct {
	conn          *transport.Conn
	ready         bool
	engineID      string
	handler       Handler
	errorVariable string
	errorHandler  ErrorHandler

	// allowedFrameSize is the largest frame that this agent allows, which the
	// handshake agrees on unless HAProxy asks for less.
	allowedFrameSize uint32

	// maxFrameSize is the value the AGENT-HELLO announced, negotiated during
	// the HELLO handshake and written before the first NOTIFY goroutine starts.
	// It bounds frames in both directions.
	maxFrameSize uint32

	// out writes the frames of this connection. It is what puts an ACK of a handler
	// that finishes before the AGENT-DISCONNECT that the read loop sends, and drops
	// one that would come after it.
	out *writer

	// inflight counts the NOTIFY handlers dispatched from this connection. Add
	// is only ever called from the read-loop goroutine and Wait runs in that
	// same goroutine once the loop has stopped, so the WaitGroup reuse race
	// cannot occur; not by careful locking, but by construction.
	inflight sync.WaitGroup

	// owed counts the same handlers for the idle timeout, which has to look at the
	// number instead of waiting for it, and active is when a frame was last read or
	// an ACK last written, in nanoseconds since started. That is on the monotonic
	// clock, so that setting the clock of the host doesn't change the timeout.
	owed    atomic.Int32
	active  atomic.Int64
	started time.Time

	// handshake and idle are the timers of the two timeouts, each nil without one.
	// timedOut is set by the one that expires, under timerMu, which also has the
	// handshake timer see whether the handshake is over.
	handshake *time.Timer
	idle      *time.Timer
	timerMu   sync.Mutex
	timedOut  bool

	// slots bounds the NOTIFY handlers running at once, and backlog the NOTIFY
	// frames that were read and wait for one of the slots. Both are nil when
	// unlimited: a send on a nil channel blocks forever, which is the exact
	// opposite of disabled, so every use goes through admit, acquireSlot and
	// releaseSlot and their explicit nil checks.
	//
	// Kept alongside inflight rather than replacing it. They are not
	// redundant: these channels provide a bounded acquire, the WaitGroup
	// provides wait-for-zero, and drain needs the latter. Faking wait-for-zero
	// by acquiring all N slots breaks the moment the limit is disabled.
	slots   chan struct{}
	backlog chan struct{}

	// logger has the address of the peer, and its engine-id once it has said so.
	logger   *slog.Logger
	timeouts timeouts

	// ctx is cancelled as run exits, with ErrConnectionClosed as its cause. A
	// handler still working on a connection that has gone is computing a result
	// nobody can receive.
	ctx    context.Context
	cancel context.CancelCauseFunc

	done <-chan struct{}
}

func (w *worker) close() {
	if err := w.conn.Close(); err != nil {
		w.logger.Warn("close connection", "error", err)
	}
}

// writeFailed is what the writer calls for a frame that it could not write. The
// connection can't carry an AGENT-DISCONNECT either, so it is closed, which ends the
// read loop too. If it is closed already, that is why the write failed.
//
// The logger is the one with the engine-id: that was set before the AGENT-HELLO, and
// the writer writes nothing before that one.
func (w *worker) writeFailed(err error) {
	if w.conn.IsClosed() {
		return
	}

	w.logger.Warn("frame write failed", "error", err)

	w.close()
}

// disconnect reports an agent-side error to the peer before the connection is
// closed, as section 3.2.9 requires. The connection is being torn down either
// way, so a failure to send is logged rather than returned: it cannot change
// what happens next, and the error that prompted the disconnect is the one
// worth reporting.
//
// Only the first one is sent, and nothing after it. The peer is owed one
// AGENT-DISCONNECT describing the first error, not a second describing the
// consequence.
func (w *worker) disconnect(status Status, message string) {
	if err := w.sendAgentDisconnect(status, message); err != nil {
		w.logger.Warn("send AgentDisconnect frame", "error", err)
	}
}

// frameLimit is the ceiling for frames in either direction. Before the
// handshake settles one, the library's own maximum applies.
func (w *worker) frameLimit() uint32 {
	if w.maxFrameSize == 0 {
		return frame.MaxFrameSize
	}

	return w.maxFrameSize
}

// expire ends the wait for a frame, which is how a timeout reaches the read loop: the
// read fails as it does for a drain, and timedOut tells the two apart. Nothing sets
// a later deadline afterwards, so it can't be missed. A connection that can't have a
// deadline is closed, which ends the wait as well.
func (w *worker) expire() {
	if err := w.conn.SetReadDeadline(time.Now()); err != nil && !w.conn.IsClosed() {
		w.logger.Warn("end the wait for a frame", "error", err)
		w.close()
	}
}

// handshakeExpired is what the timer of the handshake calls. Section 2.2 has HAProxy
// give up on a HELLO after "timeout hello", and this is the same for the agent.
func (w *worker) handshakeExpired() {
	w.timerMu.Lock()

	if w.ready {
		w.timerMu.Unlock()

		return
	}

	w.timedOut = true
	w.timerMu.Unlock()

	w.expire()
}

// idleExpired is what the timer of the idle timeout calls. A connection that still
// owes an ACK isn't idle, and neither is one that had a frame or an ACK since the
// timer was set: it then waits for what is left.
func (w *worker) idleExpired() {
	// In this order, which is the reverse of the one a handler finishes in. It
	// writes active before it is no longer owed, so one that finishes right now is
	// either still counted, or has written active by the time it is read.
	w.timerMu.Lock()
	defer w.timerMu.Unlock()

	if w.owed.Load() > 0 {
		w.idle.Reset(w.timeouts.Idle)

		return
	}

	if left := w.timeouts.Idle - time.Since(w.started) + time.Duration(w.active.Load()); left > 0 {
		w.idle.Reset(left)

		return
	}

	w.timedOut = true

	w.expire()
}

// touch records that a frame was read or an ACK written, for the idle timeout. Several
// handlers can do so at once, so one that is late doesn't replace what is newer.
func (w *worker) touch() {
	now := int64(time.Since(w.started))

	for {
		last := w.active.Load()
		if last >= now || w.active.CompareAndSwap(last, now) {
			return
		}
	}
}

// handshaken records that the handshake is over, which stops its timeout and starts
// the idle one.
func (w *worker) handshaken() {
	w.touch()

	w.timerMu.Lock()
	defer w.timerMu.Unlock()

	w.ready = true

	if w.handshake != nil {
		w.handshake.Stop()
	}

	if w.timeouts.Idle > 0 {
		w.idle = time.AfterFunc(w.timeouts.Idle, w.idleExpired)
	}
}

// shuttingDown reports whether the agent has begun draining. A nil done channel
// blocks forever, so the default branch is taken and the answer is false.
func (w *worker) shuttingDown() bool {
	select {
	case <-w.done:
		return true
	default:
		return false
	}
}

// admit takes a place in the backlog for a NOTIFY that was read, which it has until
// its handler has a slot. It blocks while the backlog is full, and reports false if a
// drain began first.
//
// Backpressure rather than rejection: SPOP has no per-stream refusal. An ACK
// carries actions only, and section 3.5's status codes travel in an
// AGENT-DISCONNECT, which is connection-level and terminal, so there is no way
// to tell HAProxy "this one NOTIFY is refused". The choice is between slowing
// down and hanging up, and hanging up discards in-flight ACKs for what is
// usually a transient spike.
//
// The read loop doesn't wait for a slot, so that a connection at its limit still
// reads: it sees a HAPROXY-DISCONNECT, a peer that has gone, and takes part in its
// own shutdown. It only stops when the backlog is full as well, which is when the
// peer has sent twice as many as may run. A worker parked here is not reading, so
// HAProxy's own "max-waiting-frames" (section 2.2) throttles it, and only room in
// the backlog or a drain wakes it.
func (w *worker) admit() bool {
	if w.backlog == nil {
		return true
	}

	// A drain that has already begun wins over room that happens to be there: the
	// select below picks at random when both are ready.
	if w.shuttingDown() {
		return false
	}

	select {
	case w.backlog <- struct{}{}:
		return true
	case <-w.done:
		return false
	}
}

// acquireSlot takes an in-flight slot for a NOTIFY that was admitted, blocking while
// the connection is at its limit, and gives its place in the backlog to another.
// Reports false if a drain began first, or if the connection ended: the NOTIFY is
// not answered then.
func (w *worker) acquireSlot() bool {
	if w.slots == nil {
		return true
	}

	defer func() { <-w.backlog }()

	// A drain that has already begun wins over a slot that happens to be free, as
	// does the end of the connection: the select below picks at random when both
	// are ready, which would make "a NOTIFY parked on a slot is never dispatched" a
	// coin flip. Checked again with the slot, for one that began in between.
	if w.over() {
		return false
	}

	select {
	case w.slots <- struct{}{}:
		if w.over() {
			<-w.slots

			return false
		}

		return true
	case <-w.done:
		return false
	case <-w.ctx.Done():
		return false
	}
}

// over reports whether no handler is to start anymore: the agent has begun draining,
// or the connection has ended, or is about to with the last frame at the writer. Its
// context is only done after that one is written.
func (w *worker) over() bool {
	return w.shuttingDown() || w.out.isFinished() || w.ctx.Err() != nil
}

func (w *worker) releaseSlot() {
	if w.slots == nil {
		return
	}

	<-w.slots
}

// drain finishes the work already dispatched, lets its ACKs out, and says
// goodbye. Section 3.2.9 requires the socket to close just after that frame,
// which run's deferred close does.
func (w *worker) drain() error {
	w.inflight.Wait()
	w.disconnect(StatusNormal, "agent is shutting down")

	return nil
}

// readFailed tells the peer why the connection ends, if it is still there, and
// returns the error to log.
func (w *worker) readFailed(err error) error {
	switch {
	// The peer closed the connection between two frames. Nobody reads what still
	// waits to be written, so it is closed here before run waits for that.
	case err == io.EOF:
		w.close()

		return nil

	// This agent did, after a frame that couldn't be written. That has been logged.
	case w.conn.IsClosed():
		return nil

	// A drain wakes the read loop the same way a timeout does, so the flag is what
	// tells them apart. A shutdown must never report itself as section 3.5's code
	// 2, also not when a timeout expired at the same moment.
	case errors.Is(err, os.ErrDeadlineExceeded) && w.shuttingDown():
		return w.drain()
	}

	status := statusOf(err)

	switch status {
	// What the connection failed with is of this side, and not for the peer.
	case StatusIO, StatusInvalid:
		w.disconnect(status, status.String())

	// The peer went quiet: before the handshake that is section 2.2's "timeout
	// hello", after it "timeout idle". A NOTIFY that was read just as the timeout
	// expired still gets its ACK first.
	case StatusTimeout:
		w.inflight.Wait()
		w.disconnect(status, "timeout waiting for a frame")

	default:
		w.disconnect(status, err.Error())
	}

	return fmt.Errorf("error read frame: %w", err)
}

// statusOf returns the status of section 3.5 for an error of a frame that was read.
// What isn't one of the frame itself is one of the connection: the peer reset it, or
// closed it within a frame.
func statusOf(err error) Status {
	switch {
	case errors.Is(err, os.ErrDeadlineExceeded):
		return StatusTimeout
	case errors.Is(err, frame.ErrFrameTooBig):
		return StatusTooBig
	case errors.Is(err, frame.ErrFragmented):
		return StatusFragmentation
	case errors.Is(err, frame.ErrInvalid):
		return StatusInvalid
	default:
		return StatusIO
	}
}

// flush has the frames written that wait for it, and stops the writer.
func (w *worker) flush() {
	if err := w.out.finish(nil); err != nil && !w.conn.IsClosed() {
		w.logger.Warn("frame write failed", "error", err)
	}
}

// stopTimers stops the timers of the two timeouts as the connection ends.
func (w *worker) stopTimers() {
	w.timerMu.Lock()
	defer w.timerMu.Unlock()

	if w.handshake != nil {
		w.handshake.Stop()
	}

	if w.idle != nil {
		w.idle.Stop()
	}
}

func (w *worker) run() error {
	defer w.close()

	// Before the close: what waits to be written still is. It does nothing after an
	// AGENT-DISCONNECT.
	defer w.flush()

	// First of all, so that no handler works on for as long as that takes.
	defer w.cancel(ErrConnectionClosed)

	buf := bufio.NewReader(w.conn.Reader())

	// One frame for all that are read. What a handler gets of it is decoded before
	// the next one is read into it.
	f := frame.NewFrame()

	if w.timeouts.Handshake > 0 {
		w.handshake = time.AfterFunc(w.timeouts.Handshake, w.handshakeExpired)
	}

	defer w.stopTimers()

	for {
		// Without a deadline: the timers of the two timeouts and Shutdown end the
		// wait by setting one that has passed.
		if _, err := buf.Peek(1); err != nil {
			// The peer closed the connection between two frames, and did not wait
			// for what it had been sent to arrive. HAProxy does so when it stops.
			// There is nobody left to tell, and nothing went wrong here.
			if errors.Is(err, syscall.ECONNRESET) {
				w.close()

				return nil
			}

			return w.readFailed(err)
		}

		if err := f.ReadLimit(buf, w.frameLimit(), frame.FromHAProxy); err != nil {
			return w.readFailed(err)
		}

		w.touch()

		done, err := w.dispatch(f)
		if err != nil {
			return err
		}

		if done {
			return nil
		}
	}
}

// decode returns the payload of a frame: the list of a HELLO or a DISCONNECT, or the
// messages of a NOTIFY. Nothing of the frame is in them, so they stay valid when it is
// read into again.
func decode(f *frame.Frame) (list *KV, messages Messages, err error) {
	switch f.Type {
	case frame.TypeHAProxyHello, frame.TypeHAProxyDisconnect:
		list = NewKV()

		if err = list.UnmarshalBinary(f.Payload); err != nil {
			return nil, nil, err
		}

		if err = checkHello(list); err != nil {
			return nil, nil, err
		}

	case frame.TypeNotify:
		if err = messages.UnmarshalBinary(f.Payload); err != nil {
			return nil, nil, err
		}
	}

	return list, messages, nil
}

// dispatch handles one frame. done reports that the connection should close with
// no error.
func (w *worker) dispatch(f *frame.Frame) (done bool, err error) {
	// Before anything else, so that a payload which is malformed is what the peer
	// is told about, whatever else is wrong with the frame.
	list, messages, err := decode(f)
	if err != nil {
		return false, w.readFailed(fmt.Errorf("%w: %w", frame.ErrInvalid, err))
	}

	switch f.Type {
	case frame.TypeHAProxyHello:
		if w.ready {
			w.disconnect(StatusInvalid, "unexpected HAProxyHello frame, handshake already completed")
			return false, fmt.Errorf("worker already ready, but got HAProxyHello frame")
		}

		agreed, disconnectErr := negotiate(list, f.Len, w.allowedFrameSize)
		if disconnectErr != nil {
			w.disconnect(disconnectErr.Status, disconnectErr.Message)
			return false, fmt.Errorf("handshake failed: %w", disconnectErr)
		}

		w.maxFrameSize = agreed.maxFrameSize

		// Kept for the Request the handler sees. Section 3.2.1 names engine-id
		// as the value an agent could group connections by; this agent does not
		// group them, so it is reported and nothing more.
		w.engineID, _ = list.GetAs[string](frame.KeyEngineID)

		// No handler runs before the handshake is over, so nothing else reads this.
		if w.engineID != "" {
			w.logger = w.logger.With("engine", w.engineID)
		}

		// If it can't be written, an AGENT-DISCONNECT can't be either. Section 3.2.3's "error during the HELLO
		// handshake" sequence is unreachable once the socket is failing.
		if err := w.sendAgentHello(agreed); err != nil {
			return false, fmt.Errorf("error send AgentHello frame: %w", err)
		}

		if healthcheck, _ := list.GetAs[bool](frame.KeyHealthcheck); healthcheck {
			return true, nil
		}

		w.handshaken()

		return false, nil

	case frame.TypeHAProxyDisconnect:
		if !w.ready {
			w.disconnect(StatusInvalid, "unexpected HAProxyDisconnect frame before the handshake")
			return false, fmt.Errorf("worker not ready, but got HAProxyDisconnect frame")
		}

		err := w.sendAgentDisconnect(StatusNormal, "connection closed by server")

		// Only now, so that a slow logger doesn't keep the peer waiting.
		w.logDisconnect(list)

		if err != nil {
			return false, fmt.Errorf("error send AgentDisconnect frame: %w", err)
		}

		return true, nil

	case frame.TypeNotify:
		if !w.ready {
			w.disconnect(StatusInvalid, "unexpected Notify frame before the handshake")

			return false, fmt.Errorf("worker not ready, but got Notify frame")
		}

		if !w.admit() {
			// The drain began while this NOTIFY waited for room. Not dispatching
			// it is the same policy as for one arriving after the drain starts.
			return true, w.drain()
		}

		w.inflight.Add(1)
		w.owed.Add(1)

		go w.processNotify(f.StreamID, f.FrameID, messages)

		return false, nil

	// Defensive rather than expected: run reads with frame.FromHAProxy, so a
	// type this switch does not handle is refused at the header and never
	// arrives. Kept because the alternative is worse than dead code; were the
	// gate ever widened, a skip here would leave the peer waiting on a reply
	// nothing produced. Section 3.2.2's "unknown frames may be silently
	// skipped" is a MAY, and the reader is where it would belong.
	default:
		w.disconnect(StatusInvalid, "unexpected frame type")

		return false, fmt.Errorf("unexpected frame type: %v", f.Type)
	}
}
