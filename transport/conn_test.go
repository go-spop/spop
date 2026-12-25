// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package transport

import (
	"bytes"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConnWritePayloadSerialisesConcurrentWriters(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	c := NewConn(server)

	const (
		writers   = 8
		runLength = 64
	)

	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			_ = c.WritePayload(func(w io.Writer) error {
				half := bytes.Repeat([]byte{"abcdefghijklmnopqrstuvwxyz"[id]}, runLength/2)
				if _, err := w.Write(half); err != nil {
					return err
				}

				time.Sleep(2 * time.Millisecond)

				_, err := w.Write(half)

				return err
			})
		}(i)
	}

	actual := make([]byte, writers*runLength)
	done := make(chan error, 1)

	go func() {
		_, err := io.ReadFull(client, actual)
		done <- err
	}()

	wg.Wait()

	require.NoError(t, <-done)

	for i := 0; i < len(actual); i += runLength {
		run := actual[i : i+runLength]
		require.Equal(t, runLength, bytes.Count(run, run[:1]), "payload at offset %d is interleaved: %q", i, run)
	}
}

func TestConnCloseIsIdempotent(t *testing.T) {
	_, server := net.Pipe()

	c := NewConn(server)

	assert.False(t, c.IsClosed())

	require.NoError(t, c.Close())

	assert.True(t, c.IsClosed())

	require.NoError(t, c.Close())
}

func TestConnWritePayloadFailsWhenClosed(t *testing.T) {
	_, server := net.Pipe()

	c := NewConn(server)
	require.NoError(t, c.Close())

	err := c.WritePayload(func(w io.Writer) error {
		_, err := w.Write([]byte{0x01})
		return err
	})
	require.Error(t, err)
}

func TestConnWriteFrameWritesEveryByte(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	c := NewConn(server)

	expected := []byte{0x00, 0x00, 0x00, 0x01, 0x65}

	actual := make([]byte, len(expected))
	done := make(chan error, 1)

	go func() {
		_, err := io.ReadFull(client, actual)
		done <- err
	}()

	require.NoError(t, c.WriteFrame(expected))

	require.NoError(t, <-done)

	assert.Equal(t, expected, actual)
}

func TestConnWriteFrameFailsWhenClosed(t *testing.T) {
	_, server := net.Pipe()

	c := NewConn(server)
	require.NoError(t, c.Close())

	require.Error(t, c.WriteFrame([]byte{0x01}))
}

func TestConnWritePayloadHonoursTheWriteTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, server := net.Pipe()
		defer client.Close()

		c := NewConn(server)
		c.SetWriteTimeout(50 * time.Millisecond)

		done := make(chan error, 1)
		go func() {
			done <- c.WriteFrame([]byte{0x00, 0x00, 0x00, 0x01, 0x65})
		}()

		select {
		case err := <-done:
			require.ErrorIs(t, err, os.ErrDeadlineExceeded)
		case <-time.After(5 * time.Second):
			require.FailNow(t, "the write never returned; the timeout was not applied")
		}
	})
}

func TestConnWritePayloadZeroTimeoutDoesNotExpire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, server := net.Pipe()
		defer client.Close()

		c := NewConn(server)

		expected := []byte{0x00, 0x00, 0x00, 0x01, 0x65}

		done := make(chan error, 1)
		go func() {
			done <- c.WriteFrame(expected)
		}()

		time.Sleep(100 * time.Millisecond)

		actual := make([]byte, len(expected))
		_, err := io.ReadFull(client, actual)
		require.NoError(t, err)

		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			require.FailNow(t, "the write never returned")
		}
	})
}

func TestConnWritePayloadClearsTheDeadlineAfterwards(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	c := NewConn(server)
	c.SetWriteTimeout(2 * time.Second)

	expected := []byte{0x00, 0x00, 0x00, 0x01, 0x65}

	for range 2 {
		done := make(chan error, 1)
		go func() {
			done <- c.WriteFrame(expected)
		}()

		actual := make([]byte, len(expected))
		_, err := io.ReadFull(client, actual)
		require.NoError(t, err)

		require.NoError(t, <-done)
	}
}

func TestConnWriteTimeoutRoundTrips(t *testing.T) {
	_, server := net.Pipe()
	defer server.Close()

	c := NewConn(server)
	assert.Zero(t, c.WriteTimeout())

	c.SetWriteTimeout(3 * time.Second)

	assert.Equal(t, 3*time.Second, c.WriteTimeout())
}

func TestConnSetReadDeadline(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	c := NewConn(server)

	require.NoError(t, c.SetReadDeadline(time.Now().Add(-time.Second)))

	buf := make([]byte, 1)
	_, err := c.Reader().Read(buf)
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)
}
