// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frametest

import (
	"fmt"
	"net/netip"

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

// SetActions makes actions the payload of an ACK. It panics if one can't be encoded.
func SetActions(f *frame.Frame, actions spop.Actions) {
	payload, err := actions.AppendBinary(nil)
	if err != nil {
		panic(err)
	}

	f.Payload = payload
}

// Actions returns the LIST-OF-ACTIONS that is the payload of an ACK.
func Actions(f *frame.Frame) (spop.Actions, error) {
	var actions spop.Actions

	return actions, actions.UnmarshalBinary(f.Payload)
}

// SetMessages makes messages the payload of a NOTIFY. It panics if one can't be
// encoded.
func SetMessages(f *frame.Frame, messages *spop.Messages) {
	payload, err := messages.AppendBinary(nil)
	if err != nil {
		panic(err)
	}

	f.Payload = payload
}

// Messages returns the LIST-OF-MESSAGES that is the payload of a NOTIFY. They are for
// the caller to release with Reset.
func Messages(f *frame.Frame) (*spop.Messages, error) {
	messages := spop.NewMessages()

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
