// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

// Type is the FRAME-TYPE of section 3.2.2.
type Type byte

// The frame types of section 3.2.2.
const (
	// TypeHAProxyHello opens a connection.
	TypeHAProxyHello Type = 0x01

	// TypeHAProxyDisconnect is how HAProxy closes one, or answers a
	// TypeAgentDisconnect.
	TypeHAProxyDisconnect Type = 0x02

	// TypeNotify has the messages for an agent.
	TypeNotify Type = 0x03

	// TypeAgentHello answers a TypeHAProxyHello.
	TypeAgentHello Type = 0x65

	// TypeAgentDisconnect is sent by an agent just before it closes a connection.
	TypeAgentDisconnect Type = 0x66

	// TypeAgentAck answers a TypeNotify.
	TypeAgentAck Type = 0x67
)

// known reports whether t is a type that section 3.2.2 has.
func (t Type) known() bool {
	switch t {
	case TypeHAProxyHello, TypeHAProxyDisconnect, TypeNotify, TypeAgentHello, TypeAgentDisconnect, TypeAgentAck:
		return true
	default:
		return false
	}
}

// Frame is a frame of any type.
type Frame struct {
	// Len is the FRAME-LENGTH that was read or written, which counts all of the
	// frame but itself.
	Len      uint32
	Type     Type
	StreamID uint64
	FrameID  uint64

	// Payload is the FRAME-PAYLOAD. That of a frame which was read is only valid until
	// the frame is read into again, as it is part of a buffer that is then used again.
	Payload []byte

	// buf has what was read after the FRAME-LENGTH and the FRAME-TYPE.
	buf []byte
}

// NewFrame returns a frame to read into, or to set the fields of.
func NewFrame() *Frame {
	return &Frame{}
}

// Direction is the side that a frame comes from. A reader that is given one refuses
// the frames of the other side by the FRAME-TYPE alone, before it allocates what the
// rest needs: an agent has no answer for an AGENT-ACK and a client has none for a
// NOTIFY, so neither is worth the work of reading.
type Direction byte

// The sides of section 3.2's exchange.
const (
	// FromEither is a frame of any type.
	FromEither Direction = iota

	// FromHAProxy is a HAPROXY-HELLO, a HAPROXY-DISCONNECT or a NOTIFY.
	FromHAProxy

	// FromAgent is an AGENT-HELLO, an AGENT-DISCONNECT or an ACK.
	FromAgent
)

// sends reports whether that side sends frames of the type.
func (d Direction) sends(t Type) bool {
	switch t {
	case TypeHAProxyHello, TypeHAProxyDisconnect, TypeNotify:
		return d != FromAgent
	case TypeAgentHello, TypeAgentDisconnect, TypeAgentAck:
		return d != FromHAProxy
	default:
		return false
	}
}
