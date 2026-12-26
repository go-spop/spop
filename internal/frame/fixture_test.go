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

func TestFrameHAProxyFixtures(t *testing.T) {
	fixtures, err := filepath.Glob(filepath.Join("testdata", "haproxy", "*", "*.bin"))
	require.NoError(t, err)
	require.NotEmpty(t, fixtures)

	for _, fixture := range fixtures {
		t.Run(filepath.Base(filepath.Dir(fixture))+"/"+filepath.Base(fixture), func(t *testing.T) {
			have, err := os.ReadFile(fixture)
			require.NoError(t, err)

			f := NewFrame()

			require.NoError(t, f.ReadLimit(bytes.NewReader(have), MaxFrameSize, FromHAProxy))
			assert.True(t, f.IsFin())

			var actual bytes.Buffer

			_, err = f.Encode(&actual)
			require.NoError(t, err)
			assert.Equal(t, have, actual.Bytes())
		})
	}
}
