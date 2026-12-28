// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package dropmorepackets

import (
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-spop/spop"

	"github.com/go-spop/spop/test/interop/internal/peertest"
)

func TestAgent(t *testing.T) {
	if testing.Short() {
		t.Skip("interoperability tests don't run with -short")
	}

	binary := filepath.Join(t.TempDir(), "agent")

	peertest.Run(t, peertest.Peer{
		Build:  exec.Command("go", "build", "-o", binary, "./agent"),
		Binary: binary,
		Values: map[string]any{
			"int32": int64(math.MaxInt32), "int32 negative": int64(-1), "uint32": int64(math.MaxUint32), "uint64": int64(-1),
		},
		// SPOE section 3.3: NB-ARGS is the number of arguments of a message. The library reads on after the last one, and
		// takes the name of the next message for one more.
		Messages:   slices.Insert(peertest.Both(), 1, spop.NewSetVar(spop.ScopeTransaction, "echo", false)),
		Disconnect: peertest.ErrNoAnswer,
	})
}
