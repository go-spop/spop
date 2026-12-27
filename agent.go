// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/transport"
)

// Option configures an Agent. Options are variadic so adding one never breaks
// an existing New call.
type Option func(*Agent)

// WithHandshakeTimeout bounds the HELLO exchange. Zero disables it.
func WithHandshakeTimeout(d time.Duration) Option {
	return func(a *Agent) { a.timeouts.Handshake = d }
}

// WithIdleTimeout closes a connection that has carried no frame for d, unless a
// handler is still running. Zero, the default, disables it.
//
// WARNING: HAProxy keeps connections to use them again, and can send a NOTIFY at
// the moment the agent closes one. That request then fails. If this is needed, set
// it to much more than HAProxy keeps an idle connection for. Since 3.1 that is up
// to "pool-purge-delay" of the server, 5 seconds by default, after which it closes
// half of them each time. Before that it is "timeout idle" of the spoe-agent (SPOE
// section 2.2).
func WithIdleTimeout(d time.Duration) Option {
	return func(a *Agent) { a.timeouts.Idle = d }
}

// WithHandlerTimeout bounds how long a handler has for one request, from when it
// is called: its context expires after d. Zero, the default, disables it.
//
// A handler has to return when its context is done, as the agent can't stop it, and
// it has to return the error of the context. That fails the request, and the variable
// for errors is 1, as it is when "timeout processing" of the spoe-agent expires (SPOE
// section 2.2). A handler that returns nil has answered, however late, and its actions
// are sent. Set it below that timeout, after which HAProxy doesn't wait for the answer
// anymore.
func WithHandlerTimeout(d time.Duration) Option {
	return func(a *Agent) { a.timeouts.Handler = d }
}

// WithWriteTimeout bounds a single payload write. Zero disables it.
func WithWriteTimeout(d time.Duration) Option {
	return func(a *Agent) { a.timeouts.Write = d }
}

// WithMaxFrameSize sets the largest frame that the agent agrees to, in bytes. A
// connection uses that or what HAProxy asks for with "max-frame-size" of its
// spoe-agent, whichever is lower (section 3.2.5). It is [MaxFrameSize] by default,
// and with zero.
//
// What is below 256 counts as 256, which is the least that section 3.2 allows, and
// what is above MaxFrameSize as that.
//
// A frame is all that a request can have of a message and its arguments, and all
// that its answer can have of actions. HAProxy doesn't send what doesn't fit, so set
// this for what the messages need, and not lower.
func WithMaxFrameSize(n uint32) Option {
	if n == 0 {
		n = MaxFrameSize
	}

	n = min(max(n, frame.MinFrameSize), MaxFrameSize)

	return func(a *Agent) { a.maxFrameSize = n }
}

// WithMaxInFlight bounds how many NOTIFY handlers one connection may run at
// once. Set it at or below HAProxy's own "max-waiting-frames". Zero or less
// disables the limit.
//
// At the limit a NOTIFY waits for a handler to finish, which is the
// backpressure: SPOP has no way to refuse a single NOTIFY, so slowing down is
// the only alternative to hanging up. A NOTIFY that waits keeps burning that
// stream's share of HAProxy's "timeout processing", so setting this well below
// "max-waiting-frames" is choosing SPOE's on-error handling over letting
// goroutines pile up, and should be a deliberate choice rather than a
// surprise.
//
// As many as may run may wait, and the connection is still read meanwhile: it
// answers a HAPROXY-DISCONNECT and notices that the peer has gone, which also
// tells the handlers through their context. Only when that many wait as well
// does the connection stop reading its socket, which has two consequences
// beyond throughput. The peer closing its side is never noticed: there is no
// read in flight to hit EOF, so the connection stays in the agent's roster,
// keeps its WaitGroup count, and -- with WithMaxConnections -- keeps its
// connection slot, all until Shutdown tears it down. And WithIdleTimeout does
// not help: a connection that has a handler running is not idle, so the
// timeout an operator would naturally reach for to bound a stuck connection is
// inert in exactly this state.
func WithMaxInFlight(n int) Option {
	return func(a *Agent) { a.maxInFlight = n }
}

