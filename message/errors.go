// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package message

import "errors"

// ErrMessageNotFound reports a message that a NOTIFY frame does not have.
var ErrMessageNotFound = errors.New("message not found")
