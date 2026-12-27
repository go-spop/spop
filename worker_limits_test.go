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
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/transport"
)

func TestWorkerMaxInFlightBlocksTheNextNotify(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entered := make(chan struct{}, 3)
		release := make(chan struct{}, 3)

		client, _, _ := startWorkerLimited(t, 2, func(context.Context, *Request) error {
			entered <- struct{}{}

			<-release

			return nil
		})

		reader := completeDefaultHandshake(t, client)

		writeNotify(t, client, 1, 1)
		writeNotify(t, client, 2, 2)

		awaitEntries(t, entered, 2)

		writeNotify(t, client, 3, 3)

		assertNoEntry(t, entered)

		release <- struct{}{}

		awaitEntries(t, entered, 1)

		release <- struct{}{}

		release <- struct{}{}

		readAck(t, reader)
		readAck(t, reader)
		readAck(t, reader)
	})
}

func TestWorkerMaxInFlightZeroDispatchesWithoutLimit(t *testing.T) {
	entered := make(chan struct{}, 3)
	release := make(chan struct{})

	client, _, _ := startWorkerLimited(t, 0, func(context.Context, *Request) error {
		entered <- struct{}{}

		<-release

		return nil
	})

	reader := completeDefaultHandshake(t, client)

	writeNotify(t, client, 1, 1)
	writeNotify(t, client, 2, 2)
	writeNotify(t, client, 3, 3)

	awaitEntries(t, entered, 3)

	close(release)

	readAck(t, reader)
	readAck(t, reader)
	readAck(t, reader)
}

func TestWorkerAnswersAHAProxyDisconnectWhileSaturated(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})

	client, _, _ := startWorkerLimited(t, 2, func(context.Context, *Request) error {
		entered <- struct{}{}

		<-release

		return nil
	})

	t.Cleanup(func() { close(release) })

	reader := completeDefaultHandshake(t, client)

	writeNotify(t, client, 1, 1)
	writeNotify(t, client, 2, 2)

	awaitEntries(t, entered, 2)

	disconnect := frame.NewFrame()

	disconnect.Type = frame.TypeHAProxyDisconnect
	addItem(disconnect, "status-code", uint32(0))
	addItem(disconnect, "message", "normal")

	_, err := disconnect.Encode(client)
	require.NoError(t, err)

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeNormal)
}

func TestWorkerReadsWhileAtTheInFlightLimit(t *testing.T) {
	testCases := []struct {
		name     string
		have     int
		expected bool
	}{
		{"ShouldReadWithHandlerRunning", 1, true},
		{"ShouldReadWithNotifyWaiting", 2, true},
		{"ShouldNotReadWithBacklogFull", 3, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				entered := make(chan struct{}, tc.have)
				release := make(chan struct{})

				client, _, _ := startWorkerLimited(t, 1, func(context.Context, *Request) error {
					entered <- struct{}{}

					<-release

					return nil
				})

				reader := completeDefaultHandshake(t, client)

				for i := range tc.have {
					writeNotify(t, client, uint64(i+1), 1)
				}

				synctest.Wait()

				assert.Len(t, entered, 1)

				disconnect := frame.NewFrame()

				disconnect.Type = frame.TypeHAProxyDisconnect
				addItem(disconnect, "status-code", uint32(0))
				addItem(disconnect, "message", "normal")

				require.NoError(t, client.SetWriteDeadline(time.Now().Add(time.Second)))

				_, err := disconnect.Encode(client)

				if tc.expected {
					require.NoError(t, err)
					assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeNormal)
				} else {
					require.ErrorIs(t, err, os.ErrDeadlineExceeded)
				}

				synctest.Wait()
				close(release)
				synctest.Wait()

				assert.Len(t, entered, map[bool]int{true: 1, false: tc.have}[tc.expected])

				client.Close()
			})
		})
	}
}

