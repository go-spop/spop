// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"sync"
	"sync/atomic"
)

// inflight has the requests of one connection that are not answered yet: how many
// there are, how many may run and wait, and when all are done. The zero value has no
// limit, and no drain or end of a connection to look for.
type inflight struct {
	// requests is what wait waits for, and count is the same number to look at.
	requests sync.WaitGroup
	count    atomic.Int32

	// slots bounds the handlers that run at once, and backlog the requests that
	// wait for one of the slots. Both are nil without a limit: a send on a nil
	// channel blocks forever, which is the exact opposite of disabled, so each use
	// looks for nil first.
	slots   chan struct{}
	backlog chan struct{}

	// done is closed when the agent begins to drain, and ctx is done when the
	// connection has ended. No handler starts after either.
	done <-chan struct{}
	ctx  context.Context

	// ended reports whether the connection is about to end, with its last frame at
	// the writer. ctx is only done after that one is written. It can be nil.
	ended func() bool
}

// init has f run limit handlers at once, and has as many requests wait. Zero or less
// is no limit. It is called before anything else.
func (f *inflight) init(ctx context.Context, done <-chan struct{}, limit int) {
	f.ctx, f.done = ctx, done

	if limit > 0 {
		f.slots = make(chan struct{}, limit)
		f.backlog = make(chan struct{}, limit)
	}
}

// admit takes a place in the backlog for a request, which it has until its handler
// has a slot. It blocks while the backlog is full, and reports false if a drain began
// first.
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
// peer has sent twice as many as may run. A read loop parked here is not reading, so
// HAProxy's own "max-waiting-frames" (section 2.2) throttles it, and only room in
// the backlog or a drain wakes it.
func (f *inflight) admit() bool {
	if f.backlog == nil {
		return true
	}

	// A drain that has already begun wins over room that happens to be there: the
	// select below picks at random when both are ready.
	if f.draining() {
		return false
	}

	select {
	case f.backlog <- struct{}{}:
		return true
	case <-f.done:
		return false
	}
}

// add counts a request that was admitted, until finish is called for it. Only the
// goroutine that calls wait may call it.
//
// Not the Go method of the WaitGroup, which needs a closure for each request.
func (f *inflight) add() {
	f.count.Add(1)
	f.requests.Add(1)
}

// finish is for a request that is answered, or that is not going to be. What its
// goroutine does last is still before that, which is what the idle timeout needs of
// it.
func (f *inflight) finish() {
	f.count.Add(-1)
	f.requests.Done()
}

// pending returns the number of requests that are not answered yet.
func (f *inflight) pending() int32 {
	return f.count.Load()
}

// wait returns when no request is left. Only the goroutine that calls add may call
// it, so the two can't race.
func (f *inflight) wait() {
	f.requests.Wait()
}

// acquire takes a slot for the handler of a request, blocking while as many run as
// may, and gives the place in the backlog to another request. It reports false if a
// drain began first, or if the connection ended: the request is not answered then,
// which is the same policy as for one that arrives after the drain starts.
func (f *inflight) acquire() bool {
	if f.slots == nil {
		return !f.over()
	}

	defer func() { <-f.backlog }()

	// A drain that has already begun wins over a slot that happens to be free, as
	// does the end of the connection: the select below picks at random when both
	// are ready, which would make "a NOTIFY parked on a slot is never dispatched" a
	// coin flip. Checked again with the slot, for one that began in between.
	if f.over() {
		return false
	}

	select {
	case f.slots <- struct{}{}:
		if f.over() {
			<-f.slots

			return false
		}

		return true
	case <-f.done:
		return false
	case <-f.ctx.Done():
		return false
	}
}

// release gives the slot back, once the handler has returned and its ACK is with
// the writer, which has a handler wait if the peer doesn't read what it is sent.
func (f *inflight) release() {
	if f.slots != nil {
		<-f.slots
	}
}

// draining reports whether the agent has begun draining. A nil done channel blocks
// forever, so the default branch is taken and the answer is false.
func (f *inflight) draining() bool {
	select {
	case <-f.done:
		return true
	default:
		return false
	}
}

// over reports whether no handler is to start anymore.
func (f *inflight) over() bool {
	return f.draining() || f.ended != nil && f.ended() || f.ctx != nil && f.ctx.Err() != nil
}
