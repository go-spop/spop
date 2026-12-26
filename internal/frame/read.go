// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"encoding/binary"
	"fmt"
	"io"
	"slices"

	"github.com/go-spop/spop/internal/varint"
)

// Read reads a frame of any type this package understands, bounded by
// MaxFrameSize. Once a maximum has been negotiated with the peer, or the
// direction the frame must have come from is known, use ReadLimit.
func (f *Frame) Read(src io.Reader) error {
	return f.ReadLimit(src, MaxFrameSize, FromEither)
}

// ReadLimit reads a frame, rejecting any whose declared length is above
// limit. Section 3.2: "Frames cannot exceed a maximum size negotiated between
// HAProxy and agents during the HELLO handshake." MaxFrameSize still applies as
// an absolute ceiling, so a limit above it is capped rather than trusted.
//
// from is the side that the frame must come from, which is checked against the
// header before any body is allocated.
//
// The payload is not decoded. It is in a buffer of the frame, which the next read
// into the same frame uses again.
func (f *Frame) ReadLimit(src io.Reader, limit uint32, from Direction) error {
	limit = min(limit, MaxFrameSize)

	var header [frameLengthPrefix + 1]byte

	if _, err := io.ReadFull(src, header[:]); err != nil {
		if err == io.EOF {
			return err
		}

		return fmt.Errorf("error read frame size, %w", err)
	}

	f.Len = binary.BigEndian.Uint32(header[:frameLengthPrefix])
	f.Type = Type(header[frameLengthPrefix])
	f.Payload = nil

	// Drop packet that doesn't have defined frame type early, before allocating any buffers
	// that way spurious connections (say someone calling curl on port) won't cause it to
	// allocate gigabytes of RAM.
	if !f.Type.known() {
		return fmt.Errorf("%w: unexpected frame type %d", ErrInvalid, f.Type)
	}

	// Same reason, one step further: a type this reader will not act on costs
	// nothing beyond the header it has already read.
	if !from.sends(f.Type) {
		return fmt.Errorf("%w: unexpected frame type %d from this peer", ErrInvalid, f.Type)
	}

	if f.Len < minFrameLen {
		return fmt.Errorf("%w: length %d", ErrInvalid, f.Len)
	}

	if f.Len > limit {
		return fmt.Errorf("%w: %d exceeds the %d byte maximum", ErrFrameTooBig, f.Len, limit)
	}

	size := int(f.Len - 1)
	f.buf = slices.Grow(f.buf[:0], size)[:size]

	if _, err := io.ReadFull(src, f.buf); err != nil {
		return fmt.Errorf("error read frame, %w", err)
	}

	flags := binary.BigEndian.Uint32(f.buf[0:4])
	buf := f.buf[4:]

	// Refused before the payload is handed out: a fragment can end between two
	// messages, and would then pass for a NOTIFY that has all of them.
	if flags&flagFin == 0 {
		return ErrFragmented
	}

	var n int

	f.StreamID, n = varint.Uvarint(buf)
	if n < 0 {
		return fmt.Errorf("%w: truncated STREAM-ID varint", ErrInvalid)
	}

	buf = buf[n:]

	f.FrameID, n = varint.Uvarint(buf)
	if n < 0 {
		return fmt.Errorf("%w: truncated FRAME-ID varint", ErrInvalid)
	}

	f.Payload = buf[n:]

	return nil
}
