// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package transport

import (
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"time"
)

// Conn is one connection to a peer. One goroutine reads from it and one writes to
// it; any may close it.
type Conn struct {
	conn net.Conn

	closed       atomic.Bool
	writeTimeout atomic.Int64
}

// NewConn returns a Conn for c.
func NewConn(c net.Conn) *Conn {
	return &Conn{conn: c}
}

// RemoteAddr returns the address of the peer, to tell connections apart in the log.
func (c *Conn) RemoteAddr() net.Addr {
	return c.conn.RemoteAddr()
}

// Reader exposes the connection for the read loop, which is single-threaded per
// connection and needs no serialisation.
func (c *Conn) Reader() io.Reader {
	return c.conn
}

// WriteFrame writes what is encoded, which is one frame or more. A write timeout,
// when set, bounds it, and is cleared afterwards so that it never leaks into a later
// write. A short write leaves the peer parsing garbage, so it is an error.
func (c *Conn) WriteFrame(frame []byte) error {
	if c.IsClosed() {
		return fmt.Errorf("connection is closed")
	}

	if d := c.WriteTimeout(); d > 0 {
		if err := c.conn.SetWriteDeadline(time.Now().Add(d)); err != nil {
			return err
		}

		defer func() { _ = c.conn.SetWriteDeadline(time.Time{}) }()
	}

	n, err := c.conn.Write(frame)
	if err != nil {
		return err
	}

	if n != len(frame) {
		return io.ErrShortWrite
	}

	return nil
}

// Close closes the connection. Only the first call does, and has its error.
func (c *Conn) Close() error {
	if c.closed.Swap(true) {
		return nil
	}

	return c.conn.Close()
}

// IsClosed reports whether Close was called.
func (c *Conn) IsClosed() bool {
	return c.closed.Load()
}

// SetWriteTimeout sets how long a write may take. Zero or less is no limit.
func (c *Conn) SetWriteTimeout(d time.Duration) {
	c.writeTimeout.Store(int64(d))
}

// WriteTimeout returns how long a write may take.
func (c *Conn) WriteTimeout() time.Duration {
	return time.Duration(c.writeTimeout.Load())
}

// SetReadDeadline lets the read loop bound its own next read, and is also how
// Agent.Shutdown wakes a read blocked in that loop without closing the
// socket, so an in-flight ACK can still go out. That cross-goroutine call is
// by design; the drain poke comes from Shutdown, the arm from the read loop;
// and it is sound because [net.Conn]'s deadline setters are documented as
// safe for concurrent use.
func (c *Conn) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}
