// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package typeddata

// The types of section 3.1.
const (
	// TypeNull is an absent value.
	TypeNull byte = 0

	// TypeBoolean is a bool, whose value is in the flags.
	TypeBoolean byte = 1

	// TypeInt32 is an int32.
	TypeInt32 byte = 2

	// TypeUInt32 is a uint32.
	TypeUInt32 byte = 3

	// TypeInt64 is an int64.
	TypeInt64 byte = 4

	// TypeUInt64 is a uint64.
	TypeUInt64 byte = 5

	// TypeIPv4 is an IPv4 address.
	TypeIPv4 byte = 6

	// TypeIPv6 is an IPv6 address.
	TypeIPv6 byte = 7

	// TypeString is a string.
	TypeString byte = 8

	// TypeBinary is a []byte.
	TypeBinary byte = 9
)

const (
	// typeMask is the half of the first byte that has the type. Section 3.1 writes
	// it first, and it is the lower one on the wire.
	typeMask byte = 0x0F

	// flagTrue is the first bit of the FLAGS, which has the value of a boolean.
	flagTrue byte = 0x10
)
