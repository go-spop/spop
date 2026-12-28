// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package negasus

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/go-spop/spop/test/interop/internal/peertest"
)

func TestAgent(t *testing.T) {
	if testing.Short() {
		t.Skip("interoperability tests don't run with -short")
	}

	binary := filepath.Join(t.TempDir(), "agent")

	peertest.Run(t, peertest.Peer{
		Build:    exec.Command("go", "build", "-o", binary, "./agent"),
		Binary:   binary,
		Values:   map[string]any{"ipv4": peertest.ErrNoAnswer, "ipv6": peertest.ErrNoAnswer},
		Messages: peertest.Both(),
	})
}
