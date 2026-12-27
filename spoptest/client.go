// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"bufio"
	"cmp"
	"context"
	"encoding"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frame"
)

// Client is the HAProxy side of one connection to an agent. Its methods can be called
// from several goroutines at once, and each waits for no longer than its context
// allows. Frames that the agent sends are read by a goroutine of the client, which
// starts with the first frame that is sent and ends when the connection does.
type Client struct {
	conn   net.Conn
	reader io.Reader
	hello  hello

	// maxFrameSize is what the agent agreed to, and zero before that.
	maxFrameSize atomic.Uint32

	// writing has a value for the write of one frame, so that frames of different
	// goroutines aren't mixed. It is no mutex, as the wait for it ends with a context.
	writing chan struct{}

	// start has the frames of the agent read, and stopped is closed when that ended.
	start   sync.Once
	stopped chan struct{}

	// mu is for what follows it.
	mu sync.Mutex

	// greeting is where what the AGENT-HELLO was found to be goes, and nil when
	// none is waited for.
	greeting chan error

	// pending has each NOTIFY that is sent and not answered yet.
	pending map[notify]*Pending

	// err is why no frame is read anymore, which failed is closed with.
	err    error
	failed chan struct{}
}

// Pending is a NOTIFY frame that was sent, and which the agent has yet to answer.
type Pending struct {
	client *Client
	acked  chan []byte
}

// notify is what tells one NOTIFY from another, and what its ACK has too.
type notify struct {
	streamID, frameID uint64
}

// NewClient returns a Client for conn, which is already connected to the agent.
func NewClient(conn net.Conn, options ...Option) *Client {
	c := &Client{
		conn:   conn,
		reader: bufio.NewReader(conn),
		// Section 3.2.4 requires the "Major.Minor" format, not a bare major.
		hello:   hello{versions: "2.0", maxFrameSize: 16 * 1024},
		writing: make(chan struct{}, 1),
		stopped: make(chan struct{}),
		pending: map[notify]*Pending{},
		failed:  make(chan struct{}),
	}

	for _, option := range options {
		option(&c.hello)
	}

	return c
}

