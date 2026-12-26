// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"errors"
	"fmt"

	"github.com/go-spop/spop"
)

// ErrVersion reports an AGENT-HELLO without a version that was offered.
var ErrVersion = errors.New("spoptest: the version of the agent can't be used")

// ErrMaxFrameSize reports an AGENT-HELLO without a max-frame-size that can be used.
var ErrMaxFrameSize = errors.New("spoptest: the max-frame-size of the agent can't be used")

// DisconnectError reports an AGENT-DISCONNECT frame that came instead of an
// answer. The status codes are those of SPOE section 3.5.
type DisconnectError struct {
	StatusCode uint32
	Message    string
}

func newDisconnectError(list *spop.KV) *DisconnectError {
	// What is missing or has another type is left at zero.
	code, _ := list.GetAs[uint32]("status-code")
	message, _ := list.GetAs[string]("message")

	return &DisconnectError{StatusCode: code, Message: message}
}

// Error implements error.
func (e *DisconnectError) Error() string {
	return fmt.Sprintf("the agent disconnected with status code %d: %s", e.StatusCode, e.Message)
}

var (
	_ error = (*DisconnectError)(nil)
)
