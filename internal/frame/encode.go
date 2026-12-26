// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/go-spop/spop/internal/varint"
)

// AppendBinary appends the frame to dst, and sets Len. It implements
// [encoding.BinaryAppender].
func (f *Frame) AppendBinary(dst []byte) ([]byte, error) {
	// Section 3.2 on the ABORT bit: "When it is set, the FIN bit must also be
	// set." Checked before anything is appended, so a rejected frame leaves
	// nothing behind.
	if f.IsAbort() && !f.IsFin() {
		return nil, ErrAbortWithoutFin
	}

	if !f.IsFin() {
		return nil, ErrFragmented
	}

	if !f.Type.known() {
		return nil, fmt.Errorf("unexpected frame type %d", f.Type)
	}

	start := len(dst)

	// The FRAME-LENGTH is only known once the rest is there, and is set below.
	dst = append(dst, 0, 0, 0, 0)
	dst = append(dst, byte(f.Type))
	dst = binary.BigEndian.AppendUint32(dst, f.Flags)

	var id [varint.MaxLen]byte

	dst = append(dst, id[:varint.PutUvarint(id[:], f.StreamID)]...)
	dst = append(dst, id[:varint.PutUvarint(id[:], f.FrameID)]...)
	dst = append(dst, f.Payload...)

	// FRAME-LENGTH counts everything after itself, which is the quantity Read
	// stores too, so both operations agree on what Len means.
	f.Len = uint32(len(dst) - start - frameLengthPrefix) //nolint:gosec
	binary.BigEndian.PutUint32(dst[start:], f.Len)

	return dst, nil
}

// Encode writes the frame to dest with a single call of Write, and returns the
// number of bytes dest took. A prefix could otherwise land without the body
// behind it.
func (f *Frame) Encode(dest io.Writer) (n int, err error) {
	buf, err := f.AppendBinary(nil)
	if err != nil {
		return 0, err
	}

	n, err = dest.Write(buf)
	if err == nil && n != len(buf) {
		err = io.ErrShortWrite
	}

	if err != nil {
		// n is what dest actually took, so a caller can tell a frame that never
		// left from one cut short. %w keeps the writer's own error reachable by
		// errors.Is.
		return n, fmt.Errorf("error write frame. writes %d, expect %d, err: %w", n, len(buf), err)
	}

	return n, nil
}
