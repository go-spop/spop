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

func TestWorkerAgentHelloForcesZeroIdentifiers(t *testing.T) {
	conn := startWorker(t)
	reader := bufio.NewReader(conn)

	hello := helloWith(t,
		kvItem{"supported-versions", "2.0"},
		kvItem{"max-frame-size", uint32(16384)},
		kvItem{"capabilities", "pipelining"},
	)
	defer frame.ReleaseFrame(hello)

	hello.StreamID = 42
	hello.FrameID = 99

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	actual := readAgentFrame(t, reader)

	require.Equal(t, frame.TypeAgentHello, actual.frameType)

	assert.Equal(t, uint64(0), actual.streamID)
	assert.Equal(t, uint64(0), actual.frameID)
}
