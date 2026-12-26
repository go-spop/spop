// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
)

func TestWorkerHandshakeRejectsHello(t *testing.T) {
	testCases := []struct {
		name     string
		have     []kvItem
		expected uint32
	}{
		{
			"ShouldRefuseMissingSupportedVersions",
			[]kvItem{{"max-frame-size", uint32(16384)}, {"capabilities", "pipelining"}},
			expectedStatusCodeNoVersion,
		},
		{
			"ShouldRefuseMissingMaxFrameSize",
			[]kvItem{{"supported-versions", "2.0"}, {"capabilities", "pipelining"}},
			expectedStatusCodeNoMaxFrameSize,
		},
		{
			"ShouldRefuseMissingCapabilities",
			[]kvItem{{"supported-versions", "2.0"}, {"max-frame-size", uint32(16384)}},
			expectedStatusCodeNoCapabilities,
		},
		{
			"ShouldRefuseSupportedVersionsOfWrongType",
			[]kvItem{{"supported-versions", uint32(2)}, {"max-frame-size", uint32(16384)}, {"capabilities", "pipelining"}},
			expectedStatusCodeNoVersion,
		},
		{
			"ShouldRefuseCapabilitiesOfWrongType",
			[]kvItem{{"supported-versions", "2.0"}, {"max-frame-size", uint32(16384)}, {"capabilities", uint32(1)}},
			expectedStatusCodeNoCapabilities,
		},
		{
			"ShouldRefuseOlderMajorVersion",
			[]kvItem{{"supported-versions", "1.5"}, {"max-frame-size", uint32(16384)}, {"capabilities", "pipelining"}},
			expectedStatusCodeBadVersion,
		},
		{
			"ShouldRefuseSeveralOlderMajorVersions",
			[]kvItem{{"supported-versions", "1.5, 1.0"}, {"max-frame-size", uint32(16384)}, {"capabilities", "pipelining"}},
			expectedStatusCodeBadVersion,
		},
		{
			"ShouldRefuseNewerMajorVersion",
			[]kvItem{{"supported-versions", "3.0"}, {"max-frame-size", uint32(16384)}, {"capabilities", "pipelining"}},
			expectedStatusCodeBadVersion,
		},
		{
			"ShouldRefuseSeveralOtherMajorVersions",
			[]kvItem{{"supported-versions", "3.0, 1.5"}, {"max-frame-size", uint32(16384)}, {"capabilities", "pipelining"}},
			expectedStatusCodeBadVersion,
		},
		{
			"ShouldRefuseInvalidVersion",
			[]kvItem{{"supported-versions", "banana"}, {"max-frame-size", uint32(16384)}, {"capabilities", "pipelining"}},
			expectedStatusCodeBadVersion,
		},
		{
			"ShouldRefuseEmptyVersionList",
			[]kvItem{{"supported-versions", ""}, {"max-frame-size", uint32(16384)}, {"capabilities", "pipelining"}},
			expectedStatusCodeBadVersion,
		},
		{
			"ShouldRefuseFrameSizeBelowFloor",
			[]kvItem{{"supported-versions", "2.0"}, {"max-frame-size", uint32(255)}, {"capabilities", "pipelining"}},
			expectedStatusCodeBadFrameSize,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assertAgentDisconnect(t, exchangeHello(t, helloWith(t, tc.have...)), tc.expected)
		})
	}
}

func TestWorkerHandshakeAcceptsEmptyCapabilities(t *testing.T) {
	actual := exchangeHello(t, helloWith(t,
		kvItem{"supported-versions", "2.0"},
		kvItem{"max-frame-size", uint32(16384)},
		kvItem{"capabilities", ""},
	))

	assert.Equal(t, frame.TypeAgentHello, actual.frameType)
}

func TestWorkerHandshakeAcceptsAnnouncedVersion(t *testing.T) {
	testCases := []struct {
		name string
		have string
	}{
		{"ShouldAcceptAgentVersion", "2.0"},
		{"ShouldAcceptListWithAgentVersion", "2.0, 1.5"},
		{"ShouldIgnoreSpaces", "  2.0 ,  1.5  "},
		{"ShouldAcceptNewerMinorVersion", "2.1"},
		{"ShouldAcceptListWithNewerMajorVersion", "3.0, 2.0"},
		{"ShouldAcceptListWithInvalidVersion", "banana, 2.0"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := exchangeHello(t, helloWith(t,
				kvItem{"supported-versions", tc.have},
				kvItem{"max-frame-size", uint32(16384)},
				kvItem{"capabilities", "pipelining"},
			))

			require.Equal(t, frame.TypeAgentHello, actual.frameType)

			version, ok := actual.kv.Get("version")
			assert.True(t, ok)
			assert.Equal(t, "2.0", version.Any())
		})
	}
}

func TestWorkerHandshakeAnnouncesTheLowerFrameSize(t *testing.T) {
	testCases := []struct {
		name     string
		have     uint32
		expected uint32
	}{
		{"ShouldUseHAProxyMaximumWhenLower", 16384, 16384},
		{"ShouldUseAgentMaximumWhenLower", frame.MaxFrameSize * 4, frame.MaxFrameSize},
		{"ShouldAcceptAgentMaximum", frame.MaxFrameSize, frame.MaxFrameSize},
		{"ShouldAcceptFloor", 256, 256},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := exchangeHello(t, helloWith(t,
				kvItem{"supported-versions", "2.0"},
				kvItem{"max-frame-size", tc.have},
				kvItem{"capabilities", "pipelining"},
			))

			require.Equal(t, frame.TypeAgentHello, actual.frameType)

			size, ok := actual.kv.Get("max-frame-size")
			assert.True(t, ok)
			assert.Equal(t, tc.expected, size.Any())
		})
	}
}

func helloWith(t *testing.T, items ...kvItem) *frame.Frame {
	t.Helper()

	f := frame.NewFrame()
	f.Type = frame.TypeHAProxyHello

	for _, item := range items {
		addItem(f, item.name, item.value)
	}

	return f
}

type kvItem struct {
	name  string
	value any
}

func exchangeHello(t *testing.T, hello *frame.Frame) agentFrame {
	t.Helper()

	conn := startWorker(t)

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	return readAgentFrame(t, bufio.NewReader(conn))
}
