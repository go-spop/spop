// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"github.com/go-spop/spop/internal/frame"
)

func addItem(f *frame.Frame, name string, value any) {
	item := NewKV()
	item.Add(name, value)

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
