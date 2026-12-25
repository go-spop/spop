//go:build interop

// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package interop

import "sync"

const (
	firstPort = 20000
	lastPort  = 32000
)

var ports sync.Map

var defaultVersions = []string{"2.8", "3.0", "3.2", "3.3", "3.4", "3.5"}
