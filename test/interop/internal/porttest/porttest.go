// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package porttest

import (
	"fmt"
	"math/rand/v2"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Free returns a port of 127.0.0.1 that nothing listens on, and that it hasn't returned before.
func Free(t *testing.T) int {
	t.Helper()

	for range 1000 {
		port := firstPort + rand.IntN(lastPort-firstPort) //nolint:gosec
		if _, taken := ports.LoadOrStore(port, true); taken {
			continue
		}

		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			continue
		}

		require.NoError(t, listener.Close())

		return port
	}

	require.Fail(t, "no free port")

	return 0
}

// Wait returns once something listens on the address, and fails the test if that takes longer than the timeout.
func Wait(t *testing.T, address string, timeout time.Duration) {
	t.Helper()

	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", address)

		return err == nil && conn.Close() == nil
	}, timeout, 20*time.Millisecond, "nothing listens on %s", address)
}
