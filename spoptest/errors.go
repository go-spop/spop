// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"errors"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frame"
)

// ErrVersion reports an AGENT-HELLO without a version that was offered.
var ErrVersion = errors.New("spoptest: the version of the agent can't be used")

// ErrMaxFrameSize reports an AGENT-HELLO without a max-frame-size that can be used.
var ErrMaxFrameSize = errors.New("spoptest: the max-frame-size of the agent can't be used")

// ErrUnexpectedFrame reports a frame of the agent that nothing waited for: an ACK
// without a NOTIFY, or another frame where the AGENT-HELLO is due.
var ErrUnexpectedFrame = errors.New("spoptest: unexpected frame")

// ErrInFlight reports a NOTIFY with the stream and the frame of one that is not
// answered yet, or a HAPROXY-HELLO while another is not.
var ErrInFlight = errors.New("spoptest: not answered yet")

// newDisconnectError returns what an AGENT-DISCONNECT frame says, which came instead
// of an answer.
func newDisconnectError(list *spop.KV) *spop.DisconnectError {
	// What is missing or has another type is left at zero.
	code, _ := list.GetAs[uint32](frame.KeyStatusCode)
	message, _ := list.GetAs[string](frame.KeyMessage)

	return &spop.DisconnectError{Status: spop.Status(code), Message: message}
}
