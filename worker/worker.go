// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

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
	"time"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/message"
	"github.com/go-spop/spop/payload/kv"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

// Timeouts bound how long a connection may block. Zero disables a timeout,
// matching [net.Conn] deadline semantics.
//
// Section 2.2 defines "timeout hello" and "timeout idle" as HAProxy-side
// configuration naming two agent actions: emitting the AGENT-HELLO, and closing
// an idle connection. Neither imposes an agent-side deadline, so these values
// are the library's own policy rather than a conformance requirement.
type Timeouts struct {
	// Handshake bounds the HELLO exchange, from accept until the handshake
	// completes.
	Handshake time.Duration

	// Idle closes a connection that has carried no frame in either direction for
	// this long, and can take up to twice as long to do so. One that still has a
	// handler running isn't idle: it stays open until the handler returns, however
	// long that takes.
	Idle time.Duration

	// Write bounds a single payload write. Applied by transport.Conn.
	Write time.Duration
}

// Config is everything a worker needs beyond its connection.
type Config struct {
	Handler request.Handler

	// ErrorVariable is the variable of the transaction that is set if a request
	// fails. Empty means DefaultErrorVariable, as HAProxy would take an answer without
	// it for a success. If the answer that sets it doesn't fit in a frame, a request
	// that fails closes the connection.
	ErrorVariable string

	// ErrorHandler adds to the answer of a request that failed. Nil adds nothing.
	ErrorHandler request.ErrorHandler

	// Logger is what the connection logs to, with the address of its peer. Nil
	// means slog.Default().
	Logger   *slog.Logger
	Timeouts Timeouts

	// BaseContext is the parent of this connection's context. Nil means
	// context.Background(), so a zero-value Config behaves as it always has.
	BaseContext context.Context

	// Done is closed when the agent begins draining. Nil means this worker
	// never drains: a non-blocking receive on a nil channel always takes the
	// default branch, so a zero-value Config behaves as it always has.
	Done <-chan struct{}

	// MaxInFlight bounds how many NOTIFY handlers this connection may run at
	// once. Zero or less means unlimited, so a zero-value Config behaves as it
	// always has.
	MaxInFlight int
}

// Handle serves conn until it is closed..
func Handle(conn *transport.Conn, cfg Config) {
	base := cfg.BaseContext
	if base == nil {
		base = context.Background()
	}

	ctx, cancel := context.WithCancel(base)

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
		timeouts:      cfg.Timeouts,
		ctx:           ctx,
		cancel:        cancel,
		done:          cfg.Done,
	}

	// Nil when unlimited. Built here rather than in the literal because a
	// non-positive value must leave it nil, not produce a zero-capacity
	// channel that would block on the first acquire.
	if cfg.MaxInFlight > 0 {
		w.slots = make(chan struct{}, cfg.MaxInFlight)
	}

	if err := w.run(); err != nil {
		log.Warn("connection failed", "error", err)
	}
}

type worker struct {
	conn          *transport.Conn
	ready         bool
	engineID      string
	handler       request.Handler
	errorVariable string
	errorHandler  request.ErrorHandler

	// maxFrameSize is the value the AGENT-HELLO announced, negotiated during
	// the HELLO handshake and written before the first NOTIFY goroutine starts.
	// It bounds frames in both directions.
	maxFrameSize uint32

	// The peer is owed at most one AGENT-DISCONNECT however many goroutines
	// reach the failure. The connection's own close is idempotent.
	disconnectOnce sync.Once

	// sendMu orders an ACK against the AGENT-DISCONNECT, and goodbyeSent
	// records that the latter has gone out. Section 3.2.9 makes the
	// AGENT-DISCONNECT the last frame a connection carries, and the two are
	// written from different goroutines: the read loop says goodbye while a
	// NOTIFY handler may be finishing. Taking this lock for the whole of both
	// writes is what stops a handler that passed the check from landing its ACK
	// behind a goodbye sent in between.
	sendMu      sync.Mutex
	goodbyeSent bool

	// inflight counts the NOTIFY handlers dispatched from this connection. Add
	// is only ever called from the read-loop goroutine and Wait runs in that
	// same goroutine once the loop has stopped, so the WaitGroup reuse race
	// cannot occur; not by careful locking, but by construction.
	inflight sync.WaitGroup

	// owed counts the same handlers for the idle timeout, which has to look at the
	// number instead of waiting for it, and acked is set when an ACK has gone out
	// since it last did.
	owed  atomic.Int32
	acked atomic.Bool

	// slots bounds the NOTIFY handlers running at once. Nil when unlimited: a
	// send on a nil channel blocks forever, which is the exact opposite of
	// disabled, so every use goes through acquireSlot/releaseSlot and their
	// explicit nil checks.
	//
	// Kept alongside inflight rather than replacing it. They are not
	// redundant: this channel provides a bounded acquire, the WaitGroup
	// provides wait-for-zero, and drain needs the latter. Faking wait-for-zero
	// by acquiring all N slots breaks the moment the limit is disabled.
	slots chan struct{}

	// logger has the address of the peer, and its engine-id once it has said so.
	logger   *slog.Logger
	timeouts Timeouts

	// ctx is cancelled as run exits. A handler still working on a connection
	// that has gone is computing a result nobody can receive.
	ctx    context.Context
	cancel context.CancelFunc

	done <-chan struct{}
}

