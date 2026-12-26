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

	dst = appendHeader(dst, f.Type, f.Flags, f.StreamID, f.FrameID)
	dst = append(dst, f.Payload...)

	f.Len = SetLength(dst[start:])

	return dst, nil
}

// AppendHeader appends what a frame of that type has before its payload, with the FIN
// flag that all frames must have. The payload is for the caller to append, and
// SetLength then completes the frame.
func AppendHeader(dst []byte, frameType Type, streamID, frameID uint64) []byte {
	return appendHeader(dst, frameType, flagFin, streamID, frameID)
}

func appendHeader(dst []byte, frameType Type, flags uint32, streamID, frameID uint64) []byte {
	// The FRAME-LENGTH is only known once the rest is there, which SetLength is for.
	dst = append(dst, 0, 0, 0, 0)
	dst = append(dst, byte(frameType))
	dst = binary.BigEndian.AppendUint32(dst, flags)
	dst = varint.AppendUvarint(dst, streamID)

	return varint.AppendUvarint(dst, frameID)
}

// Length returns the FRAME-LENGTH that a frame which starts with AppendHeader has so
// far. It counts everything after itself, which is what Read stores as Len too.
func Length(frame []byte) uint32 {
	return uint32(len(frame) - frameLengthPrefix) //nolint:gosec
}

// SetLength sets the FRAME-LENGTH of a frame that starts with AppendHeader and ends
// with its payload, and returns it.
func SetLength(frame []byte) uint32 {
	length := Length(frame)

	binary.BigEndian.PutUint32(frame, length)

	return length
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
