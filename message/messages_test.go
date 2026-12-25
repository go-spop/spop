// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package message

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMessagesGetByIndex(t *testing.T) {
	testCases := []struct {
		name     string
		have     int
		expected error
	}{
		{"ShouldReturnFirst", 0, nil},
		{"ShouldErrBeforeFirst", -1, ErrMessageNotFound},
		{"ShouldErrAfterLast", 1, ErrMessageNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			messages := Messages{{Name: "auth"}}

			actual, err := messages.GetByIndex(tc.have)

			assert.ErrorIs(t, err, tc.expected)
			assert.Equal(t, tc.expected == nil, actual != nil)
		})
	}
}
