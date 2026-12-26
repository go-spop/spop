// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package varint

import "math/bits"

// AppendUvarint appends the encoding of n to dst, which takes MaxLen bytes at most.
func AppendUvarint(dst []byte, n uint64) []byte {
	if n < 240 {
		return append(dst, byte(n))
	}

	dst = append(dst, byte(n)|0xF0) //nolint:gosec

	n = (n - 240) >> 4

	for n >= 128 {
		dst = append(dst, byte(n)|128) //nolint:gosec
		n = (n - 128) >> 7
	}

	return append(dst, byte(n))
}

// Uvarint decodes the value at the start of buf and returns it with the number
// of bytes it took, or -1 if buf ends before the value does or if it doesn't fit
// in 64 bits. Cut to them, a length would pass for a small one.
func Uvarint(buf []byte) (uint64, int) {
	if len(buf) == 0 {
		return 0, -1
	}

	n := uint64(buf[0])

	if n < 240 {
		return n, 1
	}

	shift := 4

	for i, b := range buf[1:min(len(buf), MaxLen)] {
		part := uint64(b) << shift
		if part>>shift != uint64(b) {
			return 0, -1
		}

		var carry uint64

		if n, carry = bits.Add64(n, part, 0); carry != 0 {
			return 0, -1
		}

		shift += 7

		if b < 128 {
			return n, i + 2
		}
	}

	return 0, -1
}
