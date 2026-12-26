// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"encoding"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/payload/kv"
)

func payloadOf(t *testing.T, list encoding.BinaryAppender) []byte {
	t.Helper()

	payload, err := list.AppendBinary(nil)
	require.NoError(t, err)

	return payload
}

func listOf(t *testing.T, f *Frame) *kv.KV {
	t.Helper()

	list := kv.NewKV()
	require.NoError(t, list.UnmarshalBinary(f.Payload))

	return list
}

func items(pairs ...any) *kv.KV {
	list := kv.NewKV()

	for i := 0; i+1 < len(pairs); i += 2 {
		list.Add(pairs[i].(string), pairs[i+1])
	}

	return list
}
