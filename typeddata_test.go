// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEncode(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected []byte
	}{
		{"ShouldEncodeNil", nil, []byte{0x00}},
		{"ShouldEncodeFalse", false, []byte{0x01}},
		{"ShouldEncodeTrue", true, []byte{0x11}},
		{"ShouldEncodeInt32", int32(100500), []byte{0x02, 0xF4, 0xFA, 0x2F}},
		{"ShouldEncodeBinary", []byte{0x10, 0x20, 0x30}, []byte{0x09, 0x03, 0x10, 0x20, 0x30}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, appendTypedData(nil, value(tc.have)))
		})
	}
}
