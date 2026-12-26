// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/request"
)

func TestWorkerKeepsConnectionWhenHandlerChecks(t *testing.T) {
	checked := make(chan error, 2)

	conn := startWorkerWith(t, func(_ context.Context, r *request.Request) {
		r.Actions.SetVar(action.ScopeTransaction, "url", strings.Repeat("a", 16384))

		err := r.Check()
		checked <- err

		if err != nil {
			r.Actions.Reset()
		}
	})
	reader := bufio.NewReader(conn)

	hello := haproxyHello(t)
	defer frame.ReleaseFrame(hello)

	_, err := hello.Encode(conn)
	require.NoError(t, err)
	readAgentFrame(t, reader)

	for i := range uint64(2) {
		writeNotify(t, conn, i+1, 1)
		require.ErrorIs(t, <-checked, frame.ErrFrameTooBig)

		actual := readAgentFrame(t, reader)
		assert.Equal(t, frame.TypeAgentAck, actual.frameType)
		assert.Equal(t, i+1, actual.streamID)
	}
}
