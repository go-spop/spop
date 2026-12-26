// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
)

func TestWorkerRefusesFragments(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected uint32
	}{
		{
			"ShouldRefuseFragmentedNotify",
			[]byte{0x00, 0x00, 0x00, 0x0c, 0x03, 0x00, 0x00, 0x00, 0x00, 0x01, 0x01, 0x03, 'm', 's', 'g', 0x00},
			10,
		},
		{
			"ShouldRefuseFragmentedDisconnect",
			[]byte{0x00, 0x00, 0x00, 0x07, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
			10,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn := startWorker(t)
			reader := bufio.NewReader(conn)

			hello := haproxyHello(t)
			defer frame.ReleaseFrame(hello)

			_, err := hello.Encode(conn)
			require.NoError(t, err)
			require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

			_, err = conn.Write(tc.have)
			require.NoError(t, err)

			actual := readAgentFrame(t, reader)
			assert.Equal(t, frame.TypeAgentDisconnect, actual.frameType)

			code, _ := actual.kv.Get("status-code")
			assert.Equal(t, tc.expected, code)
			assertConnectionClosed(t, conn, reader)
		})
	}
}
