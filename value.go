// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bytes"
	"encoding/hex"
	"math"
	"net/netip"
	"strconv"
)

// Kind is the TYPE of a TYPED-DATA (section 3.1).
type Kind byte

// The types of section 3.1, with the ID that each has in a frame.
const (
	// KindNull is NULL: an argument that HAProxy had nothing to put in.
	KindNull Kind = 0

	// KindBool is BOOL.
	KindBool Kind = 1

	// KindInt32 is INT32.
	KindInt32 Kind = 2

	// KindUint32 is UINT32.
	KindUint32 Kind = 3

	// KindInt64 is INT64.
	KindInt64 Kind = 4

	// KindUint64 is UINT64.
	KindUint64 Kind = 5

	// KindIPv4 is IPV4.
	KindIPv4 Kind = 6

	// KindIPv6 is IPV6.
	KindIPv6 Kind = 7

	// KindString is STRING.
	KindString Kind = 8

	// KindBinary is BINARY.
	KindBinary Kind = 9
)

// String returns the name that section 3.1 gives the type.
func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}

	return "TYPE(" + strconv.Itoa(int(k)) + ")"
}

// Decoded is the Go types that a value can be read as.
type Decoded interface {
	bool | int | int32 | int64 | uint | uint32 | uint64 | string | []byte | netip.Addr
}

// Encodable is the Go types that a Value can be made of, and Value itself.
type Encodable interface {
	Decoded | Value
}

// Value is a TYPED-DATA (section 3.1): the value of an argument of a message, or of a
// variable that an action sets. The zero Value is NULL.
type Value struct {
	kind Kind
	num  uint64
	addr netip.Addr
	text string
	data []byte
}

// ValueOf returns v as a Value. An int is INT64 and an uint is UINT64. A [netip.Addr] is
// IPV4 or IPV6, where an IPv4-mapped IPv6 address is IPV6 and a zone is left out. The
// zero [netip.Addr] is no address, and gives NULL. A []byte is not copied.
func ValueOf[T Encodable](v T) Value {
	switch p := any(&v).(type) {
	case *Value:
		return *p
	case *bool:
		if *p {
			return Value{kind: KindBool, num: 1}
		}

		return Value{kind: KindBool}
	case *int:
		return Value{kind: KindInt64, num: uint64(*p)} //nolint:gosec
	case *int32:
		return Value{kind: KindInt32, num: uint64(*p)} //nolint:gosec
	case *int64:
		return Value{kind: KindInt64, num: uint64(*p)} //nolint:gosec
	case *uint:
		return Value{kind: KindUint64, num: uint64(*p)}
	case *uint32:
		return Value{kind: KindUint32, num: uint64(*p)}
	case *uint64:
		return Value{kind: KindUint64, num: *p}
	case *string:
		return Value{kind: KindString, text: *p}
	case *[]byte:
		return Value{kind: KindBinary, data: *p}
	case *netip.Addr:
		return addrValue(*p)
	}

	return Value{}
}

func addrValue(addr netip.Addr) Value {
	switch {
	case addr.Is4():
		return Value{kind: KindIPv4, addr: addr}
	case addr.Is6():
		return Value{kind: KindIPv6, addr: addr.WithZone("")}
	default:
		return Value{}
	}
}

// Kind returns the type of the value.
func (v Value) Kind() Kind {
	return v.kind
}

// IsNull reports whether the value is NULL.
func (v Value) IsNull() bool {
	return v.kind == KindNull
}

// Bool returns the value of a BOOL, and whether it is one.
func (v Value) Bool() (value, ok bool) {
	return v.num != 0, v.kind == KindBool
}

// Int returns the value of an integer of any of the four types, and whether it is one
// that an int64 can hold.
func (v Value) Int() (int64, bool) {
	switch v.kind {
	case KindInt32, KindInt64, KindUint32:
		return int64(v.num), true //nolint:gosec
	case KindUint64:
		return int64(v.num), v.num <= math.MaxInt64 //nolint:gosec
	default:
		return 0, false
	}
}

