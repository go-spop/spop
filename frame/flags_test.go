// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFrameEncodeRejectsAbortWithoutFin(t *testing.T) {
	f := NewFrame()
	defer ReleaseFrame(f)

	f.Type = TypeAgentAck
	f.Flags = flagAbort

	var buf bytes.Buffer

	n, err := f.Encode(&buf)
	assert.ErrorIs(t, err, ErrAbortWithoutFin)
	assert.Zero(t, n)
	assert.Zero(t, buf.Len())
}

func TestFrameEncodeAcceptsAbortWithFin(t *testing.T) {
	f := NewFrame()
	defer ReleaseFrame(f)

	f.Type = TypeAgentAck
	f.Flags = flagFin | flagAbort

	var buf bytes.Buffer

	_, err := f.Encode(&buf)
	require.NoError(t, err)
	assert.True(t, f.IsAbort())
	assert.True(t, f.IsFin())
}

func TestFrameEncodeAcceptsFinAlone(t *testing.T) {
	f := NewFrame()
	defer ReleaseFrame(f)

	f.Type = TypeAgentAck

	var buf bytes.Buffer

	_, err := f.Encode(&buf)
	assert.NoError(t, err)
}
