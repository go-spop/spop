// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func FuzzRead(f *testing.F) {
	fixtures, err := filepath.Glob(filepath.Join("testdata", "haproxy", "*", "*.bin"))
	require.NoError(f, err)
	require.NotEmpty(f, fixtures)

	for _, fixture := range fixtures {
		have, err := os.ReadFile(fixture)
		require.NoError(f, err)

		f.Add(have)
	}

	f.Add([]byte("\x00\x00\x00\x13\x65\x00\x00\x00\x01\x00\x00\x07version\x08\x032.0"))
	f.Add([]byte("\x00\x00\x00\x14\x66\x00\x00\x00\x01\x00\x00\x0bstatus-code\x03\x00"))
	f.Add([]byte("\x00\x00\x00\x11\x67\x00\x00\x00\x01\x01\x01\x01\x03\x02\x05allow\x11"))

	f.Fuzz(func(t *testing.T, data []byte) {
		have := NewFrame()

		if have.Read(bytes.NewReader(data)) != nil {
			return
		}

		require.LessOrEqual(t, int(have.Len)+frameLengthPrefix, len(data))

		var encoded bytes.Buffer

		_, err := have.Encode(&encoded)
		require.NoError(t, err)

		again := NewFrame()
		require.NoError(t, again.Read(bytes.NewReader(encoded.Bytes())))

		assert.Equal(t, have.Type, again.Type)
		assert.Equal(t, have.StreamID, again.StreamID)
		assert.Equal(t, have.FrameID, again.FrameID)
		assert.Equal(t, have.EngineID, again.EngineID)
		assert.Equal(t, have.Healthcheck, again.Healthcheck)
		assert.Equal(t, have.MaxFrameSize, again.MaxFrameSize)

		var actual bytes.Buffer

		_, err = again.Encode(&actual)
		require.NoError(t, err)
		assert.Equal(t, encoded.Bytes(), actual.Bytes())
	})
}
