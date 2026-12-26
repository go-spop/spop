// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package message

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMessagesDecodeMalformed(t *testing.T) {
	testCases := []struct {
		name string
		have []byte
	}{
		{"ShouldRefuseTruncatedNameLength", []byte{0xf0}},
		{"ShouldRefuseNameLengthBeyondBuffer", []byte{0x20, 'a', 'b'}},
		{"ShouldRefuseMissingArgumentCount", []byte{0x01, 'a'}},
		{"ShouldRefuseArgumentCountBeyondPayload", []byte{0x01, 'a', 0x05}},
		{"ShouldRefuseArgumentNameLengthBeyondBuffer", []byte{0x01, 'a', 0x01, 0x40, 'x'}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m := NewMessages()

			assert.Error(t, m.UnmarshalBinary(tc.have))
		})
	}
}
