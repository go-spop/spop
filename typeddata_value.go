// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import "net/netip"

// Decoded is the types that Decode returns, other than nil for NULL. An integer
// has the type that the peer sent it as, so int and uint are not among them.
type Decoded interface {
	bool | int32 | uint32 | int64 | uint64 | string | []byte | netip.Addr
}

// Encodable is the types that Encode takes, other than nil for NULL. An int is
// sent as INT64 and an uint as UINT64.
type Encodable interface {
	Decoded | int | uint
}
