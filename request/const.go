// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package request

import "sync"

var requestPool = sync.Pool{
	New: func() any {
		return newRequest()
	},
}
