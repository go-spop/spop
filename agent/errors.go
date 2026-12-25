// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package agent

import "errors"

// ErrShutdown is what Serve returns once Shutdown has been called, so a caller
// can tell a deliberate stop from a listener that broke.
var ErrShutdown = errors.New("agent: shutdown")
