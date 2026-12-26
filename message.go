// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

// Message is one "spoe-message": its name and its arguments.
type Message struct {
	Name string
	Args *KV
}
