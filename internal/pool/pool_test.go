// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package pool

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPool(t *testing.T) {
	created := 0

	p := New(func() *int {
		created++

		return new(created)
	})

	first, second := p.Get(), p.Get()

	assert.Equal(t, 1, *first)
	assert.Equal(t, 2, *second)

	p.Put(first)

	assert.NotNil(t, p.Get())
}
