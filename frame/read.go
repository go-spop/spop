// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/payload/kv"
	"github.com/go-spop/spop/typeddata"
	"github.com/go-spop/spop/varint"
)

// Read decodes a frame of any type this package understands, bounded by
// MaxFrameSize. Once a maximum has been negotiated with the peer, or the
// direction the frame must have come from is known, use ReadLimit.
func (f *Frame) Read(src io.Reader) error {
	return f.ReadLimit(src, MaxFrameSize, nil)
}

// ReadLimit decodes a frame, rejecting any whose declared length is above
// limit. Section 3.2: "Frames cannot exceed a maximum size negotiated between
// HAProxy and agents during the HELLO handshake." MaxFrameSize still applies as
// an absolute ceiling, so a limit above it is capped rather than trusted.
//
// accept bounds the FRAME-TYPEs this read will take, and is checked against the
// header before any body is allocated or decoded; FromHAProxy and FromAgent are
// the two sets worth passing. A nil accept takes every type this package can
// decode, which is what Read does.
func (f *Frame) ReadLimit(src io.Reader, limit uint32, accept []Type) error {
	limit = min(limit, MaxFrameSize)

	if _, err := io.ReadFull(src, f.tmp[:]); err != nil {
		if err == io.EOF {
			return err
		}

		return fmt.Errorf("error read frame size, %w", err)
	}

	f.Len = binary.BigEndian.Uint32(f.tmp[0:4])
	f.Type = Type(f.tmp[4])

	// Drop packet that doesn't have defined frame type early, before allocating any buffers
	// that way spurious connections (say someone calling curl on port) won't cause it to
	// allocate gigabytes of RAM.
	switch f.Type {
	case TypeHAProxyHello, TypeHAProxyDisconnect, TypeNotify, TypeAgentHello, TypeAgentDisconnect, TypeAgentAck:
	default:
		return fmt.Errorf("unexpected frame type %d", f.Type)
	}

	// Same reason, one step further: a type this reader will not act on costs
	// nothing beyond the header it has already read.
	if !acceptsType(accept, f.Type) {
		return fmt.Errorf("unexpected frame type %d from this peer", f.Type)
	}

	if f.Len < minFrameLen {
		return fmt.Errorf("invalid frame length %d", f.Len)
	}

	if f.Len > limit {
		return fmt.Errorf("%w: %d exceeds the %d byte maximum", ErrFrameTooBig, f.Len, limit)
	}

	buf := make([]byte, f.Len-1)

	if _, err := io.ReadFull(src, buf); err != nil {
		return fmt.Errorf("error read frame, %w", err)
	}

	f.Flags = binary.BigEndian.Uint32(buf[0:4])
	buf = buf[4:]

	// Refused before the payload is decoded: a fragment can end between two
	// messages, and would then pass for a NOTIFY that has all of them.
	if !f.IsFin() {
		return ErrFragmented
	}

	var n int

	f.StreamID, n = varint.Uvarint(buf)
	if n < 0 {
		return fmt.Errorf("truncated STREAM-ID varint")
	}

	buf = buf[n:]

	f.FrameID, n = varint.Uvarint(buf)
	if n < 0 {
		return fmt.Errorf("truncated FRAME-ID varint")
	}

	buf = buf[n:]

	return f.decodePayload(buf)
}

// decodePayload decodes the FRAME-PAYLOAD according to the type of the frame.
func (f *Frame) decodePayload(buf []byte) (err error) {
	switch f.Type {
	case TypeHAProxyHello, TypeHAProxyDisconnect:
		if err = f.KV.Unmarshal(buf); err != nil {
			return err
		}

		return f.decodeHello()

	// Read decodes both directions: an agent only ever receives the HAProxy
	// frames above, but the client in this module reads the replies, and a
	// reader that rejected them would leave its caller no way to tell a
	// well-formed reply from a broken one.
	case TypeAgentHello, TypeAgentDisconnect:
		return f.KV.Unmarshal(buf)

	case TypeNotify:
		return f.Messages.Decode(buf)

	case TypeAgentAck:
		f.Actions, err = action.Unmarshal(buf)

		return err

	default:
		return fmt.Errorf("unexpected frame type %d", f.Type)
	}
}

// decodeHello takes the items of section 3.2.4 that have a field of their own.
//
// Each KV-VALUE carries its own TYPED-DATA type nibble, so the type of a
// received item is chosen by the peer. Assert rather than trust: a mistyped item
// is malformed input, not a value to convert.
func (f *Frame) decodeHello() (err error) {
	if f.Healthcheck, err = optional[bool](f.KV, "healthcheck"); err != nil {
		return err
	}

	if f.MaxFrameSize, err = optional[uint32](f.KV, "max-frame-size"); err != nil {
		return err
	}

	f.EngineID, err = optional[string](f.KV, "engine-id")

	return err
}

// optional returns the item called key, or the zero value if there is none.
func optional[T typeddata.Decoded](list *kv.KV, key string) (T, error) {
	value, err := list.GetAs[T](key)
	if errors.Is(err, kv.ErrNotFound) {
		return value, nil
	}

	return value, err
}

// acceptsType reports whether t is in accept. A nil accept is "no restriction"
// rather than "nothing": the sets are a caller's declaration of what it can act
// on, and a caller that declares nothing has not asked to be restricted.
func acceptsType(accept []Type, t Type) bool {
	if accept == nil {
		return true
	}

	return slices.Contains(accept, t)
}
