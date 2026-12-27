// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"strconv"
)

// Status is the status code of a DISCONNECT frame, which says why a connection
// ends (section 3.5). An agent can use one that has no meaning yet for its own.
type Status uint32

// The status codes of section 3.5.
const (
	// StatusNormal is that no error occurred.
	StatusNormal Status = 0

	// StatusIO is an error of the connection.
	StatusIO Status = 1

	// StatusTimeout is that a frame didn't come in time.
	StatusTimeout Status = 2

	// StatusTooBig is a frame that is larger than what was agreed on.
	StatusTooBig Status = 3

	// StatusInvalid is a frame that isn't as section 3 has it.
	StatusInvalid Status = 4

	// StatusNoVersion is a HELLO without a version.
	StatusNoVersion Status = 5

	// StatusNoFrameSize is a HELLO without a "max-frame-size".
	StatusNoFrameSize Status = 6

	// StatusNoCapabilities is a HELLO without capabilities.
	StatusNoCapabilities Status = 7

	// StatusBadVersion is a HELLO with no version that the other side has.
	StatusBadVersion Status = 8

	// StatusBadFrameSize is a "max-frame-size" that is too big or too small.
	StatusBadFrameSize Status = 9

	// StatusFragmentation is a payload in more than one frame, for a side that
	// doesn't take those.
	StatusFragmentation Status = 10

	// StatusInterlaced is a frame between those of a payload in more than one.
	StatusInterlaced Status = 11

	// StatusFrameID is a FRAME-ID that is not that of a frame which waits for it.
	StatusFrameID Status = 12

	// StatusResource is that something could not be allocated.
	StatusResource Status = 13

	// StatusUnknown is an error that has no other code.
	StatusUnknown Status = 99
)

// String returns what section 3.5 says of the status, or its number if that says
// nothing.
func (s Status) String() string {
	if name, ok := statusNames[s]; ok {
		return name
	}

	return "status " + strconv.FormatUint(uint64(s), 10)
}
