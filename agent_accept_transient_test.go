// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAgentServeRetriesTransientAcceptErrors(t *testing.T) {
	testCases := []struct {
		name string
		have error
	}{
		{"ShouldRetryTooManyOpenFiles", syscall.EMFILE},
		{"ShouldRetryFullSystemFileTable", syscall.ENFILE},
		{"ShouldRetryInterrupted", syscall.EINTR},
		{"ShouldRetryNoBufferSpace", syscall.ENOBUFS},
		{"ShouldRetryOutOfMemory", syscall.ENOMEM},
		{"ShouldRetryTimeout", timeoutError{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				err := tc.have
				if _, ok := err.(net.Error); !ok {
					err = &net.OpError{Op: "accept", Net: "tcp", Err: err}
				}

				retried := make(chan struct{}, 1)
				l := &fakeListener{accept: func(calls int64) (net.Conn, error) {
					if calls == 3 {
						select {
						case retried <- struct{}{}:
						default:
						}
					}

					return nil, err
				}}

				a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

				served := make(chan error, 1)
				go func() { served <- a.Serve(l) }()

				select {
				case <-retried:
				case err := <-served:
					require.FailNow(t, "Serve gave up on a transient error instead of retrying", "%v", err)
				case <-time.After(5 * time.Second):
					require.FailNow(t, "accept was never retried")
				}

				require.NoError(t, a.Shutdown(context.Background()))

				select {
				case err := <-served:
					require.ErrorIs(t, err, ErrShutdown)
				case <-time.After(5 * time.Second):
					require.FailNow(t, "Serve never returned")
				}
			})
		})
	}
}

func TestAgentServeReturnsAnErrorItCannotClassify(t *testing.T) {
	testCases := []struct {
		name string
		have error
	}{
		{"ShouldReturnPlainError", errors.New("listener is broken")},
		{"ShouldReturnListenerClosed", net.ErrClosed},
		{"ShouldReturnPermissionError", &net.OpError{Op: "accept", Err: syscall.EACCES}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := &fakeListener{accept: func(int64) (net.Conn, error) { return nil, tc.have }}

			a := NewAgent(noopHandler, WithLogger(slog.New(slog.DiscardHandler)))

			require.ErrorIs(t, a.Serve(l), tc.have)
		})
	}
}

type timeoutError struct{}

func (timeoutError) Error() string { return "accept timed out" }

func (timeoutError) Timeout() bool { return true }
