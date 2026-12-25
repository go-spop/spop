// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package action_test

import (
	"runtime"
	"testing"

	"github.com/go-spop/spop/action"
)

func BenchmarkActionsPool(b *testing.B) {
	const str = "foo"

	as := make(action.Actions, 0)

	for i := 0; i < b.N; i++ {
		for j := 0; j < 200; j++ {
			as.SetVar(action.ScopeSession, str, nil)
		}

		as.Reset()

		if i%150 == 0 {
			runtime.GC()
		}
	}
}
