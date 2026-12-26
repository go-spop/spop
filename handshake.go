// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// disconnectError is a handshake failure the peer is entitled to be told about,
// carrying the section 3.5 status code that names it.
type disconnectError struct {
	code    uint32
	message string
}

func (e *disconnectError) Error() string {
	return fmt.Sprintf("%s (status code %d)", e.message, e.code)
}

// negotiated is what the agent answers a HAPROXY-HELLO with, once the frame has
// been checked against section 3.2.4.
type negotiated struct {
	maxFrameSize uint32
}

// checkHello refuses a list in which an item of section 3.2.4 that is optional has
// another type than it must have.
//
// Each KV-VALUE carries its own TYPED-DATA type nibble, so the type of a received
// item is chosen by the peer. Assert rather than trust: a mistyped item is malformed
// input, not a value to convert.
func checkHello(list *KV) error {
	return errors.Join(
		optional(list, helloKeyHealthcheck, KindBool),
		optional(list, helloKeyMaxFrameSize, KindUint32),
		optional(list, helloKeyEngineID, KindString),
	)
}

// optional returns an error if the item called key is there, but has another type
// than kind. GetAs is not strict enough for this: it takes any integer that fits.
func optional(list *KV, key string, kind Kind) error {
	value, found := list.Get(key)
	if found && value.Kind() != kind {
		return fmt.Errorf("%w: %q is %s, not %s", ErrType, key, value.Kind(), kind)
	}

	return nil
}

// negotiate validates the list of a HAPROXY-HELLO, which is in a frame of frameLen
// bytes, and works out the AGENT-HELLO's reply. limit is the largest frame that this
// agent allows.
// Section 3.2.4 requires an AGENT-DISCONNECT rather than an AGENT-HELLO when an
// item is missing or an incompatibility is detected.
//
// A KV-VALUE carries its own TYPED-DATA type nibble, so a peer chooses the Go type
// and a wrong one must be reported rather than trusted. A present-but-mistyped item
// is treated as an unusable value, which is the same "value not found" the codes
// describe.
func negotiate(list *KV, frameLen, limit uint32) (negotiated, *disconnectError) {
	var out negotiated

	versions, err := list.GetAs[string](helloKeySupportedVersions)
	if err != nil {
		return out, &disconnectError{statusCodeNoVersion, "no usable supported-versions in the HAProxyHello"}
	}

	if !versionSupported(versions) {
		return out, &disconnectError{
			statusCodeBadVersion,
			fmt.Sprintf("agent speaks SPOP %s, HAProxy announced %q", version, versions),
		}
	}

	peerFrameSize, err := list.GetAs[uint32](helloKeyMaxFrameSize)
	if err != nil {
		return out, &disconnectError{statusCodeNoMaxFrameSize, "no usable max-frame-size in the HAProxyHello"}
	}

	if peerFrameSize < minFrameSize {
		return out, &disconnectError{
			statusCodeBadFrameSize,
			fmt.Sprintf("max-frame-size %d is below the %d byte minimum", peerFrameSize, minFrameSize),
		}
	}

	// Section 3.2.4: "The HAPROXY-HELLO frame must be lower or equal to this
	// value".
	if frameLen > peerFrameSize {
		return out, &disconnectError{
			statusCodeFrameTooBig,
			fmt.Sprintf("the HAProxyHello has %d bytes, which exceeds its own max-frame-size of %d", frameLen, peerFrameSize),
		}
	}

	// Section 3.2.4 makes "capabilities" mandatory, so a HELLO without a usable
	// one is refused. The list itself is not read: the agent's own capabilities
	// are a fixed "pipelining", which section 3.2.1 makes symmetrical, so a peer
	// that does not name it simply will not use it.
	if _, err = list.GetAs[string](helloKeyCapabilities); err != nil {
		return out, &disconnectError{statusCodeNoCapabilities, "no usable capabilities in the HAProxyHello"}
	}

	// Section 3.2.4: announce "the lower value between its maximum size allowed
	// for a frame and the HAProxy one".
	out.maxFrameSize = min(peerFrameSize, limit)

	return out, nil
}

// versionSupported reports whether this agent's version is one HAProxy will
// accept. Section 3.2.5: the agent's version "must be lower or equal than one
// of major versions announced by HAProxy". That is within a major version, as
// section 3.2.4 has it: "When a major version is announced by HAProxy, it means
// it also support all previous minor versions", and its example is that "2.0,
// 1.5" means 2.0 and 1.0 to 1.5. A newer major version alone does not include
// this one. Entries that do not parse are ignored rather than failing the whole
// list, so an unrecognised future format alongside a usable version still
// negotiates.
func versionSupported(list string) bool {
	for entry := range strings.SplitSeq(list, ",") {
		// Section 3.2.4: "Spaces must be ignored, if any".
		major, minor, ok := parseVersion(strings.TrimSpace(entry))
		if !ok {
			continue
		}

		if major == versionMajor && minor >= versionMinor {
			return true
		}
	}

	return false
}

func parseVersion(entry string) (major, minor int, ok bool) {
	number, fraction, found := strings.Cut(entry, ".")
	if !found {
		return 0, 0, false
	}

	major, err := strconv.Atoi(number)
	if err != nil {
		return 0, 0, false
	}

	minor, err = strconv.Atoi(fraction)
	if err != nil {
		return 0, 0, false
	}

	return major, minor, true
}
