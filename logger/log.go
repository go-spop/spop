// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package logger

import "log"

// Log is Logger using standard logger provided by Go standard log package.
type Log struct {
	l *log.Logger
}

// NewLog creates new Log using l for logging.
func NewLog(l *log.Logger) *Log { return &Log{l: l} }

// Errorf logs the message.
func (l *Log) Errorf(format string, args ...any) {
	l.l.Printf("error: "+format, args...)
}

// DefaultLog is Logger using default standard logger provided by Go standard log
// package.
type DefaultLog struct{}

// NewDefaultLog returns instance of Log using default logger of Go standard log
// package.
func NewDefaultLog() *DefaultLog { return defaultLog }

// Errorf logs the message.
func (*DefaultLog) Errorf(format string, args ...any) {
	log.Printf("error: "+format, args...)
}

var (
	_ Logger = (*Log)(nil)
	_ Logger = (*DefaultLog)(nil)
)
