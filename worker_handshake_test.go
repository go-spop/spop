// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/transport"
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
		agent    uint32
		have     uint32
		expected uint32
	}{
		{"ShouldUseHAProxyMaximumWhenLower", 0, 16384, 16384},
		{"ShouldUseAgentMaximumWhenLower", 0, frame.MaxFrameSize * 4, frame.MaxFrameSize},
		{"ShouldAcceptAgentMaximum", 0, frame.MaxFrameSize, frame.MaxFrameSize},
		{"ShouldAcceptFloor", 0, 256, 256},
		{"ShouldUseAgentOptionWhenLower", 4096, 16384, 4096},
		{"ShouldUseHAProxyMaximumWhenLowerThanAgentOption", 4096, 1024, 1024},
		{"ShouldAcceptAgentOption", 4096, 4096, 4096},
		{"ShouldUseAgentOptionOfFloor", 256, 16384, 256},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client, server := net.Pipe()

			t.Cleanup(func() { client.Close() })

			require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))

			go serve(transport.NewConn(server), connConfig{
				Handler:      func(context.Context, *Request) error { return nil },
				Logger:       slog.New(slog.DiscardHandler),
				MaxFrameSize: tc.agent,
			})

			hello := helloWith(t,
				kvItem{"supported-versions", "2.0"},
				kvItem{"max-frame-size", tc.have},
				kvItem{"capabilities", "pipelining"},
			)

			_, err := hello.Encode(client)
			require.NoError(t, err)

			actual := readAgentFrame(t, bufio.NewReader(client))

			require.Equal(t, frame.TypeAgentHello, actual.frameType)

			size, ok := actual.kv.Get("max-frame-size")
			assert.True(t, ok)
			assert.Equal(t, tc.expected, size.Any())
		})
	}
}

func TestWorkerUsesTheFrameSizeOfTheAgent(t *testing.T) {
	testCases := []struct {
		name     string
		have     int
		expected Actions
	}{
		{"ShouldSendAnswerThatFits", 200, Actions{NewSetVar(ScopeTransaction, "url", strings.Repeat("a", 200))}},
		{"ShouldFailAnswerAboveIt", 300, Actions{NewSetVar(ScopeTransaction, "error", int64(259))}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client, server := net.Pipe()

			t.Cleanup(func() { client.Close() })

			require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))

			size := make(chan uint32, 1)

			go serve(transport.NewConn(server), connConfig{
				Handler: func(_ context.Context, req *Request) error {
					size <- req.MaxFrameSize

					req.Actions.SetVar(ScopeTransaction, "url", strings.Repeat("a", tc.have))

					return nil
				},
				Logger:       slog.New(slog.DiscardHandler),
				MaxFrameSize: 256,
			})

			reader := bufio.NewReader(client)

			_, err := haproxyHello(t).Encode(client)
			require.NoError(t, err)

			readAgentFrame(t, reader)

			writeNotify(t, client, 1, 1)

			ack := frame.NewFrame()

			require.NoError(t, ack.Read(reader))

			actions, err := actionsOf(ack)
			require.NoError(t, err)

			assert.Equal(t, tc.expected, actions)
			assert.Equal(t, uint32(256), <-size)

			_, err = client.Write([]byte{0x00, 0x00, 0x01, 0x01, 0x03})
			require.NoError(t, err)

			assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeFrameTooBig)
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
