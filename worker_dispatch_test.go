// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
			if tc.ready {
				w.state.Store(stateReady)
			}

			f := frame.NewFrame()
			tc.have(f)

			done, err := w.dispatch(f)

			w.requests.wait()

			assert.Equal(t, tc.done, done)
			assert.Equal(t, tc.err, err != nil, "actual error: %v", err)
			assert.Equal(t, tc.size, w.maxFrameSize)
		})
	}
}

func TestWorkerHandshakeEndsOnce(t *testing.T) {
	testCases := []struct {
		name     string
		have     func(w *worker) bool
		expected int32
		ready    bool
		woken    bool
	}{
		{"ShouldBeReadyWhenHandshakeIsOver", func(w *worker) bool { return w.handshaken() }, stateReady, true, false},
		{"ShouldStayReadyWhenTimeoutIsLate", func(w *worker) bool {
			ready := w.handshaken()

			w.handshakeExpired()

			return ready
		}, stateReady, true, false},
		{"ShouldExpireWhenTimeoutIsFirst", func(w *worker) bool {
			w.handshakeExpired()

			return false
		}, stateExpired, false, true},
		{"ShouldStayExpiredWhenHandshakeIsLate", func(w *worker) bool {
			w.handshakeExpired()

			return w.handshaken()
		}, stateExpired, false, true},
		{"ShouldNotBeIdleBeforeHandshake", func(w *worker) bool {
			w.idleExpired()

			return false
		}, stateHandshake, false, false},
		{"ShouldNotExpireOnceClosed", func(w *worker) bool {
			w.stopTimers()
			w.handshakeExpired()
			w.idleExpired()

			return w.handshaken()
		}, stateClosed, false, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client, server := net.Pipe()

			t.Cleanup(func() { client.Close() })

			w := &worker{conn: transport.NewConn(server), logger: slog.New(slog.DiscardHandler)}

			assert.Equal(t, tc.ready, tc.have(w))
			assert.Equal(t, tc.expected, w.state.Load())

			read := make(chan error, 1)

			go func() {
				_, err := w.conn.Reader().Read(make([]byte, 1))
				read <- err
			}()

			if tc.woken {
				require.ErrorIs(t, <-read, os.ErrDeadlineExceeded)

				return
			}

			select {
			case err := <-read:
				require.FailNow(t, "the wait for a frame ended", "with %v", err)
			case <-time.After(20 * time.Millisecond):
			}

			require.NoError(t, client.Close())
			require.ErrorIs(t, <-read, io.EOF)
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