func (w *worker) close() {
	if err := w.conn.Close(); err != nil {
		w.logger.Warn("close connection", "error", err)
	}
}

// disconnect reports an agent-side error to the peer before the connection is
// closed, as section 3.2.9 requires. The connection is being torn down either
// way, so a failure to send is logged rather than returned: it cannot change
// what happens next, and the error that prompted the disconnect is the one
// worth reporting.
//
// Only the first caller sends a frame. A NOTIFY goroutine that cannot write its
// ACK tears the connection down, which makes the read loop fail in turn; the
// peer is owed one AGENT-DISCONNECT describing the first error, not a second
// describing the consequence.
func (w *worker) disconnect(statusCode uint32, message string) {
	w.disconnectOnce.Do(func() {
		if err := w.sendAgentDisconnect(statusCode, message); err != nil {
			w.logger.Warn("send AgentDisconnect frame", "error", err)
		}
	})
}

// frameLimit is the ceiling for frames in either direction. Before the
// handshake settles one, the library's own maximum applies.
func (w *worker) frameLimit() uint32 {
	if w.maxFrameSize == 0 {
		return frame.MaxFrameSize
	}

	return w.maxFrameSize
}

// readTimeout is the handshake bound until the HELLO completes and the idle
// bound afterwards, which is how one deadline serves both of section 2.2's
// directives.
func (w *worker) readTimeout() time.Duration {
	if !w.ready {
		return w.timeouts.Handshake
	}

	return w.timeouts.Idle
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

// acquireSlot takes an in-flight slot, blocking while the connection is at its
// limit -- which is the backpressure: a worker parked here is not reading, so
// ACKs stop reaching HAProxy and its own "max-waiting-frames" (section 2.2)
// throttles it. Reports false if a drain began first.
//
// This is also why "a saturated connection still processes control frames"
// only holds up to the point the read loop parks here. The read deadline
// armed before the read that produced this frame was consumed by that read;
// nothing rearms it while this call blocks. So while parked in acquireSlot,
// neither a HAPROXY-DISCONNECT nor the idle timeout can be observed -- only a
// freed slot or done (drain) wakes this select. The guarantee is: the
// connection keeps servicing control frames while it is merely at its limit;
// once a further NOTIFY has been read on top of that, the read loop itself is
// blocked here until capacity frees up or a drain begins.
func (w *worker) acquireSlot() bool {
	if w.slots == nil {
		return true
	}

	// A drain that has already begun wins over a slot that happens to be free:
	// the select below picks at random when both are ready, which would make
	// "a NOTIFY parked on a slot is never dispatched" a coin flip.
	if w.shuttingDown() {
		return false
	}

	select {
	case w.slots <- struct{}{}:
		return true
	case <-w.done:
		return false
	}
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
	w.disconnect(statusCodeNormal, "agent is shutting down")

	return nil
}

// armReadDeadline bounds the next frame read. A zero timeout clears any
// deadline rather than setting one in the past.
func (w *worker) armReadDeadline() error {
	// A drain that began while this loop was between reads: catching it here is
	// a fast path that saves the syscall of arming a deadline this loop would
	// only have to expire again. It is not what closes the shutdown-wakeup
	// race; every interleaving this check catches is also caught by the
	// post-arm check below, which is the load-bearing one.
	if w.shuttingDown() {
		return w.conn.SetReadDeadline(time.Now())
	}

	var err error
	if d := w.readTimeout(); d > 0 {
		err = w.conn.SetReadDeadline(time.Now().Add(d))
	} else {
		err = w.conn.SetReadDeadline(time.Time{})
	}

	if err != nil {
		return err
	}

	// Re-check after arming: Shutdown's poke can land between the check above
	// and the SetReadDeadline just done, and the arm above; Idle == 0 arms
	// time.Time{}, an idle timeout arms a later deadline; would silently
	// erase or outlast that poke, parking this read with no way to wake it.
	// Agent.Shutdown closes `done` strictly before it pokes any connection's
	// deadline, so that ordering guarantees a poke able to land here already
	// has `done` closed, which is exactly what this second check observes. Do
	// not delete this as redundant with the check above: it is what makes the
	// poke's wakeup reliable rather than racy.
	if w.shuttingDown() {
		return w.conn.SetReadDeadline(time.Now())
	}

	return nil
}

// awaitFrame arms the read deadline and waits for the next frame to begin.
//
// A connection that still owes an ACK, or has just sent one, isn't idle, so the
// idle timeout starts over for as long as that is the case. It can only do so
// here, where nothing of the frame has been read yet: a frame that began to arrive
// has to be complete by the deadline. What else goes wrong is left to the read
// that follows, which runs into the same.
func (w *worker) awaitFrame(buf *bufio.Reader) error {
	for {
		if err := w.armReadDeadline(); err != nil {
			return err
		}

		_, err := buf.Peek(1)
		if !errors.Is(err, os.ErrDeadlineExceeded) || w.shuttingDown() {
			return nil
		}

		// In this order, which is the reverse of the one a handler finishes in. It
		// sets acked before it is no longer owed, so one that finishes right now is
		// either still counted, or has set acked by the time it is taken.
		owed := w.owed.Load()

		if acked := w.acked.Swap(false); !acked && owed == 0 {
			return nil
		}
	}
}

// readFailed tells the peer why the connection ends, if it is still there, and
// returns the error to log.
func (w *worker) readFailed(err error) error {
	switch {
	// The peer closed the connection between two frames.
	case err == io.EOF:
		return nil

	// This agent did, after an ACK that couldn't be sent. That has been logged.
	case w.conn.IsClosed():
		return nil

	// A drain wakes the read loop the same way an idle timeout does, so the flag
	// is what tells them apart. A shutdown must never report itself as section
	// 3.5's code 2.
	case errors.Is(err, os.ErrDeadlineExceeded) && w.shuttingDown():
		return w.drain()

	// The peer went quiet: before the handshake that is section 2.2's "timeout
	// hello", after it "timeout idle". Either way section 3.5's code 2 names it.
	case errors.Is(err, os.ErrDeadlineExceeded):
		w.disconnect(statusCodeTimeout, "timeout waiting for a frame")

	// A frame above the negotiated ceiling is code 3's own condition.
	case errors.Is(err, frame.ErrFrameTooBig):
		w.disconnect(statusCodeFrameTooBig, err.Error())

	case errors.Is(err, frame.ErrFragmented):
		w.disconnect(statusCodeFragmentation, err.Error())

	// Anything else Read rejects is a malformed frame.
	default:
		w.disconnect(statusCodeInvalidFrame, "invalid frame received")
	}

	return fmt.Errorf("error read frame: %w", err)
}

func (w *worker) run() error {
	defer w.cancel()
	defer w.close()

	buf := bufio.NewReader(w.conn.Reader())

	// One frame for all that are read. What a handler gets of it is decoded before
	// the next one is read into it.
	f := frame.NewFrame()

	for {
		if err := w.awaitFrame(buf); err != nil {
			if w.conn.IsClosed() {
				return nil
			}

			return fmt.Errorf("error set read deadline: %w", err)
		}

		if err := f.ReadLimit(buf, w.frameLimit(), frame.FromHAProxy); err != nil {
			return w.readFailed(err)
		}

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
func decode(f *frame.Frame) (list *kv.KV, messages *message.Messages, err error) {
	switch f.Type {
	case frame.TypeHAProxyHello, frame.TypeHAProxyDisconnect:
		list = kv.NewKV()

		if err = list.UnmarshalBinary(f.Payload); err != nil {
			return nil, nil, err
		}

		if err = checkHello(list); err != nil {
			return nil, nil, err
		}

	case frame.TypeNotify:
		messages = message.NewMessages()

		if err = messages.UnmarshalBinary(f.Payload); err != nil {
			messages.Reset()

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
		return false, w.readFailed(err)
	}

	switch f.Type {
	case frame.TypeHAProxyHello:
		if w.ready {
			w.disconnect(statusCodeInvalidFrame, "unexpected HAProxyHello frame, handshake already completed")
			return false, fmt.Errorf("worker already ready, but got HAProxyHello frame")
		}

		agreed, disconnectErr := negotiate(list, f.Len)
		if disconnectErr != nil {
			w.disconnect(disconnectErr.code, disconnectErr.message)
			return false, fmt.Errorf("handshake failed: %w", disconnectErr)
		}

		w.maxFrameSize = agreed.maxFrameSize

		// Kept for the Request the handler sees. Section 3.2.1 names engine-id
		// as the value an agent could group connections by; this agent does not
		// group them, so it is reported and nothing more.
		w.engineID, _ = list.GetAs[string](helloKeyEngineID)

		// No handler runs before the handshake is over, so nothing else reads this.
		if w.engineID != "" {
			w.logger = w.logger.With("engine", w.engineID)
		}

		if err := w.sendAgentHello(agreed); err != nil {
			// The AGENT-HELLO could not be written, so an AGENT-DISCONNECT
			// cannot be either. Section 3.2.3's "error during the HELLO
			// handshake" sequence is unreachable once the socket is failing.
			return false, fmt.Errorf("error send AgentHello frame: %w", err)
		}

		if healthcheck, _ := list.GetAs[bool](helloKeyHealthcheck); healthcheck {
			return true, nil
		}

		w.ready = true

		return false, nil

	case frame.TypeHAProxyDisconnect:
		if !w.ready {
			w.disconnect(statusCodeInvalidFrame, "unexpected HAProxyDisconnect frame before the handshake")
			return false, fmt.Errorf("worker not ready, but got HAProxyDisconnect frame")
		}

		err := w.sendAgentDisconnect(statusCodeNormal, "connection closed by server")

		// Only now, so that a slow logger doesn't keep the peer waiting.
		w.logDisconnect(list)

		if err != nil {
			return false, fmt.Errorf("error send AgentDisconnect frame: %w", err)
		}

		return true, nil

	case frame.TypeNotify:
		if !w.ready {
			messages.Reset()
			w.disconnect(statusCodeInvalidFrame, "unexpected Notify frame before the handshake")

			return false, fmt.Errorf("worker not ready, but got Notify frame")
		}

		// Backpressure rather than rejection: SPOP has no per-stream refusal.
		// An ACK carries actions only, and section 3.5's status codes travel in
		// an AGENT-DISCONNECT, which is connection-level and terminal, so there
		// is no way to tell HAProxy "this one NOTIFY is refused". The choice is
		// between slowing down and hanging up, and hanging up discards
		// in-flight ACKs for what is usually a transient spike.
		//
		// The gate is here, after the frame is decoded, and not on the read: a
		// saturated connection must still process a HAPROXY-DISCONNECT and
		// still take part in its own shutdown. Gating the read starves the
		// control path exactly when the connection is in most trouble.
		if !w.acquireSlot() {
			// The drain began while this NOTIFY waited for capacity. Not
			// dispatching it is the same policy as for one arriving after the
			// drain starts.
			messages.Reset()

			return true, w.drain()
		}

		// The goroutine owns the messages from here, and releases them when the
		// handler has returned and its ACK is written.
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
		w.disconnect(statusCodeInvalidFrame, "unexpected frame type")

		return false, fmt.Errorf("unexpected frame type: %v", f.Type)
	}
}
