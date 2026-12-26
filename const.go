// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"strconv"
	"syscall"
	"time"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/pool"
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

// Status codes from SPOE 2.0 section 3.5.
const (
	statusCodeNormal         uint32 = 0
	statusCodeIOError        uint32 = 1
	statusCodeTimeout        uint32 = 2
	statusCodeFrameTooBig    uint32 = 3
	statusCodeInvalidFrame   uint32 = 4
	statusCodeNoVersion      uint32 = 5
	statusCodeNoMaxFrameSize uint32 = 6
	statusCodeNoCapabilities uint32 = 7
	statusCodeBadVersion     uint32 = 8
	statusCodeBadFrameSize   uint32 = 9
	statusCodeFragmentation  uint32 = 10
	statusCodeUnknown        uint32 = 99
)

// errorCodeAgent is what HAProxy adds to the status code of an agent for the variable of
// "option set-on-error" (SPOE section 2.2).
const errorCodeAgent int64 = 256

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

var requestPool = pool.New(newRequest)

// NB-ARGS of each action (section 3.4).
const (
	nbVarsSetVar   byte = 0x03
	nbVarsUnsetVar byte = 0x02
)

var messagePool = pool.New(newMessage)

// maxArgs is the highest value of NB-ARGS, which is one byte (section 3.2).
const maxArgs = 255

var kvPool = pool.New(NewKV)

// The types of section 3.1.
const (
	// typeNull is an absent value.
	typeNull byte = 0

	// typeBoolean is a bool, whose value is in the flags.
	typeBoolean byte = 1

	// typeInt32 is an int32.
	typeInt32 byte = 2

	// typeUInt32 is a uint32.
	typeUInt32 byte = 3

	// typeInt64 is an int64.
	typeInt64 byte = 4

	// typeUInt64 is a uint64.
	typeUInt64 byte = 5

	// typeIPv4 is an IPv4 address.
	typeIPv4 byte = 6

	// typeIPv6 is an IPv6 address.
	typeIPv6 byte = 7

	// typeString is a string.
	typeString byte = 8

	// typeBinary is a []byte.
	typeBinary byte = 9
)

const (
	// typeMask is the half of the first byte that has the type. Section 3.1 writes
	// it first, and it is the lower one on the wire.
	typeMask byte = 0x0F

	// flagTrue is the first bit of the FLAGS, which has the value of a boolean.
	flagTrue byte = 0x10
)

// MaxFrameSize is the largest "max-frame-size" that the agent agrees to. HAProxy
// asks for 16380 bytes unless its tune.bufsize is changed.
const MaxFrameSize = frame.MaxFrameSize