// WithMaxConnections bounds how many connections the agent serves at once. At
// the limit it stops accepting until a slot frees. Zero or less, the default,
// disables the limit: legitimate pool sizes vary per deployment, and a default
// guessed low presents as HAProxy being unable to open the pool it is
// configured for.
//
// The limit is shared across every Serve call on this Agent, not per listener.
// Each Serve loop accepts a connection first and then waits for its turn, so at the
// limit one connection for each listener is accepted and not served yet. To HAProxy
// that is the same as one that waits in the backlog of the listener: its HELLO is
// answered when another connection ends.
func WithMaxConnections(n int) Option {
	return func(a *Agent) { a.maxConnections = n }
}

// WithErrorVariable sets the name of the variable that tells HAProxy that a request
// failed, which is when the handler returned an error, or when its actions can't be sent.
// It is set for the transaction, and is "error" by default.
//
// Use the name that "option set-on-error" of the spoe-agent has (SPOE section 2.2). The
// rules for errors of HAProxy then apply to those of the agent too. The value is 259 if
// the actions were too large for a frame, and 355 for anything else, which is what HAProxy
// sets if an agent disconnects with these errors. It is 1 if the error is
// [context.DeadlineExceeded], which is what HAProxy sets when it has waited too long.
//
// Keep the name short. If the answer that sets it doesn't fit in a frame, nothing can be
// sent for a request that failed, and the connection is closed as it was before.
//
// WARNING: To HAProxy this is an answer like any other. If its rules look for another
// name, only one that denies what the agent hasn't allowed stops the request.
func WithErrorVariable(name string) Option {
	return func(a *Agent) { a.errorVariable = name }
}

// WithErrorHandler has handler add to the answer of a request that failed. The variable
// for errors is always set. The handler can give it another value, but not unset it. If what it
// adds can't be sent, the answer is that variable alone.
func WithErrorHandler(handler ErrorHandler) Option {
	return func(a *Agent) { a.errorHandler = handler }
}

// WithLogger sets what the agent logs to. That is [slog.Default] without it, and
// with nil.
//
// A request that failed is an error, and so is a listener that can't accept for now.
// A connection that ended in another way than HAProxy or Shutdown closing it is a
// warning, with the address of HAProxy as "remote" and its "engine-id" as "engine".
//
// What HAProxy and a handler put in a record is not escaped by the agent. The handlers
// of [slog] do that, and one of another package has to as well.
func WithLogger(logger *slog.Logger) Option {
	return func(a *Agent) { a.logger = logger }
}

// NewAgent returns an Agent that calls handler for every NOTIFY frame. The frame is
// acknowledged when it returns, with the actions of the request.
func NewAgent(handler Handler, opts ...Option) *Agent {
	ctx, cancel := context.WithCancelCause(context.Background())

	agent := &Agent{
		handler: handler,
		timeouts: timeouts{
			Handshake: DefaultHandshakeTimeout,
			Write:     DefaultWriteTimeout,
		},
		maxInFlight:  DefaultMaxInFlight,
		maxFrameSize: MaxFrameSize,
		ctx:          ctx,
		cancel:       cancel,
		done:         make(chan struct{}),
		drained:      make(chan struct{}),
		conns:        make(map[*transport.Conn]struct{}),
	}

	for _, opt := range opts {
		opt(agent)
	}

	// Built after the options, which are what decide the capacity. A
	// non-positive value must leave this nil rather than produce a
	// zero-capacity channel that would block on the first acquire.
	if agent.maxConnections > 0 {
		agent.connSlots = make(chan struct{}, agent.maxConnections)
	}

	return agent
}

// Agent is an SPOA: it serves the connections of HAProxy.
type Agent struct {
	handler       Handler
	errorVariable string
	errorHandler  ErrorHandler
	logger        *slog.Logger
	timeouts      timeouts

	maxFrameSize   uint32
	maxInFlight    int
	maxConnections int

	// connSlots bounds the connections served at once. Nil when unlimited: a
	// send on a nil channel blocks forever, which is the exact opposite of
	// disabled, so every use goes through acquireConn/releaseConn.
	connSlots chan struct{}

	// ctx parents every worker's connection context. Cancelling it reaches
	// every handler still running, which is what lets the force close at grace
	// expiry stop work rather than orphan it.
	ctx    context.Context
	cancel context.CancelCauseFunc

	// done is closed when the drain begins. Workers leave their read loops on
	// it.
	done chan struct{}

	// drained is closed when the listeners are closed and the worker of every
	// connection has returned, which each Shutdown waits for.
	drained chan struct{}

	mu        sync.Mutex
	draining  bool
	listeners []net.Listener
	conns     map[*transport.Conn]struct{}
	wg        sync.WaitGroup
}

