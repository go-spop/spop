// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package message

import "errors"

// ErrMessageNotFound reports a message that a NOTIFY frame does not have.
var ErrMessageNotFound = errors.New("message not found")

// ErrTooManyArguments reports a message with more arguments than NB-ARGS, which is
// one byte (section 3.2), can count.
var ErrTooManyArguments = errors.New("message has more than 255 arguments")
