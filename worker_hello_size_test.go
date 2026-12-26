// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/go-spop/spop/internal/frame"
)

func TestWorkerHandshakeChecksHelloSize(t *testing.T) {
	testCases := []struct {
		name     string
		have     int
		expected frame.Type
		code     any
	}{
		// Section 3.2.4: "The HAPROXY-HELLO frame must be lower or equal to this value".
		{"ShouldAcceptHelloWithinItsMaximum", 36, frame.TypeAgentHello, nil},
		{"ShouldRefuseHelloAboveItsMaximum", 256, frame.TypeAgentDisconnect, uint32(3)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := exchangeHello(t, helloWith(t,
				kvItem{"supported-versions", "2.0"},
				kvItem{"max-frame-size", uint32(256)},
				kvItem{"capabilities", "pipelining"},
				kvItem{"engine-id", strings.Repeat("a", tc.have)},
			))

			assert.Equal(t, tc.expected, actual.frameType)

			code, _ := actual.kv.Get("status-code")
			assert.Equal(t, tc.code, code.Any())
		})
	}
}
