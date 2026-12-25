// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import "sync"

// FLAGS bits from SPOE 2.0 section 3.2.
const (
	flagFin   uint32 = 0x01
	flagAbort uint32 = 0x02
)

// MaxFrameSize bounds the frame length a peer may declare. SPOP negotiates the
// working maximum during the HELLO handshake; this ceiling exists so that an
// unvalidated length prefix can never size an allocation.
const MaxFrameSize = 1 << 20

// minFrameLen is the smallest legal frame body: the FRAME-TYPE byte plus the
// 4-byte FLAGS field, before STREAM-ID and FRAME-ID.
const minFrameLen = 5

// frameLengthPrefix is the 4-byte FRAME-LENGTH field, which the length it
// declares does not itself count.
const frameLengthPrefix = 4

// FromHAProxy and FromAgent are the FRAME-TYPEs each side of section 3.2's
// exchange sends. A reader given one of these refuses the other direction's
// frames from the FRAME-TYPE byte alone, before a body is allocated or
// decoded: an agent has no answer for an AGENT-ACK and a client has none for a
// NOTIFY, so neither is worth the work of reading.
var (
	FromHAProxy = []Type{TypeHAProxyHello, TypeHAProxyDisconnect, TypeNotify}
	FromAgent   = []Type{TypeAgentHello, TypeAgentDisconnect, TypeAgentAck}
)

var framePool = sync.Pool{
	New: func() any {
		return NewFrame()
	},
}
