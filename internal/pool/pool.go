// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package pool

import "sync"

// Pool is a [sync.Pool] of values of one type.
type Pool[T any] struct {
	pool sync.Pool
}

// New returns a pool that calls create when it has no value left.
func New[T any](create func() *T) *Pool[T] {
	return &Pool[T]{pool: sync.Pool{New: func() any { return create() }}}
}

// Get returns a value that was put back, or a new one.
func (p *Pool[T]) Get() *T {
	return p.pool.Get().(*T)
}

// Put gives v back. It must not be used afterwards.
func (p *Pool[T]) Put(v *T) {
	p.pool.Put(v)
}
