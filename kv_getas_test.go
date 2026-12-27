// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKVGetAs(t *testing.T) {
	t.Run("ShouldReturnBoolean", func(t *testing.T) { assertGetAs(t, true) })
	t.Run("ShouldReturnInt32", func(t *testing.T) { assertGetAs(t, int32(-1)) })
	t.Run("ShouldReturnUInt32", func(t *testing.T) { assertGetAs(t, uint32(1)) })
	t.Run("ShouldReturnInt64", func(t *testing.T) { assertGetAs(t, int64(-1)) })
	t.Run("ShouldReturnUInt64", func(t *testing.T) { assertGetAs(t, uint64(1)) })
	t.Run("ShouldReturnString", func(t *testing.T) { assertGetAs(t, "/path") })
	t.Run("ShouldReturnBinary", func(t *testing.T) { assertGetAs(t, []byte{1, 2}) })
	t.Run("ShouldReturnIPv4", func(t *testing.T) { assertGetAs(t, netip.MustParseAddr("192.0.2.1")) })
	t.Run("ShouldReturnIPv6", func(t *testing.T) { assertGetAs(t, netip.MustParseAddr("2001:db8::1")) })
}

func TestKVGetAsErrors(t *testing.T) {
	testCases := []struct {
		name     string
		have     []kvEntry
		expected error
		message  string
	}{
		{"ShouldErrWithoutItem", nil, ErrNotFound, `item not found: "path"`},
		{"ShouldErrWithOtherName", []kvEntry{{"Path", ValueOf("/")}}, ErrNotFound, `item not found: "path"`},
		{"ShouldErrWithNull", []kvEntry{{"path", Value{}}}, ErrType, `item has another type: "path" is NULL, not string`},
		{"ShouldErrWithBinary", []kvEntry{{"path", ValueOf([]byte("/"))}}, ErrType, `item has another type: "path" is BINARY, not string`},
		{"ShouldErrWhenOnlySecondHasType", []kvEntry{{"path", ValueOf(true)}, {"path", ValueOf("/")}}, ErrType, `item has another type: "path" is BOOL, not string`},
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

func TestKVGetAsInteger(t *testing.T) {
	testCases := []struct {
		name     string
		have     Value
		expected uint32
		err      string
	}{
		{"ShouldReturnUint32", ValueOf(uint32(5)), 5, ""},
		{"ShouldReturnInt32ThatFits", ValueOf(int32(5)), 5, ""},
		{"ShouldReturnInt64ThatFits", ValueOf(int64(5)), 5, ""},
		{"ShouldReturnUint64ThatFits", ValueOf(uint64(5)), 5, ""},
		{"ShouldErrWithNegative", ValueOf(int64(-1)), 0, `item has another type: "n" is INT64 -1, not uint32`},
		{"ShouldErrWithTooLarge", ValueOf(uint64(4294967296)), 0, `item has another type: "n" is UINT64 4294967296, not uint32`},
		{"ShouldErrWithString", ValueOf("5"), 0, `item has another type: "n" is STRING, not uint32`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			kv := NewKV()
			kv.Add("n", tc.have)

			actual, err := kv.GetAs[uint32]("n")

			assert.Equal(t, tc.expected, actual)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrType)
				require.EqualError(t, err, tc.err)
			}
		})
	}
}

func assertGetAs[T Decoded](t *testing.T, expected T) {
	t.Helper()

	have := NewKV()
	have.Add("other", Value{})
	have.Add("item", expected)

	data, err := have.AppendBinary(nil)
	require.NoError(t, err)

	kv := NewKV()
	require.NoError(t, kv.UnmarshalBinary(data))

	actual, err := kv.GetAs[T]("item")
	require.NoError(t, err)
	assert.Equal(t, expected, actual)
}
