// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package message

import "sync"

var messagePool = sync.Pool{
	New: func() any {
		return newMessage()
	},
}

// maxArgs is the highest value of NB-ARGS, which is one byte (section 3.2).
const maxArgs = 255
