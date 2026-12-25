// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package message

// Messages is the LIST-OF-MESSAGES of a NOTIFY frame.
type Messages []*Message

// NewMessages returns an empty list.
func NewMessages() *Messages {
	return &Messages{}
}

// Reset releases every message and empties the list.
func (m *Messages) Reset() {
	for _, mes := range *m {
		ReleaseMessage(mes)
	}

	*m = (*m)[:0]
}

// Add appends a message called name and returns it, to add its arguments to.
func (m *Messages) Add(name string) *Message {
	message := AcquireMessage()
	message.Name = name

	*m = append(*m, message)

	return message
}

// GetByName returns the first message called name, or ErrMessageNotFound.
func (m *Messages) GetByName(name string) (*Message, error) {
	for _, mes := range *m {
		if mes.Name == name {
			return mes, nil
		}
	}

	return nil, ErrMessageNotFound
}

// GetByIndex returns the message at idx, or ErrMessageNotFound.
func (m *Messages) GetByIndex(idx int) (*Message, error) {
	if idx < 0 || idx >= len(*m) {
		return nil, ErrMessageNotFound
	}

	return (*m)[idx], nil
}

// Len returns the number of messages.
func (m *Messages) Len() int {
	return len(*m)
}
