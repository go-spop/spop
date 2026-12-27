// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frametest

import (
	"cmp"
	"fmt"
	"net/netip"
	"slices"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frame"
)

// Add appends an item to the KV-LIST that is the payload of a HELLO or a DISCONNECT.
// The value is what Value takes.
func Add(f *frame.Frame, name string, value any) {
	item := spop.NewKV()
	item.Add(name, Value(value))

	payload, err := item.AppendBinary(f.Payload)
	if err != nil {
		panic(err)
	}

	f.Payload = payload
}

// List returns the KV-LIST that is the payload of a HELLO or a DISCONNECT.
func List(f *frame.Frame) (*spop.KV, error) {
	list := spop.NewKV()

	return list, list.UnmarshalBinary(f.Payload)
}

// AddActions adds actions to list. One that sets a variable has its value, and any
// other unsets it.
func AddActions(list *spop.Actions, actions ...spop.Action) {
	for _, action := range actions {
		if action.Type == spop.ActionSetVar {
			list.SetVar(action.Scope, action.Name, action.Value)
		} else {
			list.UnsetVar(action.Scope, action.Name)
		}
	}
}

// SetActions makes actions the payload of an ACK. It panics if one can't be encoded.
func SetActions(f *frame.Frame, actions ...spop.Action) {
	var list spop.Actions

	AddActions(&list, actions...)

	payload, err := list.AppendBinary(nil)
	if err = cmp.Or(err, list.Err()); err != nil {
		panic(err)
	}

	f.Payload = payload
}

// Actions returns the LIST-OF-ACTIONS that is the payload of an ACK.
func Actions(f *frame.Frame) ([]spop.Action, error) {
	var actions spop.Actions

	if err := actions.UnmarshalBinary(f.Payload); err != nil {
		return nil, err
	}

	return slices.Collect(actions.All()), nil
}

// SetMessages makes messages the payload of a NOTIFY. It panics if one can't be
// encoded.
func SetMessages(f *frame.Frame, messages spop.Messages) {
	payload, err := messages.AppendBinary(nil)
	if err != nil {
		panic(err)
	}

	f.Payload = payload
}

// Messages returns the LIST-OF-MESSAGES that is the payload of a NOTIFY.
func Messages(f *frame.Frame) (spop.Messages, error) {
	var messages spop.Messages

	return messages, messages.UnmarshalBinary(f.Payload)
}

// Value returns v as a spop.Value, for a test that has values of several types in one
// table. Nil is NULL. It panics if v has a type that spop.ValueOf doesn't take.
func Value(v any) spop.Value {
	switch v := v.(type) {
	case nil:
		return spop.Value{}
	case spop.Value:
		return v
	case bool:
		return spop.ValueOf(v)
	case int:
		return spop.ValueOf(v)
	case int32:
		return spop.ValueOf(v)
	case int64:
		return spop.ValueOf(v)
	case uint:
		return spop.ValueOf(v)
	case uint32:
		return spop.ValueOf(v)
	case uint64:
		return spop.ValueOf(v)
	case string:
		return spop.ValueOf(v)
	case []byte:
		return spop.ValueOf(v)
	case netip.Addr:
		return spop.ValueOf(v)
	default:
		panic(fmt.Sprintf("%T can't be a value", v))
	}
}
