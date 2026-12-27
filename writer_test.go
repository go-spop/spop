// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"io"
	"net"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/transport"
)

func TestWriterWritesTheLastFrameLast(t *testing.T) {
	testCases := []struct {
		name     string
		have     [][]byte
		last     []byte
		expected []byte
	}{
		{"ShouldWriteFramesInOrder", [][]byte{{0x01}, {0x02}, {0x03, 0x04}}, nil, []byte{0x01, 0x02, 0x03, 0x04}},
		{"ShouldWriteLastFrameAfterThoseThatWait", [][]byte{{0x01}, {0x02}, {0x03}}, []byte{0x7f}, []byte{0x01, 0x02, 0x03, 0x7f}},
		{"ShouldWriteLastFrameAlone", nil, []byte{0x7f}, []byte{0x7f}},
		{"ShouldWriteNothing", nil, nil, []byte{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, w, _ := startWriter(t, 0)

				for _, frame := range tc.have {
					require.NoError(t, w.send(frame))
				}

				finished := make(chan error, 1)
				go func() { finished <- w.finish(tc.last) }()

				actual := make([]byte, len(tc.expected))

				_, err := io.ReadFull(client, actual)
				require.NoError(t, err)

				assert.Equal(t, tc.expected, actual)

				require.NoError(t, <-finished)

				assert.True(t, w.isStopped())
				assert.ErrorIs(t, w.send([]byte{0x05}), errAfterDisconnect)
				assert.NoError(t, w.finish([]byte{0x06}))

				require.NoError(t, client.SetReadDeadline(time.Now().Add(time.Second)))

				_, err = client.Read(make([]byte, 1))
				assert.ErrorIs(t, err, os.ErrDeadlineExceeded)
			})
		})
	}
}

func TestWriterWritesFramesThatWaitAtOnce(t *testing.T) {
	testCases := []struct {
		name     string
		have     [][]byte
		expected [][]byte
	}{
		{"ShouldWriteOneFrame", [][]byte{{0x01}}, [][]byte{{0x01}}},
		{"ShouldWriteSecondFrameAfterFirst", [][]byte{{0x01}, {0x02}}, [][]byte{{0x01}, {0x02}}},
		{"ShouldWriteFramesThatWaitInOneWrite", [][]byte{{0x01}, {0x02}, {0x03, 0x04}, {0x05}}, [][]byte{{0x01}, {0x02, 0x03, 0x04, 0x05}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, w, _ := startWriter(t, 0)

				for _, frame := range tc.have {
					require.NoError(t, w.send(frame))

					synctest.Wait()
				}

				buf := make([]byte, 64)

				for _, expected := range tc.expected {
					n, err := client.Read(buf)
					require.NoError(t, err)

					assert.Equal(t, expected, buf[:n])
				}

				require.NoError(t, w.finish(nil))
			})
		})
	}
}

func TestWriterKeepsHandlersWaitingForASlowPeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, w, _ := startWriter(t, 0)

		sent := make(chan error, writerQueue+2)

		for range writerQueue + 2 {
			go func() { sent <- w.send([]byte{0x01}) }()

			synctest.Wait()
		}

		assert.Len(t, sent, writerQueue+1)

		buf := make([]byte, 1)

		_, err := io.ReadFull(client, buf)
		require.NoError(t, err)

		synctest.Wait()

		assert.Len(t, sent, writerQueue+2)

		go func() { _, _ = io.Copy(io.Discard, client) }()

		require.NoError(t, w.finish(nil))
	})
}

func TestWriterLimitsWhatItWritesAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, w, _ := startWriter(t, 0)

		for range 2 * writerQueue {
			go func() { _ = w.send([]byte{0x01}) }()

			synctest.Wait()
		}

		buf := make([]byte, 4*writerQueue)

		for _, expected := range []int{1, writerQueue + 1, writerQueue - 2} {
			n, err := client.Read(buf)
			require.NoError(t, err)

			assert.Equal(t, expected, n)
		}

		require.NoError(t, w.finish(nil))
	})
}

func TestWriterKeepsBuffersOfALimitedSize(t *testing.T) {
	testCases := []struct {
		name     string
		have     int
		size     int
		expected int
	}{
		{"ShouldKeepSmallBuffer", 1, 128, 1},
		{"ShouldKeepBufferAtTheLimit", 1, keptSize, 1},
		{"ShouldNotKeepBufferAboveTheLimit", 1, keptSize + 1, 0},
		{"ShouldKeepAFewOfManyBuffers", writerQueue, 128, keptBuffers},
		{"ShouldNotKeepAnyOfManyLargeBuffers", writerQueue, 16384, 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, w, _ := startWriter(t, 0)

				go func() { _, _ = io.Copy(io.Discard, client) }()

				for range tc.have {
					require.NoError(t, w.send(make([]byte, 1, tc.size)))
				}

				synctest.Wait()

				assert.Len(t, w.free, tc.expected)

				for range tc.expected {
					buf := w.buffer()

					assert.Empty(t, buf)
					assert.Equal(t, tc.size, cap(buf))
				}

				assert.Nil(t, w.buffer())

				require.NoError(t, w.finish(nil))
				require.NoError(t, client.Close())
			})
		})
	}
}

func TestReusable(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected bool
	}{
		{"ShouldKeepSmallBuffer", make([]byte, 5, 128), true},
		{"ShouldKeepBufferAtTheLimit", make([]byte, 5, keptSize), true},
		{"ShouldNotKeepBufferAboveTheLimit", make([]byte, 5, keptSize+1), false},
		{"ShouldNotKeepNothing", nil, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := reusable(tc.have)

			assert.Empty(t, actual)
			assert.Equal(t, tc.expected, actual != nil)
		})
	}
}

func TestWriterStopsWhenAWriteFails(t *testing.T) {
	testCases := []struct {
		name     string
		have     [][]byte
		last     []byte
		failed   bool
		expected bool
	}{
		{"ShouldTellOfFrameThatFailed", [][]byte{{0x01}}, nil, true, false},
		{"ShouldTellOnceOfFramesThatFailed", [][]byte{{0x01}, {0x02}}, []byte{0x7f}, true, false},
		{"ShouldReturnErrorOfLastFrame", nil, []byte{0x7f}, false, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, w, failed := startWriter(t, 50*time.Millisecond)

				for _, frame := range tc.have {
					require.NoError(t, w.send(frame))
				}

				synctest.Wait()

				err := w.finish(tc.last)

				assert.Equal(t, tc.expected, err != nil, "actual error: %v", err)
				assert.Len(t, failed, map[bool]int{true: 1}[tc.failed])
				assert.ErrorIs(t, w.send([]byte{0x05}), errAfterDisconnect)
				assert.NoError(t, w.finish(nil))

				for len(failed) > 0 {
					assert.ErrorIs(t, <-failed, os.ErrDeadlineExceeded)
				}
			})
		})
	}
}

func startWriter(t *testing.T, timeout time.Duration) (net.Conn, *writer, <-chan error) {
	t.Helper()

	client, server := net.Pipe()

	t.Cleanup(func() { client.Close() })

	conn := transport.NewConn(server)
	conn.SetWriteTimeout(timeout)

	failed := make(chan error, 2)

	return client, newWriter(conn, func(err error) { failed <- err }), failed
}
