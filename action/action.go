// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package action

// Type is the ACTION-TYPE of section 3.4.
type Type byte

// The action types of section 3.4.
const (
	// TypeSetVar sets a variable.
	TypeSetVar Type = 0x01

	// TypeUnsetVar unsets a variable.
	TypeUnsetVar Type = 0x02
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

// Action is one entry of a LIST-OF-ACTIONS. Value is unused by TypeUnsetVar.
type Action struct {
	Type  Type
	Scope Scope
	Name  string
	Value any
}

// NewSetVar returns the action that sets the variable name to value.
func NewSetVar(scope Scope, name string, value any) Action {
	return Action{
		Type:  TypeSetVar,
		Scope: scope,
		Name:  name,
		Value: value,
	}
}

// NewUnsetVar returns the action that unsets the variable name.
func NewUnsetVar(scope Scope, name string) Action {
	return Action{
		Type:  TypeUnsetVar,
		Scope: scope,
		Name:  name,
	}
}
