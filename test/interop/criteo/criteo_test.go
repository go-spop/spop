// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package criteo

import (
	"io"
	"math"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/spoptest"

	"github.com/go-spop/spop/test/interop/internal/peertest"
)

func TestAgent(t *testing.T) {
	if testing.Short() {
		t.Skip("interoperability tests don't run with -short")
	}

	binary := filepath.Join(t.TempDir(), "agent")

	peertest.Run(t, peertest.Peer{
		Build:   exec.Command("go", "build", "-o", binary, "./agent"),
		Binary:  binary,
		Options: []spoptest.Option{spoptest.WithCapabilities("pipelining"), spoptest.WithEngineID("interop"), spoptest.WithAnyInteger()},
		Refused: map[string]peertest.Refusal{
			"capabilities": {Options: []spoptest.Option{spoptest.WithEngineID("interop"), spoptest.WithAnyInteger()}, Err: io.EOF},
			"engine-id":    {Options: []spoptest.Option{spoptest.WithCapabilities("pipelining"), spoptest.WithAnyInteger()}, Err: io.EOF},
			"integer":      {Options: []spoptest.Option{spoptest.WithCapabilities("pipelining"), spoptest.WithEngineID("interop")}, Err: spoptest.ErrMaxFrameSize},
		},
		Values: map[string]any{
			"null": peertest.ErrNoAnswer, "int32 negative": spop.ErrMalformedAction, "uint64": spop.ErrMalformedAction, "int64 negative": int64(0),
			"int32": int64(math.MaxInt32), "uint32": uint64(math.MaxUint32),
		},
		Messages: peertest.Both(),
	})
}
