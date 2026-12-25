// SPDX-FileCopyrightText: 2026 The go-spop Authors
//
// SPDX-License-Identifier: MIT

package message

import "sync"

var messagePool = sync.Pool{
	New: func() any {
		return newMessage()
	},
}
