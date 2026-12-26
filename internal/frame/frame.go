// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

// Type is the FRAME-TYPE of section 3.2.2.
type Type byte

// The frame types of section 3.2.2.
const (
	// TypeUnset was that of all but the first frame of a fragmented payload.
	TypeUnset Type = 0x00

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
	Flags    uint32
	StreamID uint64
	FrameID  uint64

	// Payload is the FRAME-PAYLOAD. That of a frame which was read is only valid until
	// the frame is read into again, as it is part of a buffer that is then used again.
	Payload []byte

	// buf has what was read after the FRAME-LENGTH and the FRAME-TYPE.
	buf []byte
}

// NewFrame returns a frame with the FIN flag, which all frames must have.
func NewFrame() *Frame {
	return &Frame{Flags: flagFin}
}

// IsFin returns true, if the frame has the FIN flag.
func (f *Frame) IsFin() bool {
	return f.Flags&flagFin > 0
}

// IsAbort returns true, if the frame has the ABORT flag.
func (f *Frame) IsAbort() bool {
	return f.Flags&flagAbort > 0
}
