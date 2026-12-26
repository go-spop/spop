// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package agent

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/worker"
)

func TestNewTimeouts(t *testing.T) {
	testCases := []struct {
		name     string
		have     []Option
		expected worker.Timeouts
	}{
		{
			"ShouldUseDefaults",
			nil,
			worker.Timeouts{Handshake: DefaultHandshakeTimeout, Write: DefaultWriteTimeout},
		},
		{
			"ShouldUseOptions",
			[]Option{WithHandshakeTimeout(time.Second), WithIdleTimeout(2 * time.Second), WithWriteTimeout(3 * time.Second)},
			worker.Timeouts{Handshake: time.Second, Idle: 2 * time.Second, Write: 3 * time.Second},
		},
		{
			"ShouldDisableDefaults",
			[]Option{WithHandshakeTimeout(0), WithWriteTimeout(0)},
			worker.Timeouts{},
		},
		{
			"ShouldUseLastOption",
			[]Option{WithIdleTimeout(time.Second), WithIdleTimeout(5 * time.Second)},
			worker.Timeouts{Handshake: DefaultHandshakeTimeout, Idle: 5 * time.Second, Write: DefaultWriteTimeout},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := New(noopHandler, tc.have...)

			assert.Equal(t, tc.expected, actual.timeouts)
		})
	}
}

func TestNewMaxInFlight(t *testing.T) {
	testCases := []struct {
		name     string
		have     []Option
		expected int
	}{
		{"ShouldUseDefault", nil, DefaultMaxInFlight},
		{"ShouldUseOption", []Option{WithMaxInFlight(5)}, 5},
		{"ShouldDisableLimit", []Option{WithMaxInFlight(0)}, 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := New(noopHandler, tc.have...)

			assert.Equal(t, tc.expected, actual.maxInFlight)
		})
	}
}

func TestNewMaxConnections(t *testing.T) {
	testCases := []struct {
		name      string
		have      []Option
		expected  int
		unlimited bool
	}{
		{"ShouldDefaultToUnlimited", nil, 0, true},
		{"ShouldUseOption", []Option{WithMaxConnections(3)}, 3, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := New(noopHandler, tc.have...)

			assert.Equal(t, tc.expected, actual.maxConnections)
			assert.Equal(t, tc.expected, cap(actual.connSlots))
			assert.Equal(t, tc.unlimited, actual.connSlots == nil)
		})
	}
}

func noopHandler(context.Context, *request.Request) error { return nil }

func TestNewLogger(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	testCases := []struct {
		name     string
		have     []Option
		expected *slog.Logger
	}{
		{"ShouldUseDefault", nil, slog.Default()},
		{"ShouldUseDefaultForNil", []Option{WithLogger(nil)}, slog.Default()},
		{"ShouldUseOption", []Option{WithLogger(logger)}, logger},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Same(t, tc.expected, New(noopHandler, tc.have...).log())
		})
	}
}
