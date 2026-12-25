// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package request

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/go-spop/spop/message"
)

func TestRequestResetDropsTheBorrowedMessages(t *testing.T) {
	borrowed := borrowedMessages(t)

	req := AcquireRequest()
	req.Messages = borrowed

	req.Reset()

	assert.Nil(t, req.Messages)
	assert.Equal(t, 1, borrowed.Len())
}

func TestRequestReleaseDoesNotResetTheOwnersMessages(t *testing.T) {
	borrowed := borrowedMessages(t)

	req := AcquireRequest()
	req.Messages = borrowed

	ReleaseRequest(req)

	assert.Equal(t, 1, borrowed.Len())
}

func TestRequestResetClearsEverythingElse(t *testing.T) {
	req := AcquireRequest()

	req.EngineID = "engine-1"
	req.StreamID = 7
	req.FrameID = 9

	req.Reset()

	assert.Empty(t, req.EngineID)
	assert.Zero(t, req.StreamID)
	assert.Zero(t, req.FrameID)
}

func borrowedMessages(t *testing.T) *message.Messages {
	t.Helper()

	m := message.AcquireMessage()
	m.Name = "check-client-ip"

	owned := message.NewMessages()
	*owned = append(*owned, m)

	t.Cleanup(owned.Reset)

	return owned
}
