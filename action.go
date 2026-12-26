// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

// ActionType is the ACTION-TYPE of section 3.4.
type ActionType byte

// The action types of section 3.4.
const (
	// ActionSetVar sets a variable.
	ActionSetVar ActionType = 0x01

	// ActionUnsetVar unsets a variable.
	ActionUnsetVar ActionType = 0x02
)

// Scope is the VAR-SCOPE of section 3.4, which decides how long HAProxy keeps a
// variable.
type Scope byte

// The variable scopes of section 3.4.
const (
	// ScopeProcess is "proc": shared by everything HAProxy processes.
	ScopeProcess Scope = 0x00

	// ScopeSession is "sess": kept for the client connection, which carries more
	// than one request with keep-alive and HTTP/2.
	ScopeSession Scope = 0x01

	// ScopeTransaction is "txn": kept for one request and its response.
	ScopeTransaction Scope = 0x02

	// ScopeRequest is "req": kept while the request is processed.
	ScopeRequest Scope = 0x03

	// ScopeResponse is "res": kept while the response is processed.
	ScopeResponse Scope = 0x04
)

// valid reports whether s is a scope that section 3.4 has.
func (s Scope) valid() bool {
	return s <= ScopeResponse
}

// Action is one entry of a LIST-OF-ACTIONS, as Actions.All has them. Value is unused
// by ActionUnsetVar.
type Action struct {
	Type  ActionType
	Scope Scope
	Name  string
	Value Value
}

// NewSetVar returns the action that sets the variable name to value.
func NewSetVar[T Encodable](scope Scope, name string, value T) Action {
	return Action{
		Type:  ActionSetVar,
		Scope: scope,
		Name:  name,
		Value: ValueOf(value),
	}
}

// NewUnsetVar returns the action that unsets the variable name.
func NewUnsetVar(scope Scope, name string) Action {
	return Action{
		Type:  ActionUnsetVar,
		Scope: scope,
		Name:  name,
	}
}