// log returns the logger, which is the default one of the moment if none was set.
func (agent *Agent) log() *slog.Logger {
	if agent.logger == nil {
		return slog.Default()
	}

	return agent.logger
}

func nextAcceptBackoff(d time.Duration) time.Duration {
	if d == 0 {
		return minAcceptBackoff
	}

	if d *= 2; d > maxAcceptBackoff {
		return maxAcceptBackoff
	}

	return d
}

// isTransientAcceptError reports whether Accept can be expected to succeed
// again after a pause.
func isTransientAcceptError(err error) bool {
	// Deliberately not net.Error, whose interface still carries the deprecated
	// Temporary method: this asks the one question worth asking, and accepts
	// any error able to answer it.
	if timeout, ok := errors.AsType[interface {
		error
		Timeout() bool
	}](err); ok && timeout.Timeout() {
		return true
	}

	for _, transient := range transientAcceptErrors {
		if errors.Is(err, transient) {
			return true
		}
	}

	return false
}

// pause waits out an accept backoff, reporting false if a drain began first.
// Sleeping outright would make a shutdown sit through up to a second of a delay
// that exists only to throttle a listener nobody is accepting from any more.
func (agent *Agent) pause(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return true
	case <-agent.done:
		return false
	}
}

// acquireConn takes a connection slot for a connection that was accepted, blocking
// while the agent is at its limit. Reports false if a drain began first: a Serve
// parked here is not in Accept, so closing the listener cannot wake it and only the
// done channel can.
func (agent *Agent) acquireConn() bool {
	if agent.connSlots == nil {
		return true
	}

	// Not load-bearing the way the equivalent check of acquireSlot is: every
	// path below that follows a lost race already handles a drain correctly.
	// This is a fast path for determinism, matching the other gate, so the two
	// semaphores do not read as having diverged by oversight.
	if agent.isDraining() {
		return false
	}

	select {
	case agent.connSlots <- struct{}{}:
		return true
	case <-agent.done:
		return false
	}
}

func (agent *Agent) releaseConn() {
	if agent.connSlots == nil {
		return
	}

	<-agent.connSlots
}

// Serve accepts connections from listener until that fails or Shutdown is called,
// which makes it return ErrShutdown.
func (agent *Agent) Serve(listener net.Listener) error {
	if !agent.addListener(listener) {
		return ErrShutdown
	}

	var backoff time.Duration

	for {
		conn, err := listener.Accept()
		if err != nil {
			if agent.isDraining() {
				return ErrShutdown
			}

			if isTransientAcceptError(err) {
				backoff = nextAcceptBackoff(backoff)
				agent.log().Error("accept failed, retrying", "delay", backoff, "error", err)

				if !agent.pause(backoff) {
					return ErrShutdown
				}

				continue
			}

			return err
		}

		// The condition cleared, so the next failure starts from the floor
		// again rather than from whatever this one grew to.
		backoff = 0

		// After the accept, so that a listener which has nothing to accept doesn't
		// hold a slot that another one could use. Every path below that does not
		// reach the worker goroutine has to release this.
		if !agent.acquireConn() {
			// The drain began while this connection waited for its turn. It has not
			// shaken hands, so there is nothing to say goodbye to.
			if err := conn.Close(); err != nil {
				agent.log().Warn("close connection", "error", err)
			}

			return ErrShutdown
		}

		c := transport.NewConn(conn)
		c.SetWriteTimeout(agent.timeouts.Write)

		tracked := agent.track(c, func() {
			defer agent.releaseConn()

			serve(c, connConfig{
				Handler:       agent.handler,
				ErrorVariable: agent.errorVariable,
				ErrorHandler:  agent.errorHandler,
				Logger:        agent.log(),
				timeouts:      agent.timeouts,
				MaxFrameSize:  agent.maxFrameSize,
				MaxInFlight:   agent.maxInFlight,
				Done:          agent.done,
				BaseContext:   agent.ctx,
			})
		})
		if !tracked {
			agent.releaseConn()

			// The drain began between Accept and here. This connection has not
			// shaken hands, so there is nothing to say goodbye to.
			if err := c.Close(); err != nil {
				agent.log().Warn("close connection", "error", err)
			}

			return ErrShutdown
		}
	}
}

