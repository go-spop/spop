// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package peertest

import "os"

// ErrNoAnswer is what the client returns if an agent leaves it waiting until the deadline of the connection. That
// is all that the client sees of a request which isn't answered.
var ErrNoAnswer = os.ErrDeadlineExceeded
