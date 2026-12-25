// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package logger

var (
	// defaultLog is singleton representing default logger of Go log package.
	defaultLog = &DefaultLog{}

	nop = &Nop{}
)
