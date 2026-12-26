// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import "strconv"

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
