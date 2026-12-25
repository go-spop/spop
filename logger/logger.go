// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package logger

// Logger is any object with ability to log internal errors and warnings.
type Logger interface {
	Errorf(format string, args ...any)
}
