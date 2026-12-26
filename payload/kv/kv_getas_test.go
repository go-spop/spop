// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package kv

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/typeddata"
)

func TestKVGetAs(t *testing.T) {
	t.Run("ShouldReturnBoolean", func(t *testing.T) { assertGetAs(t, true) })
	t.Run("ShouldReturnInt32", func(t *testing.T) { assertGetAs(t, int32(-1)) })
	t.Run("ShouldReturnUInt32", func(t *testing.T) { assertGetAs(t, uint32(1)) })
	t.Run("ShouldReturnInt64", func(t *testing.T) { assertGetAs(t, int64(-1)) })
	t.Run("ShouldReturnUInt64", func(t *testing.T) { assertGetAs(t, uint64(1)) })
	t.Run("ShouldReturnString", func(t *testing.T) { assertGetAs(t, "/path") })
	t.Run("ShouldReturnBinary", func(t *testing.T) { assertGetAs(t, []byte{1, 2}) })
	t.Run("ShouldReturnIPv4", func(t *testing.T) { assertGetAs(t, net.IP{192, 0, 2, 1}) })
	t.Run("ShouldReturnIPv6", func(t *testing.T) { assertGetAs(t, net.ParseIP("2001:db8::1")) })
}

func TestKVGetAsErrors(t *testing.T) {
	testCases := []struct {
		name     string
		have     []Item
		expected error
		message  string
	}{
		{"ShouldErrWithoutItem", nil, ErrNotFound, `item not found: "path"`},
		{"ShouldErrWithOtherName", []Item{{"Path", "/"}}, ErrNotFound, `item not found: "path"`},
		{"ShouldErrWithNull", []Item{{"path", nil}}, ErrType, `item has another type: "path" is <nil>, not string`},
		{"ShouldErrWithBinary", []Item{{"path", []byte("/")}}, ErrType, `item has another type: "path" is []uint8, not string`},
		{"ShouldErrWhenOnlySecondHasType", []Item{{"path", true}, {"path", "/"}}, ErrType, `item has another type: "path" is bool, not string`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			kv := &KV{m: tc.have}

			actual, err := kv.GetAs[string]("path")

			require.ErrorIs(t, err, tc.expected)
			require.EqualError(t, err, tc.message)
			assert.Empty(t, actual)
		})
	}
}

func assertGetAs[T typeddata.Decoded](t *testing.T, expected T) {
	t.Helper()

	have := NewKV()
	have.Add("other", nil)
	have.Add("item", expected)

	data, err := have.AppendBinary(nil)
	require.NoError(t, err)

	kv := NewKV()
	require.NoError(t, kv.UnmarshalBinary(data))

	actual, err := kv.GetAs[T]("item")
	require.NoError(t, err)
	assert.Equal(t, expected, actual)
}