// Uint returns the value of an integer of any of the four types, and whether it is one
// that an uint64 can hold, so not a negative one.
func (v Value) Uint() (uint64, bool) {
	switch v.kind {
	case KindUint32, KindUint64:
		return v.num, true
	case KindInt32, KindInt64:
		return v.num, int64(v.num) >= 0 //nolint:gosec
	default:
		return 0, false
	}
}

// Addr returns the address of an IPV4 or IPV6, and whether it is one.
func (v Value) Addr() (netip.Addr, bool) {
	return v.addr, v.kind == KindIPv4 || v.kind == KindIPv6
}

// Text returns the value of a STRING, and whether it is one.
func (v Value) Text() (string, bool) {
	return v.text, v.kind == KindString
}

// Binary returns the bytes of a BINARY, and whether it is one. They are not a copy.
func (v Value) Binary() ([]byte, bool) {
	return v.data, v.kind == KindBinary
}

// Any returns the value as the Go type of its Kind: nil, bool, int32, uint32, int64,
// uint64, [netip.Addr], string or []byte.
func (v Value) Any() any {
	switch v.kind {
	case KindBool:
		return v.num != 0
	case KindInt32:
		return int32(v.num) //nolint:gosec
	case KindUint32:
		return uint32(v.num) //nolint:gosec
	case KindInt64:
		return int64(v.num) //nolint:gosec
	case KindUint64:
		return v.num
	case KindIPv4, KindIPv6:
		return v.addr
	case KindString:
		return v.text
	case KindBinary:
		return v.data
	default:
		return nil
	}
}

// Equal reports whether other has the same type and the same value.
func (v Value) Equal(other Value) bool {
	return v.kind == other.kind && v.num == other.num && v.addr == other.addr && v.text == other.text && bytes.Equal(v.data, other.data)
}

// String returns the value as text, for a log or a message: a BINARY is in hexadecimal
// and a NULL is "null".
func (v Value) String() string {
	switch v.kind {
	case KindBool:
		return strconv.FormatBool(v.num != 0)
	case KindInt32, KindInt64:
		return strconv.FormatInt(int64(v.num), 10) //nolint:gosec
	case KindUint32, KindUint64:
		return strconv.FormatUint(v.num, 10)
	case KindIPv4, KindIPv6:
		return v.addr.String()
	case KindString:
		return v.text
	case KindBinary:
		return hex.EncodeToString(v.data)
	default:
		return "null"
	}
}

// valueAs returns v as a T, and whether it is one. An integer of any type is one if T
// can hold it.
func valueAs[T Decoded](v Value) (out T, ok bool) {
	switch p := any(&out).(type) {
	case *bool:
		*p, ok = v.Bool()
	case *int:
		ok = signed(v, p, math.MinInt, math.MaxInt)
	case *int32:
		ok = signed(v, p, math.MinInt32, math.MaxInt32)
	case *int64:
		*p, ok = v.Int()
	case *uint:
		ok = unsigned(v, p, math.MaxUint)
	case *uint32:
		ok = unsigned(v, p, math.MaxUint32)
	case *uint64:
		*p, ok = v.Uint()
	case *string:
		*p, ok = v.Text()
	case *[]byte:
		*p, ok = v.Binary()
	case *netip.Addr:
		*p, ok = v.Addr()
	}

	return out, ok
}

func signed[T int | int32](v Value, out *T, lowest, highest int64) bool {
	i, ok := v.Int()
	if !ok || i < lowest || i > highest {
		return false
	}

	*out = T(i)

	return true
}

func unsigned[T uint | uint32](v Value, out *T, highest uint64) bool {
	u, ok := v.Uint()
	if !ok || u > highest {
		return false
	}

	*out = T(u)

	return true
}

// describe returns the type of v for an error, with the value of an integer, as
// whether it is a T can depend on that.
func describe(v Value) string {
	switch v.kind {
	case KindInt32, KindUint32, KindInt64, KindUint64:
		return v.kind.String() + " " + v.String()
	default:
		return v.kind.String()
	}
}
