// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"fmt"
	"net/netip"
	"slices"

	"github.com/go-spop/spop/internal/frame"
)

func addItem(f *frame.Frame, name string, v any) {
	item := NewKV()
	item.Add(name, value(v))

	payload, err := item.AppendBinary(f.Payload)
	if err != nil {
		panic(err)
	}

	f.Payload = payload
}

func actionsOf(f *frame.Frame) ([]Action, error) {
	return decodeActions(f.Payload)
}

func decodeActions(buf []byte) ([]Action, error) {
	var actions Actions

	if err := actions.UnmarshalBinary(buf); err != nil {
		return nil, err
	}

	return slices.AppendSeq(make([]Action, 0, actions.Len()), actions.All()), nil
}

func encodeActions(actions ...Action) []byte {
	var list Actions

	addActions(&list, actions...)

	if list.Err() != nil {
		panic(list.Err())
	}

	buf, err := list.AppendBinary(nil)
	if err != nil {
		panic(err)
	}

	return buf
}

func addActions(list *Actions, actions ...Action) {
	for _, action := range actions {
		if action.Type == ActionSetVar {
			list.SetVar(action.Scope, action.Name, action.Value)
		} else {
			list.UnsetVar(action.Scope, action.Name)
		}
	}
}

func setMessages(f *frame.Frame, messages Messages) {
	payload, err := messages.AppendBinary(nil)
	if err != nil {
		panic(err)
	}

	f.Payload = payload
}

func value(v any) Value {
	switch v := v.(type) {
	case nil:
		return Value{}
	case Value:
		return v
	case bool:
		return ValueOf(v)
	case int:
		return ValueOf(v)
	case int32:
		return ValueOf(v)
	case int64:
		return ValueOf(v)
	case uint:
		return ValueOf(v)
	case uint32:
		return ValueOf(v)
	case uint64:
		return ValueOf(v)
	case string:
		return ValueOf(v)
	case []byte:
		return ValueOf(v)
	case netip.Addr:
		return ValueOf(v)
	default:
		panic(fmt.Sprintf("%T can't be a value", v))
	}
}