// Hello sends the HAPROXY-HELLO frame and checks the AGENT-HELLO that answers it. It
// returns a [*spop.DisconnectError] if the agent disconnects instead, and ErrInFlight
// if another is not answered yet, which is also the case for one that was given up on.
func (c *Client) Hello(ctx context.Context) error {
	list := spop.NewKV()

	list.Add(frame.KeySupportedVersions, c.hello.versions)
	list.Add(frame.KeyMaxFrameSize, c.hello.maxFrameSize)
	list.Add(frame.KeyCapabilities, c.hello.capabilities)

	if c.hello.engineID != "" {
		list.Add(frame.KeyEngineID, c.hello.engineID)
	}

	if c.hello.healthcheck {
		list.Add(frame.KeyHealthcheck, true)
	}

	greeting := make(chan error, 1)

	err := c.send(ctx, frame.TypeHAProxyHello, 0, 0, list, func() error {
		if c.greeting != nil {
			return fmt.Errorf("%w: the HAPROXY-HELLO", ErrInFlight)
		}

		c.greeting = greeting

		return nil
	})
	if err != nil {
		return err
	}

	select {
	case err := <-greeting:
		return err
	case <-c.failed:
		select {
		case err := <-greeting:
			return err
		default:
			return c.failure()
		}
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// greet checks the AGENT-HELLO. It is called where the frames are read, so that the
// size that was agreed on is there for the frame after it.
func (c *Client) greet(response *frame.Frame) error {
	if response.FrameID != 0 || response.StreamID != 0 {
		return fmt.Errorf("%w: the AGENT-HELLO is for stream %d frame %d", ErrUnexpectedFrame, response.StreamID, response.FrameID)
	}

	answer := spop.NewKV()

	if err := answer.UnmarshalBinary(response.Payload); err != nil {
		return fmt.Errorf("error read AgentHello frame: %w", err)
	}

	return c.agree(answer)
}

// agree checks the version of the AGENT-HELLO and keeps its max-frame-size. Section
// 3.2.5 on the size: "It must be lower or equal to the value in the HAPROXY-HELLO
// frame. This value will be used for all subsequent frames". It is an UINT32.
func (c *Client) agree(list *spop.KV) error {
	version, _ := list.Get(frame.KeyVersion)

	if text, ok := version.Text(); !ok || !c.offers(text) {
		return fmt.Errorf("%w: it is %s %q, and %q was offered", ErrVersion, version.Kind(), version, c.hello.versions)
	}

	value, _ := list.Get(frame.KeyMaxFrameSize)

	number, ok := value.Uint()
	if !ok || number > math.MaxUint32 || (value.Kind() != spop.KindUint32 && !c.hello.anyInteger) {
		return fmt.Errorf("%w: it is %s %s", ErrMaxFrameSize, value.Kind(), value)
	}

	size := uint32(number)

	if size < frame.MinFrameSize || size > c.hello.maxFrameSize {
		return fmt.Errorf("%w: it is %d, which is not from %d to the %d that was offered", ErrMaxFrameSize, size, frame.MinFrameSize, c.hello.maxFrameSize)
	}

	c.maxFrameSize.Store(size)

	return nil
}

// offers reports whether version is one that the agent can choose. Section 3.2.5: "It
// must follow the format "Major.Minor" and it must be lower or equal than one of major
// versions announced by HAProxy".
func (c *Client) offers(version string) bool {
	major, minor, ok := parseVersion(version)
	if !ok {
		return false
	}

	for offered := range strings.SplitSeq(c.hello.versions, ",") {
		if m, n, ok := parseVersion(strings.TrimSpace(offered)); ok && m == major && minor <= n {
			return true
		}
	}

	return false
}

func parseVersion(version string) (major, minor uint64, ok bool) {
	first, second, found := strings.Cut(version, ".")
	if !found {
		return 0, 0, false
	}

	major, err := strconv.ParseUint(first, 10, 64)
	if err != nil {
		return 0, 0, false
	}

	minor, err = strconv.ParseUint(second, 10, 64)

	return major, minor, err == nil
}

func (c *Client) frameLimit() uint32 {
	return cmp.Or(c.maxFrameSize.Load(), frame.MaxFrameSize)
}

// send sends a frame of that type with payload, unless the agent doesn't accept its
// size. It gives up when ctx is done, and the client can't be used after that, as a
// part of the frame may have been sent: each call then returns the same error.
//
// expect is called just before the frame is sent, with mu held, to have its answer
// waited for. Nothing is sent if it returns an error. It isn't called for a frame that
// was given up on before its turn, so the agent can't answer one that it wasn't sent.
func (c *Client) send(ctx context.Context, frameType frame.Type, streamID, frameID uint64, payload encoding.BinaryAppender, expect func() error) error {
	buf, err := payload.AppendBinary(frame.AppendHeader(nil, frameType, streamID, frameID))
	if err != nil {
		return err
	}

	if length := frame.SetLength(buf); length > c.frameLimit() {
		return fmt.Errorf("%w: %d exceeds the %d byte maximum", frame.ErrFrameTooBig, length, c.frameLimit())
	}

	c.start.Do(func() { go c.run() })

	select {
	case c.writing <- struct{}{}:
	case <-c.failed:
		return c.failure()
	case <-ctx.Done():
		return context.Cause(ctx)
	}

	defer func() { <-c.writing }()

	if err = ctx.Err(); err != nil {
		return context.Cause(ctx)
	}

	if err = c.expect(expect); err != nil {
		return err
	}

	// A context that is done ends the write, with a deadline that has passed.
	interrupted := make(chan struct{})

	stop := context.AfterFunc(ctx, func() {
		defer close(interrupted)

		_ = c.conn.SetWriteDeadline(time.Unix(1, 0))
	})

	_, err = c.conn.Write(buf)

	if !stop() {
		<-interrupted

		// The frame was sent all the same, so there can be another.
		if err == nil {
			_ = c.conn.SetWriteDeadline(time.Time{})
		} else {
			err = context.Cause(ctx)
		}
	}

	if err != nil {
		c.fail(fmt.Errorf("error write frame: %w", err))

		// It can have failed before, which is then what ended the write.
		return c.failure()
	}

	return nil
}

// expect calls expect, unless the client failed: the agent doesn't read anymore then,
// or a part of a frame is all that it had.
func (c *Client) expect(expect func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.err != nil {
		return c.err
	}

	return expect()
}

// run reads the frames of the agent until one can't be read, or until the agent
// disconnects.
func (c *Client) run() {
	defer close(c.stopped)

	for {
		f := frame.NewFrame()

		if err := f.ReadLimit(c.reader, c.frameLimit(), frame.FromAgent); err != nil {
			c.fail(fmt.Errorf("error read frame: %w", err))

			return
		}

		if err := c.deliver(f); err != nil {
			c.fail(err)

			return
		}
	}
}

// deliver gives f to what waits for it. It returns an error if nothing does, and a
// [*spop.DisconnectError] for an AGENT-DISCONNECT.
func (c *Client) deliver(f *frame.Frame) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// A write failed, and what is not answered by then has failed with it.
	if c.err != nil {
		return c.err
	}

	switch {
	case f.Type == frame.TypeAgentDisconnect:
		list := spop.NewKV()

		if err := list.UnmarshalBinary(f.Payload); err != nil {
			return fmt.Errorf("error read AgentDisconnect frame: %w", err)
		}

		return newDisconnectError(list)
	case c.greeting != nil:
		if f.Type != frame.TypeAgentHello {
			return fmt.Errorf("%w: type %v in place of the AGENT-HELLO", ErrUnexpectedFrame, f.Type)
		}

		greeting := c.greeting
		c.greeting = nil

		greeting <- c.greet(f)

		return nil
	case f.Type != frame.TypeAgentAck:
		return fmt.Errorf("%w: type %v", ErrUnexpectedFrame, f.Type)
	}

	id := notify{f.StreamID, f.FrameID}

	// Section 3.2.7: the stream and the frame of the NOTIFY have to be used.
	p, ok := c.pending[id]
	if !ok {
		return fmt.Errorf("%w: an ACK for stream %d frame %d, which no NOTIFY waits for", ErrUnexpectedFrame, f.StreamID, f.FrameID)
	}

	delete(c.pending, id)

	p.acked <- f.Payload

	return nil
}

// fail keeps the first reason that the connection can't be used anymore, and ends the
// write of a frame that the agent may never read.
func (c *Client) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.err != nil {
		return
	}

	c.err = err

	close(c.failed)

	_ = c.conn.SetWriteDeadline(time.Unix(1, 0))
}

