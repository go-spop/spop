// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

// Message is one "spoe-message": its name and its arguments.
type Message struct {
	Name string
	Args *KV
}

func newMessage() *Message {
	m := &Message{
		Args: acquireKV(),
	}

	return m
}

// acquireMessage returns an empty message from the pool.
func acquireMessage() *Message {
	return messagePool.Get()
}

// releaseMessage returns m to the pool. It must not be used afterwards.
func releaseMessage(m *Message) {
	m.Reset()
	messagePool.Put(m)
}

// Reset empties the message.
func (m *Message) Reset() {
	m.Name = ""

	releaseKV(m.Args)
	m.Args = acquireKV()
}
