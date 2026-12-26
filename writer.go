// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"sync/atomic"

	"github.com/go-spop/spop/internal/transport"
)

// writer writes the frames of one connection, which nothing but its goroutine does once
// the AGENT-HELLO is written.
//
// Section 3.2.9 makes the AGENT-DISCONNECT the last frame that a connection carries,
// and that is the order here by construction: finish gives the writer its last
// frame, which it writes after those that wait, and then it stops.
//
// The frames that wait are written at once. With pipelining (section 3.3) that is one
// write for the ACKs of the handlers that finished while the one before was written.
type writer struct {
	conn *transport.Conn

	// failed is called for a write that failed, if it wasn't the last one. Nothing
	// is written after it.
	failed func(err error)

	// frames has those to write. A handler waits here if the peer reads slower than
	// it is answered, which is the backpressure.
	frames chan []byte

	// last has the frame that the first call of finish was given, which is the one
	// that sets finished.
	last     chan []byte
	finished atomic.Bool

	// free has a few buffers of frames that were written, for the next ones.
	free chan []byte

	// stopped is closed when the goroutine ends, after which err isn't written.
	stopped chan struct{}
	err     error
}

// newWriter returns a writer for conn, with its goroutine running. It ends with
// finish, or when a write fails.
func newWriter(conn *transport.Conn, failed func(err error)) *writer {
	w := &writer{
		conn:    conn,
		failed:  failed,
		frames:  make(chan []byte, writerQueue),
		last:    make(chan []byte, 1),
		free:    make(chan []byte, keptBuffers),
		stopped: make(chan struct{}),
	}

	go w.run()

	return w
}

// buffer returns an empty buffer to encode a frame in, for send.
func (w *writer) buffer() []byte {
	select {
	case buf := <-w.free:
		return buf
	default:
		return nil
	}
}

// isStopped reports whether nothing is written anymore.
func (w *writer) isStopped() bool {
	select {
	case <-w.stopped:
		return true
	default:
		return false
	}
}

// isFinished reports whether finish was called, after which an ACK may not be written
// anymore. It is true before the last frame is written.
func (w *writer) isFinished() bool {
	return w.finished.Load()
}

// send has the frame written after those that wait. The writer owns it from here.
// The error is errAfterDisconnect if nothing is written anymore.
func (w *writer) send(frame []byte) error {
	// First, as the select takes any of the two that are possible.
	if w.isStopped() {
		return errAfterDisconnect
	}

	select {
	case w.frames <- frame:
		return nil
	case <-w.stopped:
		return errAfterDisconnect
	}
}

// finish has the frames that wait written, then last if there is one, and returns
// when that is done and the writer has stopped. Only the first call has its frame
// written. The error is that of this last write. One of a write before it has been
// given to failed, and isn't returned again.
func (w *writer) finish(last []byte) error {
	if w.finished.Swap(true) {
		<-w.stopped

		return nil
	}

	w.last <- last

	<-w.stopped

	return w.err
}

func (w *writer) run() {
	defer close(w.stopped)

	var buf []byte

	for {
		select {
		case frame := <-w.frames:
			buf = w.waiting(w.take(buf[:0], frame))

			if err := w.conn.WriteFrame(buf); err != nil {
				w.failed(err)

				return
			}

			buf = reusable(buf)
		case last := <-w.last:
			if buf = append(w.waiting(buf[:0]), last...); len(buf) != 0 {
				w.err = w.conn.WriteFrame(buf)
			}

			return
		}
	}
}

// waiting appends the frames that wait to buf. Those that come in the meantime can be
// among them, but no more than there is room for in the queue: a write is never put off
// for longer by handlers that keep it full.
func (w *writer) waiting(buf []byte) []byte {
	for range writerQueue {
		select {
		case frame := <-w.frames:
			buf = w.take(buf, frame)
		default:
			return buf
		}
	}

	return buf
}

// take appends frame to buf, and keeps its buffer for another one if there is room.
func (w *writer) take(buf, frame []byte) []byte {
	buf = append(buf, frame...)

	if frame = reusable(frame); frame != nil {
		select {
		case w.free <- frame:
		default:
		}
	}

	return buf
}

// reusable returns buf without what is in it, or nil if it is too large to keep.
func reusable(buf []byte) []byte {
	if cap(buf) > keptSize {
		return nil
	}

	return buf[:0]
}
