// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package typeddata

import "errors"

// ErrEmptyBuffer reports an empty buffer passed to Decode..
var ErrEmptyBuffer = errors.New("empty buffer for decode")

// ErrDecodingBufferTooSmall reports a value that is longer than the buffer it is in..
var ErrDecodingBufferTooSmall = errors.New("decoding buffer too small")

// ErrTruncatedVarint reports a varint whose continuation bytes are missing..
var ErrTruncatedVarint = errors.New("truncated varint")

// ErrInvalidIP describes a [net.IP] that is neither of the two widths section 3.1
// gives a type to: IN_ADDR's 4 bytes and IN_ADDR6's 16.
var ErrInvalidIP = errors.New("net.IP is neither a 4-byte nor a 16-byte address")
