// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"context"
	"io"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/logger"
	"github.com/go-spop/spop/request"
	"github.com/go-spop/spop/transport"
)

func TestWorkerDispatchReportsFrameOwnership(t *testing.T) {
	testCases := []struct {
		name        string
		ready       bool
		have        func(*frame.Frame)
		transferred bool
		done        bool
		err         bool
	}{
		{
			name:        "ShouldTransferNotify",
			ready:       true,
			have:        func(f *frame.Frame) { f.Type = frame.TypeNotify },
			transferred: true,
		},
		{
			name:  "ShouldRefuseNotifyBeforeHandshake",
			ready: false,
			have:  func(f *frame.Frame) { f.Type = frame.TypeNotify },
			err:   true,
		},
		{
			name:  "ShouldNotTransferCompletedHandshake",
			ready: false,
			have: func(f *frame.Frame) {
				f.Type = frame.TypeHAProxyHello
				f.KV.Add("supported-versions", "2.0")
				f.KV.Add("max-frame-size", uint32(16384))
				f.KV.Add("capabilities", "pipelining")
			},
		},
		{
			name:  "ShouldRefuseSecondHello",
			ready: true,
			have:  func(f *frame.Frame) { f.Type = frame.TypeHAProxyHello },
			err:   true,
		},
		{
			name:  "ShouldRefuseDisconnectBeforeHandshake",
			ready: false,
			have:  func(f *frame.Frame) { f.Type = frame.TypeHAProxyDisconnect },
			err:   true,
		},
		{
			name:  "ShouldRefuseUnknownFrameType",
			ready: true,
			have:  func(f *frame.Frame) { f.Type = frame.Type(0x7f) },
			err:   true,
		},
		{
			name:  "ShouldRefuseAgentFrameType",
			ready: true,
			have:  func(f *frame.Frame) { f.Type = frame.TypeAgentAck },
			err:   true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newTestWorker(t)
			w.ready = tc.ready

			f := frame.AcquireFrame()
			tc.have(f)

			transferred, done, err := w.dispatch(f)

			if transferred {
				w.inflight.Wait()
			} else {
				frame.ReleaseFrame(f)
			}

			assert.Equal(t, tc.transferred, transferred)
			assert.Equal(t, tc.done, done)
			assert.Equal(t, tc.err, err != nil, "actual error: %v", err)
		})
	}
}

func newTestWorker(t *testing.T) *worker {
	t.Helper()

	client, server := net.Pipe()

	t.Cleanup(func() { client.Close() })

	go func() { _, _ = io.Copy(io.Discard, client) }()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	return &worker{
		conn:    transport.NewConn(server),
		handler: func(context.Context, *request.Request) error { return nil },
		logger:  logger.NewNop(),
		ctx:     ctx,
		cancel:  cancel,
	}
}
