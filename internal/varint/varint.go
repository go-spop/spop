// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package varint

import "math/bits"

// PutUvarint encodes n into buf and returns the number of bytes written, or -1
// if buf is too small to hold the whole encoding.
//
// The value is built in a scratch array and copied over only once its full
// width is known, so a buffer that turns out to be too small is left exactly as
// it was. Writing as it went would leave the destination holding a prefix of an
// encoding that was never completed, indistinguishable from one that was.
//
// The scratch array cannot overflow: MaxLen is the widest encoding a uint64 has,
// which varint's own tests pin from both sides.
func PutUvarint(buf []byte, n uint64) int {
	var scratch [MaxLen]byte

	var p int

	if n < 240 {
		scratch[p] = byte(n)
		p++
	} else {
		scratch[p] = byte(n) | 0xF0 //nolint:gosec
		p++

		n = (n - 240) >> 4

		for n >= 128 {
			scratch[p] = byte(n) | 128 //nolint:gosec
			n = (n - 128) >> 7

			p++
		}

		scratch[p] = byte(n)
		p++
	}

	if len(buf) < p {
		return -1
	}

	copy(buf, scratch[:p])

	return p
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
