// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package logtest

import (
	"log/slog"
	"slices"
	"strings"
	"sync"
)

// Recorder keeps the records of its Logger. The zero value is ready to use.
type Recorder struct {
	mu    sync.Mutex
	lines []string
}

// Logger returns a logger that records to r.
func (r *Recorder) Logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(r, &slog.HandlerOptions{ReplaceAttr: withoutTime}))
}

// Lines returns the records so far, each as [slog.TextHandler] writes it but
// without the time, such as:
//
//	level=ERROR msg="request failed" error="no such user"
func (r *Recorder) Lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.lines)
}

// Write implements [io.Writer] for the handler, which calls it once for each record.
func (r *Recorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.lines = append(r.lines, strings.TrimSuffix(string(p), "\n"))

	return len(p), nil
}

func withoutTime(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) == 0 && attr.Key == slog.TimeKey {
		return slog.Attr{}
	}

	return attr
}
