// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bytes"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/headers"
	"github.com/go-spop/spop/internal/frame"
)

func TestHAProxyFixtures(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected func(t *testing.T, f *frame.Frame)
	}{
		{"ShouldReadHello", "hello.bin", func(t *testing.T, f *frame.Frame) {
			assert.Equal(t, frame.TypeHAProxyHello, f.Type)

			list := listOf(t, f)

			_, healthcheck := list.Get("healthcheck")
			assert.False(t, healthcheck)

			size, _ := list.Get("max-frame-size")
			assert.Equal(t, uint32(16380), size.Any())

			engine, _ := list.Get("engine-id")
			assert.Len(t, engine.Any(), 36)

			version, _ := list.Get("supported-versions")
			assert.Equal(t, "2.0", version.Any())
		}},
		{"ShouldReadHealthCheck", "hello-healthcheck.bin", func(t *testing.T, f *frame.Frame) {
			assert.Equal(t, frame.TypeHAProxyHello, f.Type)

			list := listOf(t, f)

			healthcheck, _ := list.Get("healthcheck")
			assert.Equal(t, true, healthcheck.Any())

			_, engine := list.Get("engine-id")
			assert.False(t, engine)
		}},
		{"ShouldReadNotifyWithRequest", "notify-request.bin", func(t *testing.T, f *frame.Frame) {
			m, ok := messagesOf(t, f).Get("check-request")
			require.True(t, ok)

			path, _ := m.Args.Get("path")
			assert.Equal(t, "/private?a=b", path.Any())

			src, _ := m.Args.Get("src")
			assert.Equal(t, netip.MustParseAddr("127.0.0.1"), src.Any())

			absent, ok := m.Args.Get("absent")
			assert.True(t, ok)
			assert.True(t, absent.IsNull())

			data, err := m.Args.GetAs[[]byte]("headers")
			require.NoError(t, err)

			list, err := headers.Parse(data)
			require.NoError(t, err)
			assert.Equal(t, "session=john", list.Get("Cookie"))
		}},
		{"ShouldReadNotifyWithResponse", "notify-response.bin", func(t *testing.T, f *frame.Frame) {
			m, ok := messagesOf(t, f).Get("check-response")
			require.True(t, ok)

			status, _ := m.Args.Get("status")
			assert.Equal(t, int64(200), status.Any())

			data, err := m.Args.GetAs[[]byte]("headers")
			require.NoError(t, err)

			list, err := headers.Parse(data)
			require.NoError(t, err)
			assert.Equal(t, "secret", list.Get("X-Internal"))
		}},
		{"ShouldReadDisconnect", "disconnect.bin", func(t *testing.T, f *frame.Frame) {
			assert.Equal(t, frame.TypeHAProxyDisconnect, f.Type)

			list := listOf(t, f)

			code, _ := list.Get("status-code")
			assert.Equal(t, uint32(8), code.Any())

			message, _ := list.Get("message")
			assert.Equal(t, "unsupported version", message.Any())
		}},
	}

	versions, err := filepath.Glob(filepath.Join("internal", "frame", "testdata", "haproxy", "*"))
	require.NoError(t, err)
	require.NotEmpty(t, versions)

	for _, version := range versions {
		for _, tc := range testCases {
			t.Run(filepath.Base(version)+"/"+tc.name, func(t *testing.T) {
				have, err := os.ReadFile(filepath.Join(version, tc.have))
				require.NoError(t, err)

				f := frame.NewFrame()

				require.NoError(t, f.ReadLimit(bytes.NewReader(have), frame.MaxFrameSize, frame.FromHAProxy))
				assert.True(t, f.IsFin())
				tc.expected(t, f)

				var actual bytes.Buffer

				_, err = f.Encode(&actual)
				require.NoError(t, err)
				assert.Equal(t, have, actual.Bytes())
			})
		}
	}
}

func messagesOf(t *testing.T, f *frame.Frame) *Messages {
	t.Helper()

	messages := NewMessages()
	t.Cleanup(messages.Reset)

	require.NoError(t, messages.UnmarshalBinary(f.Payload))

	return messages
}

func listOf(t *testing.T, f *frame.Frame) *KV {
	t.Helper()

	list := NewKV()
	require.NoError(t, list.UnmarshalBinary(f.Payload))

	return list
}
