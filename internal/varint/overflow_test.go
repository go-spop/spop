// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package varint

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUvarintLimit(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected uint64
		read     int
	}{
		{"ShouldDecodeMaximum", "\xff\xf0\xfe\xfe\xfe\xfe\xfe\xfe\xfe\x0e", math.MaxUint64, 10},
		{"ShouldRefuseOneMoreThanMaximum", "\xf0\xf1\xfe\xfe\xfe\xfe\xfe\xfe\xfe\x0e", 0, -1},
		{"ShouldRefuseLastByteThatDoesNotFit", "\xf0\x80\x80\x80\x80\x80\x80\x80\x80\x10", 0, -1},
		{"ShouldRefuseTooManyBytes", "\xf0\x80\x80\x80\x80\x80\x80\x80\x80\x80\x00", 0, -1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, read := Uvarint([]byte(tc.have))

			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, tc.read, read)
		})
	}
}
