// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDecodeMalformed(t *testing.T) {
	testCases := []struct {
		name string
		have []byte
	}{
		{"ShouldRefuseInt32WithoutValue", []byte{0x02}},
		{"ShouldRefuseUint32WithoutValue", []byte{0x03}},
		{"ShouldRefuseInt64WithoutValue", []byte{0x04}},
		{"ShouldRefuseUint64WithoutValue", []byte{0x05}},
		{"ShouldRefuseInt32WithTruncatedVarint", []byte{0x02, 0xf0}},
		{"ShouldRefuseIPv4WithoutPayload", []byte{0x06}},
		{"ShouldRefuseIPv4WithTruncatedPayload", []byte{0x06, 0x7f, 0x00}},
		{"ShouldRefuseIPv6WithoutPayload", []byte{0x07}},
		{"ShouldRefuseIPv6WithTruncatedPayload", []byte{0x07, 0x01, 0x02, 0x03}},
		{"ShouldRefuseStringWithoutLength", []byte{0x08}},
		{"ShouldRefuseStringWithTruncatedLength", []byte{0x08, 0xf0}},
		{"ShouldRefuseStringWithLengthBeyondBuffer", []byte{0x08, 0x10, 'a', 'b'}},
		{"ShouldRefuseBinaryWithoutLength", []byte{0x09}},
		{"ShouldRefuseBinaryWithTruncatedLength", []byte{0x09, 0xf0}},
		{"ShouldRefuseBinaryWithLengthBeyondBuffer", []byte{0x09, 0x10, 0x01}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, n, err := decodeTypedData(tc.have)
			assert.Error(t, err, "n=%d", n)
		})
	}
}

func TestDecodeNeverSucceedsWithoutConsuming(t *testing.T) {
	testCases := []struct {
		name string
		have []byte
	}{
		{"ShouldNotAcceptInt32WithoutValue", []byte{0x02}},
		{"ShouldNotAcceptUint32WithoutValue", []byte{0x03}},
		{"ShouldNotAcceptInt64WithoutValue", []byte{0x04}},
		{"ShouldNotAcceptUint64WithoutValue", []byte{0x05}},
		{"ShouldNotAcceptInt32WithTruncatedVarint", []byte{0x02, 0xf0}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, n, err := decodeTypedData(tc.have)
			assert.False(t, err == nil && n == 0, "reported success while consuming 0 bytes")
		})
	}
}