func (c *Client) failure() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.err
}

// Notify sends a NOTIFY frame without messages and waits for it to be acknowledged.
// It doesn't look at the actions, so it can't tell whether the request failed.
func (c *Client) Notify(ctx context.Context) error {
	_, err := c.Send(ctx, 1, 1, nil)

	return err
}

// Send sends messages in a NOTIFY frame, and returns the actions of the ACK frame
// that answers it. It returns a [*spop.DisconnectError] if the agent disconnects instead, and
// spop.ErrFrameTooBig without sending anything if the agent doesn't accept that size.
// Nil is the same as no messages.
//
// An agent can answer a request that failed with an ACK as well, as package spop does.
// That is no error here: look for the variable for errors in the actions.
func (c *Client) Send(ctx context.Context, streamID, frameID uint64, messages spop.Messages) ([]spop.Action, error) {
	p, err := c.Start(ctx, streamID, frameID, messages)
	if err != nil {
		return nil, err
	}

	return p.Wait(ctx)
}

// Start sends messages in a NOTIFY frame, as Send does, and doesn't wait for the
// answer. That is how to have several in flight in an order that is known, as HAProxy
// does with "pipelining". It returns ErrInFlight if one of that stream and frame is
// not answered yet, which is also the case for one that was given up on.
func (c *Client) Start(ctx context.Context, streamID, frameID uint64, messages spop.Messages) (*Pending, error) {
	id := notify{streamID, frameID}
	p := &Pending{client: c, acked: make(chan []byte, 1)}

	err := c.send(ctx, frame.TypeNotify, streamID, frameID, messages, func() error {
		if _, ok := c.pending[id]; ok {
			return fmt.Errorf("%w: the NOTIFY for stream %d frame %d", ErrInFlight, streamID, frameID)
		}

		c.pending[id] = p

		return nil
	})
	if err != nil {
		return nil, err
	}

	return p, nil
}

// Wait returns the actions of the ACK frame that answers the NOTIFY, as Send does. It
// can be called again if ctx was done first, and once it has returned the actions,
// not again.
func (p *Pending) Wait(ctx context.Context) ([]spop.Action, error) {
	var payload []byte

	select {
	case payload = <-p.acked:
	case <-p.client.failed:
		// One that was answered before that is answered.
		select {
		case payload = <-p.acked:
		default:
			return nil, p.client.failure()
		}
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}

	var actions spop.Actions

	if err := actions.UnmarshalBinary(payload); err != nil {
		return nil, fmt.Errorf("error read AgentAck frame: %w", err)
	}

	return slices.Collect(actions.All()), nil
}

// Disconnect sends the HAPROXY-DISCONNECT frame and waits for the AGENT-DISCONNECT
// that answers it. It doesn't close the connection.
func (c *Client) Disconnect(ctx context.Context) error {
	list := spop.NewKV()

	list.Add(frame.KeyStatusCode, uint32(0))
	list.Add(frame.KeyMessage, "normal")

	if err := c.send(ctx, frame.TypeHAProxyDisconnect, 0, 0, list, func() error { return nil }); err != nil {
		return err
	}

	select {
	case <-c.failed:
	case <-ctx.Done():
		return context.Cause(ctx)
	}

	err := c.failure()

	if _, ok := errors.AsType[*spop.DisconnectError](err); ok {
		return nil
	}

	return err
}

// Close closes the connection, and waits until no frame of the agent is read
// anymore.
func (c *Client) Close() error {
	err := c.conn.Close()

	// Nothing is read if nothing was sent.
	c.start.Do(func() { close(c.stopped) })

	<-c.stopped

	return err
}
