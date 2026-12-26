// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package message

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecode(t *testing.T) {
	have := []byte{
		0x03, 'F', 'o', 'o', 0x02, 0x03, 'B', 'a', 'r', 0x09, 0x03, 0x10, 0x20, 0x30, 0x04, 'V', 'a', 'l', 's', 0x08, 0x03, 'B', 'a', 'z',
		0x02, 'U', 'I', 0x01, 0x03, 'F', 'e', 'e', 0x02, 0x0A,
	}

	actual := NewMessages()

	require.NoError(t, actual.UnmarshalBinary(have))
	require.Equal(t, 2, actual.Len())

	m, err := actual.GetByIndex(0)
	require.NoError(t, err)
	assert.Equal(t, "Foo", m.Name)

	v, ok := m.KV.Get("Bar")
	assert.True(t, ok)
	assert.Equal(t, []byte{0x10, 0x20, 0x30}, v)

	v, ok = m.KV.Get("Vals")
	assert.True(t, ok)
	assert.Equal(t, "Baz", v)

	m, err = actual.GetByIndex(1)
	require.NoError(t, err)
	assert.Equal(t, "UI", m.Name)

	v, ok = m.KV.Get("Fee")
	assert.True(t, ok)
	assert.Equal(t, int32(10), v)
}
