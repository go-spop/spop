//go:build interop

// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package interop

import "os"

// errNoAnswer is what the client returns if an agent leaves it waiting until the
// deadline of the connection.
var errNoAnswer = os.ErrDeadlineExceeded
