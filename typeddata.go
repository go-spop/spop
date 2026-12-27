// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bytes"
	"fmt"
	"math"
	"net/netip"

	"github.com/go-spop/spop/internal/varint"
)

// appendTypedData appends v to buf as a TYPED-DATA.
func appendTypedData(buf []byte, v Value) []byte {
	switch v.kind {
	case KindBool:
		// Section 3.1: the value is the first bit of the FLAGS.
		if v.num != 0 {
			return append(buf, byte(KindBool)|flagTrue)
		}

		return append(buf, byte(KindBool))
	case KindInt32, KindUint32, KindInt64, KindUint64:
		// A negative value is sign-extended to 64 bits, which is what a varint
		// carries.
		return varint.AppendUvarint(append(buf, byte(v.kind)), v.num)
	case KindIPv4:
		addr := v.addr.As4()

		return append(append(buf, byte(KindIPv4)), addr[:]...)
	case KindIPv6:
		addr := v.addr.As16()

		return append(append(buf, byte(KindIPv6)), addr[:]...)
	case KindString:
		buf = varint.AppendUvarint(append(buf, byte(KindString)), uint64(len(v.text)))

		return append(buf, v.text...)
	case KindBinary:
		buf = varint.AppendUvarint(append(buf, byte(KindBinary)), uint64(len(v.data)))

		return append(buf, v.data...)
	default:
		return append(buf, byte(KindNull))
	}
}

// decodeTypedData returns the TYPED-DATA at the start of buf and the number of bytes it
// took. Nothing of buf is kept.
func decodeTypedData(buf []byte) (v Value, n int, err error) {
	if len(buf) == 0 {
		return Value{}, 0, ErrEmptyBuffer
	}

	kind := Kind(buf[0] & typeMask)

	switch kind {
	case KindNull:
		return Value{}, 1, nil
	case KindBool:
		return ValueOf(buf[0]&flagTrue != 0), 1, nil
	case KindInt32, KindUint32, KindInt64, KindUint64:
		v, n, err = decodeInteger(kind, buf[1:])
	case KindIPv4:
		v, n, err = decodeAddr(buf[1:], ipv4Len)
	case KindIPv6:
		v, n, err = decodeAddr(buf[1:], ipv6Len)
	case KindString, KindBinary:
		v, n, err = decodeBytes(kind, buf[1:])
	default:
		return Value{}, 1, fmt.Errorf("type %d not supported for decode from TypedData", kind)
	}

	return v, n + 1, err
}

func decodeInteger(kind Kind, buf []byte) (Value, int, error) {
	i, n := varint.Uvarint(buf)
	if n < 0 {
		return Value{}, 0, ErrTruncatedVarint
	}

	switch kind {
	// A negative one is sent as its 64 bits by HAProxy, and as its 32 bits by
	// others, which is the same number. Anything else that needs more than 32 bits
	// is no INT32, and to cut it would give the handler another number.
	case KindInt32:
		if signed := int64(i); i > math.MaxUint32 && (signed >= 0 || signed < math.MinInt32) { //nolint:gosec
			return Value{}, 0, fmt.Errorf("%w: %d as INT32", ErrIntegerRange, i)
		}

		return ValueOf(int32(i)), n, nil //nolint:gosec
	case KindUint32:
		if i > math.MaxUint32 {
			return Value{}, 0, fmt.Errorf("%w: %d as UINT32", ErrIntegerRange, i)
		}

		return ValueOf(uint32(i)), n, nil
	case KindInt64:
		return ValueOf(int64(i)), n, nil //nolint:gosec
	default:
		return ValueOf(i), n, nil
	}
}

func decodeAddr(buf []byte, size int) (Value, int, error) {
	if len(buf) < size {
		return Value{}, 0, ErrDecodingBufferTooSmall
	}

	addr, _ := netip.AddrFromSlice(buf[:size])

	return addrValue(addr), size, nil
}

func decodeBytes(kind Kind, buf []byte) (Value, int, error) {
	size, n := varint.Uvarint(buf)
	if n < 0 {
		return Value{}, 0, ErrTruncatedVarint
	}

	buf = buf[n:]

	if uint64(len(buf)) < size {
		return Value{}, n, ErrDecodingBufferTooSmall
	}

	buf = buf[:size]

	if kind == KindString {
		return ValueOf(string(buf)), n + len(buf), nil
	}

	return ValueOf(bytes.Clone(buf)), n + len(buf), nil
}
