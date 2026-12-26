// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package request

import "github.com/go-spop/spop/internal/pool"

var requestPool = pool.New(newRequest)