func TestWorkerDoesNotRunAWaitingNotifyBehindTheLastFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entered := make(chan struct{}, 2)
		release := make(chan struct{})

		client, _, _ := startWorkerLimited(t, 1, func(context.Context, *Request) error {
			entered <- struct{}{}

			<-release

			return nil
		})

		reader := completeDefaultHandshake(t, client)

		writeNotify(t, client, 1, 1)
		writeNotify(t, client, 2, 1)

		disconnect := frame.NewFrame()

		disconnect.Type = frame.TypeHAProxyDisconnect
		addItem(disconnect, "status-code", uint32(0))
		addItem(disconnect, "message", "normal")

		_, err := disconnect.Encode(client)
		require.NoError(t, err)

		synctest.Wait()
		close(release)
		synctest.Wait()

		assert.Len(t, entered, 1)
		assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeNormal)
	})
}

func TestWorkerDoesNotRunAWaitingNotifyAfterThePeerLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entered := make(chan struct{}, 2)
		cancelled := make(chan struct{}, 2)

		client, _, _ := startWorkerLimited(t, 1, func(ctx context.Context, _ *Request) error {
			entered <- struct{}{}

			<-ctx.Done()

			cancelled <- struct{}{}

			return nil
		})

		completeDefaultHandshake(t, client)

		writeNotify(t, client, 1, 1)
		writeNotify(t, client, 2, 2)

		synctest.Wait()

		client.Close()

		synctest.Wait()

		assert.Len(t, entered, 1)
		assert.Len(t, cancelled, 1)
	})
}

func TestWorkerDrainAbandonsANotifyWaitingForASlot(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})

	client, conn, done := startWorkerLimited(t, 1, func(context.Context, *Request) error {
		entered <- struct{}{}

		<-release

		return nil
	})

	reader := completeDefaultHandshake(t, client)

	writeNotify(t, client, 1, 1)

	awaitEntries(t, entered, 1)

	writeNotify(t, client, 2, 2)

	beginDrain(t, conn, done)

	close(release)

	actual := readAck(t, reader)
	assert.Equal(t, uint64(1), actual.streamID)
	assert.Equal(t, uint64(1), actual.frameID)

	assertAgentDisconnect(t, readAgentFrame(t, reader), expectedStatusCodeNormal)

	_, err := reader.ReadByte()
	require.ErrorIs(t, err, io.EOF)

	select {
	case <-entered:
		require.FailNow(t, "the NOTIFY waiting for a slot was dispatched during the drain")
	default:
	}
}

func startWorkerLimited(t *testing.T, maxInFlight int, handler func(context.Context, *Request) error) (net.Conn, *transport.Conn, chan struct{}) {
	t.Helper()

	client, server := net.Pipe()
	conn := transport.NewConn(server)
	done := make(chan struct{})

	go serve(conn, connConfig{
		Handler:     handler,
		Logger:      slog.New(slog.DiscardHandler),
		Done:        done,
		MaxInFlight: maxInFlight,
	})

	require.NoError(t, client.SetDeadline(time.Now().Add(5*time.Second)))

	t.Cleanup(func() { client.Close() })

	return client, conn, done
}

func writeNotify(t *testing.T, w io.Writer, streamID, frameID uint64) {
	t.Helper()

	notify := frame.NewFrame()

	notify.Type = frame.TypeNotify
	notify.StreamID = streamID
	notify.FrameID = frameID

	_, err := notify.Encode(w)
	require.NoError(t, err)
}

func awaitEntries(t *testing.T, entered <-chan struct{}, n int) {
	t.Helper()

	for i := range n {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			require.FailNow(t, "too few handlers ran", "only %d of %d handlers ran", i, n)
		}
	}
}

func readAck(t *testing.T, r io.Reader) agentFrame {
	t.Helper()

	actual := readAgentFrame(t, r)
	require.Equal(t, frame.TypeAgentAck, actual.frameType)

	return actual
}

func assertNoEntry(t *testing.T, entered <-chan struct{}) {
	t.Helper()

	synctest.Wait()

	select {
	case <-entered:
		require.FailNow(t, "a handler ran while the connection was at its in-flight limit")
	default:
	}
}
