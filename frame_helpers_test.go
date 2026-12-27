// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"fmt"
	"net/netip"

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

func actionsOf(f *frame.Frame) (Actions, error) {
	var actions Actions

	return actions, actions.UnmarshalBinary(f.Payload)
}

func setMessages(f *frame.Frame, messages *Messages) {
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
