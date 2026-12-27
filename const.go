// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"strconv"
	"syscall"
	"time"

	"github.com/go-spop/spop/internal/frame"
)

// Defaults for the deadlines that are on unless a caller turns them off. Both
// fire only against a peer that has stalled, so a generous value costs nothing
// and their absence pins a goroutine indefinitely.
const (
	DefaultHandshakeTimeout = 10 * time.Second
	DefaultWriteTimeout     = 10 * time.Second
)

// DefaultMaxInFlight is the agent-side counterpart of HAProxy's
// "max-waiting-frames" (SPOE 2.0 section 2.2), which defaults to 20. Matching
// it means a conformant peer never reaches this limit; a peer that raised its
// own, or ignores it, is throttled rather than allowed to spawn a goroutine
// per pipelined NOTIFY.
const DefaultMaxInFlight = 20

// writerQueue is how many frames can wait to be written on a connection before a
// handler has to wait with its answer.
const writerQueue = 32

// What a connection keeps to encode and write its next frames in: this many buffers,
// and none that is larger. A connection can be open for days, and would otherwise
// have the memory of its largest answers for as long.
const (
	keptBuffers = 8
	keptSize    = 8 * 1024
)

// Accept backoff bounds, matching [net/http.Server.Serve]. A temporary accept
// error is usually the descriptor table filling up, and retrying it as fast as
// the CPU allows pins a core on top of the exhaustion that caused it;
// starving the connections already being served of the very goroutine that
// would run them.
const (
	minAcceptBackoff = 5 * time.Millisecond
	maxAcceptBackoff = 1 * time.Second
)

// transientAcceptErrors are the accept failures a backoff can outlast: the
// listener is intact and the resource it wants will be returned by the
// connections already being served. Everything else ends Serve, because an
// agent that cannot tell whether an error will clear should not retry it
// forever.
//
// This is the list net.Error.Temporary reports, minus the guesswork: that
// method is deprecated precisely because "temporary" was never well defined,
// and it answers false for ENOBUFS and ENOMEM, which are exactly the
// exhaustion this loop exists to ride out.
var transientAcceptErrors = []error{
	syscall.EINTR,
	syscall.EMFILE,
	syscall.ENFILE,
	syscall.ENOBUFS,
	syscall.ENOMEM,
}

const (
	// The one capability of section 3.2.1 this agent takes part in.
	capabilityPipelining = "pipelining"
)

const (
	helloKeyCapabilities      = "capabilities"
	helloKeyEngineID          = "engine-id"
	helloKeyHealthcheck       = "healthcheck"
	helloKeyMaxFrameSize      = "max-frame-size"
	helloKeySupportedVersions = "supported-versions"
	helloKeyVersion           = "version"
)

// statusNames has what section 3.5 says of each Status.
var statusNames = map[Status]string{
	StatusNormal:         "normal",
	StatusIO:             "I/O error",
	StatusTimeout:        "a timeout occurred",
	StatusTooBig:         "frame is too big",
	StatusInvalid:        "invalid frame received",
	StatusNoVersion:      "version value not found",
	StatusNoFrameSize:    "max-frame-size value not found",
	StatusNoCapabilities: "capabilities value not found",
	StatusBadVersion:     "unsupported version",
	StatusBadFrameSize:   "max-frame-size too big or too small",
	StatusFragmentation:  "payload fragmentation is not supported",
	StatusInterlaced:     "invalid interlaced frames",
	StatusFrameID:        "frame-id not found",
	StatusResource:       "resource allocation error",
	StatusUnknown:        "an unknown error occurred",
}

// errorCodeAgent is what HAProxy adds to the status code of an agent for the variable of
// "option set-on-error" (SPOE section 2.2).
const errorCodeAgent int64 = 256

// errorCodeTimeout is what HAProxy sets that variable to when "a timeout occurred
// during the event processing" (SPOE section 2.2).
const errorCodeTimeout int64 = 1

// DefaultErrorVariable is the name in the example of "option set-on-error" (SPOE section
// 2.2).
const DefaultErrorVariable = "error"

const (
	// The SPOP version this agent speaks, in section 3.2.5's "Major.Minor" form.
	versionMajor = 2
	versionMinor = 0

	// minFrameSize is the floor section 3.2 puts on the maximum frame size a
	// peer may support: "The maximum size supported by peers for a frame must
	// be greater than or equal to 256 bytes.".
	minFrameSize = 256
)

// version is the "Major.Minor" string announced in the AGENT-HELLO.
var version = strconv.Itoa(versionMajor) + "." + strconv.Itoa(versionMinor)

// NB-ARGS of each action (section 3.4).
const (
	nbVarsSetVar   byte = 0x03
	nbVarsUnsetVar byte = 0x02
)

// maxArgs is the highest value of NB-ARGS, which is one byte (section 3.2).
const maxArgs = 255

// kindNames has the name of each Kind, by its ID.
var kindNames = [...]string{"NULL", "BOOL", "INT32", "UINT32", "INT64", "UINT64", "IPV4", "IPV6", "STRING", "BINARY"}

const (
	// ipv4Len is the size of an IN_ADDR, and ipv6Len that of an IN_ADDR6 (section
	// 3.1).
	ipv4Len = 4
	ipv6Len = 16

	// typeMask is the half of the first byte that has the type. Section 3.1 writes
	// it first, and it is the lower one on the wire.
	typeMask byte = 0x0F

	// flagTrue is the first bit of the FLAGS, which has the value of a boolean.
	flagTrue byte = 0x10
)

// MaxFrameSize is the largest "max-frame-size" that the agent agrees to. HAProxy
// asks for 16380 bytes unless its tune.bufsize is changed.
const MaxFrameSize = frame.MaxFrameSize
