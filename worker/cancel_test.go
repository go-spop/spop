// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"bufio"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/request"
)

func TestWorkerCancelsHandlersWhenTheConnectionGoes(t *testing.T) {
	entered := make(chan struct{})
	stopped := make(chan struct{})

	conn := startWorkerWith(t, func(ctx context.Context, _ *request.Request) error {
		close(entered)
		<-ctx.Done()
		close(stopped)

		return nil
	})

	reader := bufio.NewReader(conn)

	hello := haproxyHello(t)
	defer frame.ReleaseFrame(hello)

	_, err := hello.Encode(conn)
	require.NoError(t, err)

	require.Equal(t, frame.TypeAgentHello, readAgentFrame(t, reader).frameType)

	notify := frame.AcquireFrame()
	defer frame.ReleaseFrame(notify)

	notify.Type = frame.TypeNotify
	notify.StreamID = 1
	notify.FrameID = 1

	_, err = notify.Encode(conn)
	require.NoError(t, err)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the handler never ran")
	}

	require.NoError(t, conn.Close())

	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the handler was never cancelled")
	}
}
