// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/message"
	"github.com/go-spop/spop/payload/kv"
)

// AcquireFrame returns an empty frame from the pool.
func AcquireFrame() *Frame {
	return framePool.Get().(*Frame)
}

// ReleaseFrame returns frame to the pool, with its messages. None of it can be
// used afterwards.
func ReleaseFrame(frame *Frame) {
	frame.Reset()
	framePool.Put(frame)
}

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

// Frame is a frame of any type. Which of KV, Messages and Actions is used depends
// on the type.
type Frame struct {
	Len          uint32
	Type         Type
	Flags        uint32
	EngineID     string
	StreamID     uint64
	FrameID      uint64
	Healthcheck  bool
	MaxFrameSize uint32
	KV           *kv.KV
	Messages     *message.Messages
	Actions      action.Actions

	tmp       [5]byte
	varintBuf [10]byte
}

// NewFrame creates and returns new Frame
// Fin byte in Flags already set.
func NewFrame() *Frame {
	f := &Frame{
		Flags:    flagFin,
		KV:       kv.AcquireKV(),
		Messages: message.NewMessages(),
	}

	return f
}

// Reset empties the frame.
func (f *Frame) Reset() {
	f.Len = 0
	f.Type = 0
	f.Flags = flagFin
	f.EngineID = ""
	f.StreamID = 0
	f.FrameID = 0
	f.Healthcheck = false
	f.MaxFrameSize = 0

	f.Actions = nil
	f.Messages.Reset()
	f.KV.Reset()
}

// IsFin returns true, if the frame has the FIN flag..
func (f *Frame) IsFin() bool {
	return f.Flags&flagFin > 0
}

// IsAbort returns true, if the frame has the ABORT flag..
func (f *Frame) IsAbort() bool {
	return f.Flags&flagAbort > 0
}
