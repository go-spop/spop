// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package headers

import "errors"

var (
	// ErrMalformed reports a list that ends within a header, or that is followed by
	// something else.
	ErrMalformed = errors.New("malformed header list")

	// ErrTruncated reports a list without the pair of empty strings at the end.
	// Headers can be missing from it.
	ErrTruncated = errors.New("header list has no end")

	// ErrInvalidName reports a name that isn't a token of RFC 9110 section 5.6.2.
	ErrInvalidName = errors.New("invalid header name")

	// ErrInvalidValue reports a value that RFC 9110 section 5.5 doesn't allow, such
	// as one with a line break.
	ErrInvalidValue = errors.New("invalid header value")
)
