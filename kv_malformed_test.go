// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKVUnmarshalMalformed(t *testing.T) {
	testCases := []struct {
		name string
		have []byte
	}{
		{"ShouldRefuseTruncatedNameLength", []byte{0xf0}},
		{"ShouldRefuseNameLengthBeyondBuffer", []byte{0x10, 'a'}},
		{"ShouldRefuseNameWithoutValue", []byte{0x01, 'a'}},
		{"ShouldRefuseTruncatedStringValue", []byte{0x01, 'a', 0x08, 0x10, 'b'}},
		{"ShouldRefuseNumericValueWithoutPayload", []byte{0x01, 'a', 0x02}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			k := NewKV()

			assert.Error(t, k.UnmarshalBinary(tc.have))
		})
	}
}

func TestKVUnmarshalNBMalformed(t *testing.T) {
	testCases := []struct {
		name  string
		have  []byte
		count int
	}{
		{"ShouldRefuseTruncatedNameLength", []byte{0xf0}, 1},
		{"ShouldRefuseNameLengthBeyondBuffer", []byte{0x10, 'a'}, 1},
		{"ShouldRefuseNameWithoutValue", []byte{0x01, 'a'}, 1},
		{"ShouldRefuseNumericValueWithoutPayload", []byte{0x01, 'a', 0x02}, 1},
		{"ShouldRefuseFewerPairsThanCount", []byte{0x01, 'a', 0x08, 0x01, 'b'}, 3},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			k := NewKV()

			read, err := k.unmarshalNB(tc.have, tc.count)
			assert.Error(t, err)
			assert.LessOrEqual(t, read, len(tc.have))
		})
	}
}
