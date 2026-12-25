// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package kv

import "sync"

var kvPool = sync.Pool{
	New: func() any {
		return NewKV()
	},
}
