// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/transport"
)

func TestWorkerDispatch(t *testing.T) {
	testCases := []struct {
		name  string
		ready bool
		have  func(*frame.Frame)
		done  bool
		err   bool
		size  uint32
	}{
		{
			name:  "ShouldAnswerNotify",
			ready: true,
			have:  func(f *frame.Frame) { f.Type = frame.TypeNotify },
		},
		{
			name:  "ShouldRefuseNotifyBeforeHandshake",
			ready: false,
			have:  func(f *frame.Frame) { f.Type = frame.TypeNotify },
			err:   true,
		},
		{
			name:  "ShouldCompleteHandshake",
			ready: false,
			have: func(f *frame.Frame) {
				f.Type = frame.TypeHAProxyHello
				addItem(f, "supported-versions", "2.0")
				addItem(f, "max-frame-size", uint32(16384))
				addItem(f, "capabilities", "pipelining")
			},
			size: 16384,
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

			f := frame.NewFrame()
			tc.have(f)

			done, err := w.dispatch(f)

			w.inflight.Wait()

			assert.Equal(t, tc.done, done)
			assert.Equal(t, tc.err, err != nil, "actual error: %v", err)
			assert.Equal(t, tc.size, w.maxFrameSize)
		})
	}
}

func newTestWorker(t *testing.T) *worker {
	t.Helper()

	client, server := net.Pipe()

	t.Cleanup(func() { client.Close() })

	go func() { _, _ = io.Copy(io.Discard, client) }()

	ctx, cancel := context.WithCancelCause(context.Background())

	t.Cleanup(func() { cancel(nil) })

	w := &worker{
		conn:    transport.NewConn(server),
		handler: func(context.Context, *Request) error { return nil },
		logger:  slog.New(slog.DiscardHandler),

		allowedFrameSize: frame.MaxFrameSize,

		ctx:    ctx,
		cancel: cancel,
	}

	w.out = newWriter(w.conn, w.writeFailed)

	t.Cleanup(w.flush)

	return w
}
