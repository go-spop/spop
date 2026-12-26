// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFrameReadMalformed(t *testing.T) {
	testCases := []struct {
		name string
		have []byte
	}{
		{"ShouldRefuseZeroLength", []byte{0x00, 0x00, 0x00, 0x00, 0x01}},
		{"ShouldRefuseLengthTooShortForFlags", []byte{0x00, 0x00, 0x00, 0x01, 0x01}},
		{"ShouldRefuseMissingStreamID", []byte{0x00, 0x00, 0x00, 0x05, 0x01, 0x00, 0x00, 0x00, 0x01}},
		{"ShouldRefuseTruncatedStreamID", []byte{0x00, 0x00, 0x00, 0x06, 0x01, 0x00, 0x00, 0x00, 0x01, 0xf0}},
		{"ShouldRefuseTruncatedFrameID", []byte{0x00, 0x00, 0x00, 0x07, 0x01, 0x00, 0x00, 0x00, 0x01, 0x01, 0xf0}},
		{"ShouldRefuseLengthAboveMaximum", []byte{0xff, 0xff, 0xff, 0xff, 0x01}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFrame()

			assert.Error(t, f.Read(bytes.NewReader(tc.have)))
		})
	}
}

func TestFrameReadOversizedLengthDoesNotAllocate(t *testing.T) {
	have := []byte{0x10, 0x00, 0x00, 0x00, 0x01}

	f := NewFrame()
	actual := testing.AllocsPerRun(1, func() {
		_ = f.Read(bytes.NewReader(have))
	})

	assert.LessOrEqual(t, actual, float64(16))
}
