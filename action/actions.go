// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package action

import "github.com/go-spop/spop/typeddata"

// Actions is the LIST-OF-ACTIONS of section 3.4.
type Actions []Action

// SetVar adds an action that sets the variable name to value. It takes the types
// that HAProxy can be sent, as an answer with any other one can't be encoded and
// none of it arrives. A value whose type is only known when the program runs can be
// appended with NewSetVar, and is then for the caller to check.
func (actions *Actions) SetVar[T typeddata.Encodable](scope Scope, name string, value T) {
	*actions = append(*actions, NewSetVar(scope, name, value))
}

// UnsetVar adds an action that unsets the variable name.
func (actions *Actions) UnsetVar(scope Scope, name string) {
	*actions = append(*actions, NewUnsetVar(scope, name))
}

// Reset removes all actions.
func (actions *Actions) Reset() {
	*actions = (*actions)[:0]
}
