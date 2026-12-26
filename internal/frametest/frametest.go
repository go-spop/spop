// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frametest

import (
	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frame"
)

// Add appends an item to the KV-LIST that is the payload of a HELLO or a DISCONNECT.
// It panics if the value can't be encoded.
func Add(f *frame.Frame, name string, value any) {
	item := spop.NewKV()
	item.Add(name, value)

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
