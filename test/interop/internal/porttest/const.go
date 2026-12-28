// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package porttest

import "sync"

const (
	firstPort = 20000
	lastPort  = 32000
)

var ports sync.Map
