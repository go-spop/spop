// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package varint

// MaxLen is the largest number of bytes AppendUvarint can add. The first byte
// carries 4 bits of the value and every byte after it carries 7, so a full
// 64-bit value takes ceil((64-4)/7)+1 bytes. A destination buffer of this size
// is never too small.
const MaxLen = 10
