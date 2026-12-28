// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewTimeouts(t *testing.T) {
	testCases := []struct {
		name     string
		have     []Option
		expected timeouts
	}{
		{
			"ShouldUseDefaults",
			nil,
			timeouts{Handshake: DefaultHandshakeTimeout, Write: DefaultWriteTimeout},
		},
		{
			"ShouldUseOptions",
			[]Option{WithHandshakeTimeout(time.Second), WithIdleTimeout(2 * time.Second), WithWriteTimeout(3 * time.Second), WithHandlerTimeout(4 * time.Second)},
			timeouts{Handshake: time.Second, Idle: 2 * time.Second, Write: 3 * time.Second, Handler: 4 * time.Second},
		},
		{
			"ShouldDisableDefaults",
			[]Option{WithHandshakeTimeout(0), WithWriteTimeout(0)},
			timeouts{},
		},
		{
			"ShouldUseLastOption",
			[]Option{WithIdleTimeout(time.Second), WithIdleTimeout(5 * time.Second)},
			timeouts{Handshake: DefaultHandshakeTimeout, Idle: 5 * time.Second, Write: DefaultWriteTimeout},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := NewAgent(noopHandler, tc.have...)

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
			actual := NewAgent(noopHandler, tc.have...)

			assert.Equal(t, tc.expected, actual.maxInFlight)
		})
	}
}

func TestNewMaxFrameSize(t *testing.T) {
	testCases := []struct {
		name     string
		have     []Option
		expected uint32
	}{
		{"ShouldUseDefault", nil, MaxFrameSize},
		{"ShouldUseOption", []Option{WithMaxFrameSize(4096)}, 4096},
		{"ShouldUseDefaultForZero", []Option{WithMaxFrameSize(0)}, MaxFrameSize},
		{"ShouldUseFloor", []Option{WithMaxFrameSize(256)}, 256},
		{"ShouldRaiseToFloor", []Option{WithMaxFrameSize(255)}, 256},
		{"ShouldUseMaximum", []Option{WithMaxFrameSize(MaxFrameSize)}, MaxFrameSize},
		{"ShouldLowerToMaximum", []Option{WithMaxFrameSize(MaxFrameSize + 1)}, MaxFrameSize},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := NewAgent(noopHandler, tc.have...)

			assert.Equal(t, tc.expected, actual.maxFrameSize)
		})
	}
}

func TestNewSharesAnOption(t *testing.T) {
	opt := WithMaxFrameSize(0)

	var wg sync.WaitGroup

	for range 2 {
		wg.Go(func() { assert.Equal(t, uint32(MaxFrameSize), NewAgent(noopHandler, opt).maxFrameSize) })
	}

	wg.Wait()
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
			actual := NewAgent(noopHandler, tc.have...)

			assert.Equal(t, tc.expected, actual.maxConnections)
			assert.Equal(t, tc.expected, cap(actual.connSlots))
			assert.Equal(t, tc.unlimited, actual.connSlots == nil)
		})
	}
}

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
			assert.Same(t, tc.expected, NewAgent(noopHandler, tc.have...).log())
		})
	}
}

func noopHandler(context.Context, *Request) error { return nil }
