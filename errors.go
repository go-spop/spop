// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"errors"

	"github.com/go-spop/spop/internal/frame"
)

// ErrFrameTooBig reports a frame that is larger than what the connection agreed on:
// one that HAProxy sent, or the answer of a handler.
var ErrFrameTooBig = frame.ErrFrameTooBig

// ErrShutdown is what Serve returns once Shutdown has been called, so a caller
// can tell a deliberate stop from a listener that broke.
var ErrShutdown = errors.New("agent: shutdown")

// errAfterDisconnect reports a frame abandoned because this connection had
// already said goodbye. Not a failure to report to the peer: the peer has been
// told the connection is over, and this is the agent honouring that.
var errAfterDisconnect = errors.New("frame not sent: the AGENT-DISCONNECT has already gone out")

// errUnsendable reports an answer that has a value SPOP has no type for, or that is
// larger than what the connection agreed on. Nothing was sent, so there can be another.
var errUnsendable = errors.New("the answer can't be sent")

// ErrMalformedAction reports a LIST-OF-ACTIONS that does not parse against
// section 3.4's grammar.
var ErrMalformedAction = errors.New("malformed action")

// ErrMessageNotFound reports a message that a NOTIFY frame does not have.
var ErrMessageNotFound = errors.New("message not found")

// ErrTooManyArguments reports a message with more arguments than NB-ARGS, which is
// one byte (section 3.2), can count.
var ErrTooManyArguments = errors.New("message has more than 255 arguments")

// ErrNotFound reports that a list has no item with the name.
var ErrNotFound = errors.New("item not found")

// ErrType reports that an item has a value of another type than was asked for.
var ErrType = errors.New("item has another type")

// ErrEmptyBuffer reports an empty buffer passed to Decode..
var ErrEmptyBuffer = errors.New("empty buffer for decode")

// ErrDecodingBufferTooSmall reports a value that is longer than the buffer it is in..
var ErrDecodingBufferTooSmall = errors.New("decoding buffer too small")

// ErrTruncatedVarint reports a varint whose continuation bytes are missing..
var ErrTruncatedVarint = errors.New("truncated varint")

// ErrInvalidIP describes a [net.IP] that is neither of the two widths section 3.1
// gives a type to: IN_ADDR's 4 bytes and IN_ADDR6's 16.
var ErrInvalidIP = errors.New("net.IP is neither a 4-byte nor a 16-byte address")
