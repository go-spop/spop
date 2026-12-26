// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"fmt"
)

// MessageHandler answers one message of req with the actions of the request. If it
// returns an error, the request fails as it does for a [Handler].
type MessageHandler func(ctx context.Context, req *Request, message *Message) error

// Mux calls a function for each message of a request, by the name of the message. A
// NOTIFY frame has one message for each "spoe-message" of the event or group that
// HAProxy sends (SPOE section 2.3), so a request can have several.
//
// Its Handle method is the [Handler] of an agent:
//
//	mux := spop.NewMux()
//
//	mux.Message("check-request", checkRequest)
//	mux.Message("check-response", checkResponse)
//
//	agent := spop.NewAgent(mux.Handle)
//
// A message that has no function fails the request with [ErrUnknownMessage], unless
// there is one for the others. Otherwise a message that was added to the configuration
// of HAProxy and not to the agent would be answered without actions, which to HAProxy
// is a success.
//
// The functions have to be set before the agent serves.
type Mux struct {
	messages map[string]MessageHandler
	other    MessageHandler
}

// NewMux returns a Mux without functions.
func NewMux() *Mux {
	return &Mux{messages: make(map[string]MessageHandler)}
}

// Message sets the function for the messages called name. It panics if the name is
// empty, if the function is nil, or if the name has one already.
func (m *Mux) Message(name string, handler MessageHandler) {
	switch {
	case name == "":
		panic("spop: message without a name")
	case handler == nil:
		panic("spop: nil handler for message " + name)
	}

	if _, ok := m.messages[name]; ok {
		panic("spop: more than one handler for message " + name)
	}

	m.messages[name] = handler
}

// Other sets the function for the messages that have none by their name. It panics if
// the function is nil, or if there is one already.
func (m *Mux) Other(handler MessageHandler) {
	switch {
	case handler == nil:
		panic("spop: nil handler for other messages")
	case m.other != nil:
		panic("spop: more than one handler for other messages")
	}

	m.other = handler
}

// Handle calls the function of each message of req, in the order of the frame. It
// stops at the first error, which it returns with the name of the message.
func (m *Mux) Handle(ctx context.Context, req *Request) error {
	for _, message := range req.Messages {
		handler, ok := m.messages[message.Name]
		if !ok {
			if m.other == nil {
				return fmt.Errorf("%w: %q", ErrUnknownMessage, message.Name)
			}

			handler = m.other
		}

		if err := handler(ctx, req, message); err != nil {
			return fmt.Errorf("message %q: %w", message.Name, err)
		}
	}

	return nil
}
