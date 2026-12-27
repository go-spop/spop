// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

// flagFin is the first bit of the FLAGS of section 3.2, which the last frame of a
// payload has. That is every frame here, as a payload is never in more than one. The
// second one is ABORT, which "can be ignored for frames with an unfragmented payload".
const flagFin uint32 = 0x01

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

// MinFrameSize is the least that a side can have as its largest frame. Section 3.2:
// "The maximum size supported by peers for a frame must be greater than or equal to
// 256 bytes.".
const MinFrameSize = 256

// The names of the items in the KV-LIST of a HELLO frame (section 3.2.4 and 3.2.5).
const (
	KeyCapabilities      = "capabilities"
	KeyEngineID          = "engine-id"
	KeyHealthcheck       = "healthcheck"
	KeyMaxFrameSize      = "max-frame-size"
	KeySupportedVersions = "supported-versions"
	KeyVersion           = "version"
)

// The names of the items in the KV-LIST of a DISCONNECT frame (section 3.2.8 and
// 3.2.9).
const (
	KeyStatusCode = "status-code"
	KeyMessage    = "message"
)

// CapabilityPipelining is the one capability of section 3.2.1 that an agent of this
// module takes part in.
const CapabilityPipelining = "pipelining"
