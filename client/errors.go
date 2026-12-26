// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package client

import (
	"errors"
	"fmt"

	"github.com/go-spop/spop/frame"
)

// ErrMaxFrameSize reports an AGENT-HELLO without a max-frame-size that can be used.
var ErrMaxFrameSize = errors.New("client: the max-frame-size of the agent can't be used")

// DisconnectError reports an AGENT-DISCONNECT frame that came instead of an
// answer. The status codes are those of SPOE section 3.5.
type DisconnectError struct {
	StatusCode uint32
	Message    string
}

func newDisconnectError(f *frame.Frame) *DisconnectError {
	code, _ := f.KV.Get("status-code")
	message, _ := f.KV.Get("message")

	e := &DisconnectError{}
	e.StatusCode, _ = code.(uint32)
	e.Message, _ = message.(string)

	return e
}

// Error implements error.
func (e *DisconnectError) Error() string {
	return fmt.Sprintf("the agent disconnected with status code %d: %s", e.StatusCode, e.Message)
}

var (
	_ error = (*DisconnectError)(nil)
)