// Shutdown stops accepting, lets in-flight handlers finish and their ACKs go
// out, says goodbye on every connection, and closes. It returns ctx.Err() if
// the grace period expires first, having cancelled the handlers and closed the
// connections still running.
//
// That drain-and-ACK promise only holds for connections that survive to be
// drained. A peer that has already closed its side (common: HAProxy is
// usually being stopped too) makes its worker exit via EOF with nothing left
// to deliver an ACK to, so that worker cancels its still-running handlers
// immediately instead of waiting for them. A nil return therefore does not
// promise every handler ran to completion; only that none was left running
// past the grace period.
//
// Serve returns ErrShutdown as soon as the listener closes; it does not wait
// for the drain. Every call of Shutdown does, for as long as its own ctx allows:
// the one whose grace period expires first closes the connections for all.
func (agent *Agent) Shutdown(ctx context.Context) error {
	agent.mu.Lock()

	// Only the first call begins the drain. One after it waits for the same.
	first := !agent.draining

	var (
		listeners []net.Listener
		conns     []*transport.Conn
	)

	if first {
		// Set before anything else, and under the same mutex track takes. That is
		// what keeps a connection from being counted once the wait below began. It
		// also establishes the ordering the deadline poke below depends on: this
		// close happens-before any poke, so a read loop that the poke wakes sees
		// `done` closed, and takes it for the drain that it is and not for a
		// timeout.
		agent.draining = true
		close(agent.done)

		listeners = agent.listeners
		agent.listeners = nil

		conns = agent.liveConns()
	}

	agent.mu.Unlock()

	for _, l := range listeners {
		if err := l.Close(); err != nil {
			agent.log().Warn("close listener", "error", err)
		}
	}

	// Only now, so that another call doesn't return while a listener is still open.
	if first {
		go func() {
			agent.wg.Wait()
			close(agent.drained)
		}()
	}

	// Wake every read loop without touching the socket's writability, so a
	// woken worker can still write the ACKs it owes and its goodbye.
	for _, c := range conns {
		// A connection can close by itself in the meantime, and needs no waking then.
		if err := c.SetReadDeadline(time.Now()); err != nil && !errors.Is(err, net.ErrClosed) {
			agent.log().Warn("wake read loop", "error", err)
		}
	}

	select {
	case <-agent.drained:
		// Every handler has either returned on its own or been cancelled by
		// its worker (a connection the peer already closed cancels its
		// handlers immediately rather than waiting for them), so this only
		// releases the context's own resources.
		agent.cancel(ErrShutdown)

		return nil

	case <-ctx.Done():
		// Cancel before closing, so a handler that watches its context gets the
		// signal a moment ahead of its socket dying.
		agent.cancel(ErrShutdown)
		agent.closeAll()

		return ctx.Err()
	}
}

// liveConns snapshots the roster. Callers hold agent.mu.
func (agent *Agent) liveConns() []*transport.Conn {
	conns := make([]*transport.Conn, 0, len(agent.conns))
	for c := range agent.conns {
		conns = append(conns, c)
	}

	return conns
}

// closeAll tears down whatever survived the grace period.
func (agent *Agent) closeAll() {
	agent.mu.Lock()
	conns := agent.liveConns()
	agent.mu.Unlock()

	for _, c := range conns {
		if err := c.Close(); err != nil {
			agent.log().Warn("close connection", "error", err)
		}
	}
}

// track registers a connection so Shutdown can reach it, and has serve called for
// it, which Shutdown waits for. It reports false once the drain has begun, and serve
// is not called then.
func (agent *Agent) track(c *transport.Conn, serve func()) bool {
	agent.mu.Lock()
	defer agent.mu.Unlock()

	if agent.draining {
		return false
	}

	agent.conns[c] = struct{}{}

	agent.wg.Go(func() {
		// So that the roster doesn't grow with connections the peer closed long
		// ago.
		defer agent.forget(c)

		serve()
	})

	return true
}

// forget deregisters a connection whose worker has finished.
func (agent *Agent) forget(c *transport.Conn) {
	agent.mu.Lock()
	defer agent.mu.Unlock()

	delete(agent.conns, c)
}

func (agent *Agent) addListener(l net.Listener) bool {
	agent.mu.Lock()
	defer agent.mu.Unlock()

	if agent.draining {
		return false
	}

	agent.listeners = append(agent.listeners, l)

	return true
}

func (agent *Agent) isDraining() bool {
	agent.mu.Lock()
	defer agent.mu.Unlock()

	return agent.draining
}
