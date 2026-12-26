// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/frametest"
)

func TestOptions(t *testing.T) {
	testCases := []struct {
		name     string
		have     []Option
		expected map[string]any
	}{
		{"ShouldSendMandatoryItems", nil, map[string]any{
			"supported-versions": "2.0", "max-frame-size": uint32(16384), "capabilities": "",
		}},
		{"ShouldSendAll", []Option{
			WithSupportedVersions("2.0, 1.5"), WithMaxFrameSize(256), WithCapabilities("pipelining"), WithEngineID("id"), WithHealthcheck(),
		}, map[string]any{
			"supported-versions": "2.0, 1.5", "max-frame-size": uint32(256), "capabilities": "pipelining", "engine-id": "id", "healthcheck": true,
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn, server := net.Pipe()
			defer server.Close()

			c := NewClient(conn, tc.have...)
			done := make(chan struct{})

			go func() {
				defer close(done)

				assert.Error(t, c.Hello(t.Context()))
			}()

			f := frame.NewFrame()
			assert.NoError(t, f.Read(server))

			list, err := frametest.List(f)
			require.NoError(t, err)

			actual := map[string]any{}
			for name, value := range list.All() {
				actual[name] = value.Any()
			}

			assert.Equal(t, tc.expected, actual)
			assert.NoError(t, server.Close())
			<-done
		})
	}
}
