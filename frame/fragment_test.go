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

func TestFrameReadFin(t *testing.T) {
	testCases := []struct {
		name     string
		have     []byte
		expected error
	}{
		{
			"ShouldAcceptFin",
			[]byte{0x00, 0x00, 0x00, 0x0c, 0x03, 0x00, 0x00, 0x00, 0x01, 0x01, 0x01, 0x03, 'm', 's', 'g', 0x00},
			nil,
		},
		{
			"ShouldAcceptAbortWithFin",
			[]byte{0x00, 0x00, 0x00, 0x0c, 0x03, 0x00, 0x00, 0x00, 0x03, 0x01, 0x01, 0x03, 'm', 's', 'g', 0x00},
			nil,
		},
		{
			"ShouldRefuseFragment",
			[]byte{0x00, 0x00, 0x00, 0x0c, 0x03, 0x00, 0x00, 0x00, 0x00, 0x01, 0x01, 0x03, 'm', 's', 'g', 0x00},
			ErrFragmented,
		},
		{
			"ShouldRefuseAbortWithoutFin",
			[]byte{0x00, 0x00, 0x00, 0x0c, 0x03, 0x00, 0x00, 0x00, 0x02, 0x01, 0x01, 0x03, 'm', 's', 'g', 0x00},
			ErrFragmented,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := AcquireFrame()
			defer ReleaseFrame(f)

			err := f.Read(bytes.NewReader(tc.have))

			if tc.expected != nil {
				require.ErrorIs(t, err, tc.expected)
				assert.Zero(t, f.Messages.Len())

				return
			}

			require.NoError(t, err)
			assert.Equal(t, 1, f.Messages.Len())
		})
	}
}

func TestFrameEncodeFin(t *testing.T) {
	testCases := []struct {
		name     string
		have     uint32
		expected error
	}{
		{"ShouldAcceptFin", flagFin, nil},
		{"ShouldAcceptAbortWithFin", flagFin | flagAbort, nil},
		{"ShouldRefuseFragment", 0, ErrFragmented},
		{"ShouldRefuseAbortWithoutFin", flagAbort, ErrAbortWithoutFin},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := AcquireFrame()
			defer ReleaseFrame(f)

			f.Type = TypeAgentAck
			f.Flags = tc.have

			var buf bytes.Buffer

			_, err := f.Encode(&buf)

			assert.ErrorIs(t, err, tc.expected)
			assert.Equal(t, tc.expected != nil, buf.Len() == 0)
		})
	}
}
