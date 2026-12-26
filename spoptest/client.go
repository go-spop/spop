// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"bufio"
	"encoding"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frame"
)

// minFrameSize is the least that an agent can agree to. Section 3.2: "The maximum size
// supported by peers for a frame must be greater than or equal to 256 bytes." With
// less, not even the frame to disconnect with could be sent.
const minFrameSize = 256

// Client is the HAProxy side of one connection to an agent. It sends one frame at a
// time and waits for the answer.
type Client struct {
	conn   net.Conn
	reader io.Reader
	hello  hello

	// maxFrameSize is what the agent agreed to, and zero before that.
	maxFrameSize uint32
}

// NewClient returns a Client for conn, which is already connected to the agent.
func NewClient(conn net.Conn, options ...Option) *Client {
	c := &Client{
		conn:   conn,
		reader: bufio.NewReader(conn),
		// Section 3.2.4 requires the "Major.Minor" format, not a bare major.
		hello: hello{versions: "2.0", maxFrameSize: 16 * 1024},
	}

	for _, option := range options {
		option(&c.hello)
	}

	return c
}

// Hello sends the HAPROXY-HELLO frame and checks the AGENT-HELLO that answers it. It
// returns a DisconnectError if the agent disconnects instead.
func (c *Client) Hello() error {
	list := spop.NewKV()

	list.Add("supported-versions", c.hello.versions)
	list.Add("max-frame-size", c.hello.maxFrameSize)
	list.Add("capabilities", c.hello.capabilities)

	if c.hello.engineID != "" {
		list.Add("engine-id", c.hello.engineID)
	}

	if c.hello.healthcheck {
		list.Add("healthcheck", true)
	}

	if err := c.send(frame.TypeHAProxyHello, 0, 0, list); err != nil {
		return err
	}

	response, answer, err := c.read(frame.MaxFrameSize)
	if err != nil {
		return fmt.Errorf("error read AgentHello frame: %w", err)
	}

	switch response.Type {
	case frame.TypeAgentHello:
		if response.FrameID != uint64(0) || response.StreamID != uint64(0) {
			return fmt.Errorf("FrameID or StreamID mismatch")
		}

		return c.agree(answer)
	case frame.TypeAgentDisconnect:
		return newDisconnectError(answer)
	default:
		return fmt.Errorf("unexpected frame type: %v", response.Type)
	}
}

// agree checks the version of the AGENT-HELLO and keeps its max-frame-size. Section
// 3.2.5 on the size: "It must be lower or equal to the value in the HAPROXY-HELLO
// frame. This value will be used for all subsequent frames". It is an UINT32.
func (c *Client) agree(list *spop.KV) error {
	version, _ := list.Get("version")

	if text, ok := version.(string); !ok || !c.offers(text) {
		return fmt.Errorf("%w: it is %v, and %q was offered", ErrVersion, version, c.hello.versions)
	}

	value, _ := list.Get("max-frame-size")

	size, ok := value.(uint32)
	if !ok && c.hello.anyInteger {
		size, ok = toUint32(value)
	}

	if !ok {
		return fmt.Errorf("%w: it is %v", ErrMaxFrameSize, value)
	}

	if size < minFrameSize || size > c.hello.maxFrameSize {
		return fmt.Errorf("%w: it is %d, which is not from %d to the %d that was offered", ErrMaxFrameSize, size, minFrameSize, c.hello.maxFrameSize)
	}

	c.maxFrameSize = size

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
	if c.maxFrameSize == 0 {
		return frame.MaxFrameSize
	}

	return c.maxFrameSize
}

