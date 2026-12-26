// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package kv

import "github.com/go-spop/spop/internal/pool"

var kvPool = pool.New(NewKV)
