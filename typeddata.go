// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bytes"
	"fmt"
	"net"

	"github.com/go-spop/spop/internal/varint"
)

// encodeTypedData appends data to buf as a TYPED-DATA, and returns the buffer and the
// number of bytes appended.
//
// It takes nil, bool, int32, uint32, int, int64, uint, uint64, string, []byte
// and [net.IP].
func encodeTypedData(data any, buf []byte) ([]byte, int, error) {
	size := len(buf)

	switch v := data.(type) {
	case nil:
		buf = append(buf, typeNull)
	case bool:
		// Section 3.1: the value is the first bit of the FLAGS.
		if v {
			buf = append(buf, typeBoolean|flagTrue)
		} else {
			buf = append(buf, typeBoolean)
		}
	case int32:
		// A negative value is sign-extended to 64 bits, which is what a varint
		// carries.
		buf = appendVarint(append(buf, typeInt32), uint64(v)) //nolint:gosec
	case uint32:
		buf = appendVarint(append(buf, typeUInt32), uint64(v))
	case int:
		buf = appendVarint(append(buf, typeInt64), uint64(v)) //nolint:gosec
	case int64:
		buf = appendVarint(append(buf, typeInt64), uint64(v)) //nolint:gosec
	case uint:
		buf = appendVarint(append(buf, typeUInt64), uint64(v))
	case uint64:
		buf = appendVarint(append(buf, typeUInt64), v)
	case string:
		buf = appendVarint(append(buf, typeString), uint64(len(v)))
		buf = append(buf, v...)
	case []byte:
		buf = appendVarint(append(buf, typeBinary), uint64(len(v)))
		buf = append(buf, v...)
	case net.IP:
		var err error

		if buf, err = appendIP(buf, v); err != nil {
			return nil, 0, err
		}
	default:
		return nil, 0, fmt.Errorf("type not supported for encode to TypedData: %T", data)
	}

	return buf, len(buf) - size, nil
}

// appendVarint appends n to buf.
func appendVarint(buf []byte, n uint64) []byte {
	var b [varint.MaxLen]byte

	return append(buf, b[:varint.PutUvarint(b[:], n)]...)
}

// appendIP appends ip to buf with its type.
//
// Which type an address takes is decided by the address, not by the width of
// the [net.IP] holding it: [net.ParseIP] keeps an IPv4 address in the 16-byte
// v4-in-v6 form, and section 3.1's IN_ADDR is 4 bytes. To4 returns nil for
// anything that is not an IPv4 address, which is what separates the two cases.
func appendIP(buf []byte, ip net.IP) ([]byte, error) {
	if v4 := ip.To4(); v4 != nil {
		return append(append(buf, typeIPv4), v4...), nil
	}

	// To16 accepts the 4-byte form too, so the IPv4 case above has to come
	// first. What reaches here is a genuine IPv6 address or a net.IP of a length
	// section 3.1 has no type for, including the nil one.
	v6 := ip.To16()
	if v6 == nil {
		return nil, fmt.Errorf("%w: %d bytes", ErrInvalidIP, len(ip))
	}

	return append(append(buf, typeIPv6), v6...), nil
}

// decodeTypedData returns the TYPED-DATA at the start of buf and the number of bytes it
// took.
func decodeTypedData(buf []byte) (data any, n int, err error) {
	if len(buf) == 0 {
		return nil, 0, ErrEmptyBuffer
	}

	t := buf[0] & typeMask

	switch t {
	case typeNull:
		return nil, 1, nil
	case typeBoolean:
		return buf[0]&flagTrue != 0, 1, nil
	case typeInt32, typeUInt32, typeInt64, typeUInt64:
		data, n, err = decodeInteger(t, buf[1:])
	case typeIPv4:
		data, n, err = decodeIP(buf[1:], net.IPv4len)
	case typeIPv6:
		data, n, err = decodeIP(buf[1:], net.IPv6len)
	case typeString, typeBinary:
		data, n, err = decodeBytes(t, buf[1:])
	default:
		return nil, 1, fmt.Errorf("type %d not supported for decode from TypedData", t)
	}

	return data, n + 1, err
}

func decodeInteger(t byte, buf []byte) (any, int, error) {
	i, n := varint.Uvarint(buf)
	if n < 0 {
		return nil, 0, ErrTruncatedVarint
	}

	// The type names the width the peer meant, so what does not fit is cut to it.
	switch t {
	case typeInt32:
		return int32(i), n, nil //nolint:gosec
	case typeUInt32:
		return uint32(i), n, nil //nolint:gosec
	case typeInt64:
		return int64(i), n, nil //nolint:gosec
	default:
		return i, n, nil
	}
}

func decodeIP(buf []byte, size int) (any, int, error) {
	if len(buf) < size {
		return nil, 0, ErrDecodingBufferTooSmall
	}

	return net.IP(bytes.Clone(buf[:size])), size, nil
}

func decodeBytes(t byte, buf []byte) (any, int, error) {
	size, n := varint.Uvarint(buf)
	if n < 0 {
		return nil, 0, ErrTruncatedVarint
	}

	buf = buf[n:]

	if uint64(len(buf)) < size {
		return nil, n, ErrDecodingBufferTooSmall
	}

	buf = buf[:size]

	if t == typeString {
		return string(buf), n + len(buf), nil
	}

	return bytes.Clone(buf), n + len(buf), nil
}
