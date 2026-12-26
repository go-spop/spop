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

// newDisconnectError returns what an AGENT-DISCONNECT frame says, which came instead
// of an answer.
func newDisconnectError(list *spop.KV) *spop.DisconnectError {
	// What is missing or has another type is left at zero.
	code, _ := list.GetAs[uint32](frame.KeyStatusCode)
	message, _ := list.GetAs[string](frame.KeyMessage)

	return &spop.DisconnectError{Status: spop.Status(code), Message: message}
}
