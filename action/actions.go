// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package action

// Actions is the LIST-OF-ACTIONS of section 3.4.
type Actions []Action

// SetVar adds an action that sets the variable name to value.
func (actions *Actions) SetVar(scope Scope, name string, value any) {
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
