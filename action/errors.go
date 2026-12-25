// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package action

import "errors"

// ErrMalformedAction reports a LIST-OF-ACTIONS that does not parse against
// section 3.4's grammar.
var ErrMalformedAction = errors.New("malformed action")