// send sends a frame of that type with payload, unless the agent doesn't accept its
// size.
func (c *Client) send(frameType frame.Type, streamID, frameID uint64, payload encoding.BinaryAppender) error {
	f := frame.NewFrame()
	f.Type = frameType
	f.StreamID = streamID
	f.FrameID = frameID

	var err error

	if f.Payload, err = payload.AppendBinary(nil); err != nil {
		return err
	}

	buf, err := f.AppendBinary(nil)
	if err != nil {
		return err
	}

	if f.Len > c.frameLimit() {
		return fmt.Errorf("%w: %d exceeds the %d byte maximum", frame.ErrFrameTooBig, f.Len, c.frameLimit())
	}

	n, err := c.conn.Write(buf)
	if err != nil {
		return err
	}

	if n != len(buf) {
		return fmt.Errorf("size mismatch")
	}

	return nil
}

// read reads a frame of the agent of at most limit bytes. It returns the list of a
// HELLO or a DISCONNECT with it.
func (c *Client) read(limit uint32) (*frame.Frame, *spop.KV, error) {
	f := frame.NewFrame()

	if err := f.ReadLimit(c.reader, limit, frame.FromAgent); err != nil {
		return nil, nil, err
	}

	if f.Type == frame.TypeAgentAck {
		return f, nil, nil
	}

	list := spop.NewKV()

	if err := list.UnmarshalBinary(f.Payload); err != nil {
		return nil, nil, err
	}

	return f, list, nil
}

// Notify sends a NOTIFY frame without messages and waits for it to be acknowledged.
// It doesn't look at the actions, so it can't tell whether the request failed.
func (c *Client) Notify() error {
	_, err := c.Send(1, 1, spop.NewMessages())

	return err
}

// Send sends messages in a NOTIFY frame, and returns the actions of the ACK frame
// that answers it. It returns a DisconnectError if the agent disconnects instead, and
// spop.ErrFrameTooBig without sending anything if the agent doesn't accept that size.
// Nil is the same as no messages.
//
// An agent can answer a request that failed with an ACK as well, as package spop does.
// That is no error here: look for the variable for errors in the actions.
func (c *Client) Send(streamID, frameID uint64, messages *spop.Messages) (spop.Actions, error) {
	if messages == nil {
		messages = spop.NewMessages()
	}

	if err := c.send(frame.TypeNotify, streamID, frameID, messages); err != nil {
		return nil, err
	}

	response, list, err := c.read(c.frameLimit())
	if err != nil {
		return nil, fmt.Errorf("error read AgentAck frame: %w", err)
	}

	switch {
	case response.Type == frame.TypeAgentDisconnect:
		return nil, newDisconnectError(list)
	case response.Type != frame.TypeAgentAck:
		return nil, fmt.Errorf("unexpected frame type: %v", response.Type)
	case response.StreamID != streamID || response.FrameID != frameID:
		// Section 3.2.7: those of the NOTIFY have to be used.
		return nil, fmt.Errorf("the ACK is for stream %d frame %d instead of stream %d frame %d", response.StreamID, response.FrameID, streamID, frameID)
	}

	var actions spop.Actions

	if err := actions.UnmarshalBinary(response.Payload); err != nil {
		return nil, fmt.Errorf("error read AgentAck frame: %w", err)
	}

	return actions, nil
}

// Disconnect sends the HAPROXY-DISCONNECT frame and waits for the AGENT-DISCONNECT
// that answers it. It doesn't close the connection.
func (c *Client) Disconnect() error {
	list := spop.NewKV()

	list.Add("status-code", uint32(0))
	list.Add("message", "normal")

	if err := c.send(frame.TypeHAProxyDisconnect, 0, 0, list); err != nil {
		return err
	}

	response, _, err := c.read(c.frameLimit())
	if err != nil {
		return fmt.Errorf("error read AgentDisconnect frame: %w", err)
	}

	if response.Type != frame.TypeAgentDisconnect {
		return fmt.Errorf("unexpected frame type: %v", response.Type)
	}

	return nil
}

func toUint32(value any) (uint32, bool) {
	// The value is an integer of any type, so its text has no other form than digits
	// and a sign.
	switch value.(type) {
	case int32, int64, uint32, uint64:
	default:
		return 0, false
	}

	n, err := strconv.ParseUint(fmt.Sprint(value), 10, 32)

	return uint32(n), err == nil
}
