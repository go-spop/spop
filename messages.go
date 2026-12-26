// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import "iter"

// Messages is the LIST-OF-MESSAGES of a NOTIFY frame.
type Messages []*Message

// NewMessages returns an empty list.
func NewMessages() *Messages {
	return &Messages{}
}

// Reset releases every message and empties the list.
func (m *Messages) Reset() {
	for _, mes := range *m {
		releaseMessage(mes)
	}

	*m = (*m)[:0]
}

// Add appends a message called name and returns it, to add its arguments to.
func (m *Messages) Add(name string) *Message {
	message := acquireMessage()
	message.Name = name

	*m = append(*m, message)

	return message
}

// Get returns the first message called name, and whether there is one.
func (m *Messages) Get(name string) (*Message, bool) {
	for _, mes := range *m {
		if mes.Name == name {
			return mes, true
		}
	}

	return nil, false
}

// All returns an iterator over the messages, in the order of the frame.
func (m *Messages) All() iter.Seq[*Message] {
	return func(yield func(*Message) bool) {
		for _, mes := range *m {
			if !yield(mes) {
				return
			}
		}
	}
}

// Len returns the number of messages.
func (m *Messages) Len() int {
	return len(*m)
}
