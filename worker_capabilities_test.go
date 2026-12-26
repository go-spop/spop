// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
)

func TestWorkerAdvertisesOnlyPipelining(t *testing.T) {
	testCases := []struct {
		name string
		have []kvItem
	}{
		{
			"ShouldNotAdvertiseAsyncWithEngineID",
			[]kvItem{
				{"supported-versions", "2.0"},
				{"max-frame-size", uint32(16384)},
				{"capabilities", "pipelining,async"},
				{"engine-id", "engine-1"},
			},
		},
		{
			"ShouldNotAdvertiseAsyncWithoutEngineID",
			[]kvItem{
				{"supported-versions", "2.0"},
				{"max-frame-size", uint32(16384)},
				{"capabilities", "pipelining,async"},
			},
		},
		{
			"ShouldAdvertisePipelining",
			[]kvItem{
				{"supported-versions", "2.0"},
				{"max-frame-size", uint32(16384)},
				{"capabilities", "pipelining"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := exchangeHello(t, helloWith(t, tc.have...))

			require.Equal(t, frame.TypeAgentHello, actual.frameType)

			capabilities, ok := actual.kv.Get("capabilities")
			assert.True(t, ok)
			assert.Equal(t, "pipelining", capabilities.Any())
		})
	}
}
