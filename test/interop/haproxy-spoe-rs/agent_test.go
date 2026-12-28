// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package haproxyspoers

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/test/interop/internal/peertest"
)

func TestAgent(t *testing.T) {
	if testing.Short() {
		t.Skip("interoperability tests don't run with -short")
	}

	_, err := exec.LookPath("cargo")
	require.NoError(t, err, "this test needs cargo, to build an agent in Rust")

	directory := t.TempDir()
	build := exec.Command("cargo", "build", "--locked", "--target-dir", directory)
	build.Dir = "agent"

	peertest.Run(t, peertest.Peer{
		Build:  build,
		Binary: filepath.Join(directory, "debug", "agent"),
		// The agent uses get_message, which returns only the first with a name.
		Messages: peertest.Both()[:1],
	})
}
