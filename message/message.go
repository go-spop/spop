// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package message

import (
	"github.com/go-spop/spop/payload/kv"
)

// Message is one "spoe-message": its name and its arguments.
type Message struct {
	Name string
	KV   *kv.KV
}

func newMessage() *Message {
	m := &Message{
		KV: kv.AcquireKV(),
	}

	return m
}

// AcquireMessage returns an empty message from the pool.
func AcquireMessage() *Message {
	m := messagePool.Get()
	if m == nil {
		return newMessage()
	}

	return m.(*Message)
}

// ReleaseMessage returns m to the pool. It must not be used afterwards.
func ReleaseMessage(m *Message) {
	m.Reset()
	messagePool.Put(m)
}

// Reset empties the message.
func (m *Message) Reset() {
	m.Name = ""

	kv.ReleaseKV(m.KV)
	m.KV = kv.AcquireKV()
}
