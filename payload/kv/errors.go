// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package kv

import "errors"

// ErrNotFound reports that a list has no item with the name.
var ErrNotFound = errors.New("item not found")

// ErrType reports that an item has a value of another type than was asked for.
var ErrType = errors.New("item has another type")
