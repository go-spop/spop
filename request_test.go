// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRequestResetDropsTheBorrowedMessages(t *testing.T) {
	borrowed := borrowedMessages(t)

	req := acquireRequest()
	req.Messages = borrowed

	req.reset()

	assert.Nil(t, req.Messages)
	assert.Equal(t, 1, borrowed.Len())
}

func TestRequestReleaseDoesNotResetTheOwnersMessages(t *testing.T) {
	borrowed := borrowedMessages(t)

	req := acquireRequest()
	req.Messages = borrowed

	releaseRequest(req)

	assert.Equal(t, 1, borrowed.Len())
}

func TestRequestResetClearsEverythingElse(t *testing.T) {
	req := acquireRequest()

	req.EngineID = "engine-1"
	req.StreamID = 7
	req.FrameID = 9

	req.reset()

	assert.Empty(t, req.EngineID)
	assert.Zero(t, req.StreamID)
	assert.Zero(t, req.FrameID)
}

func borrowedMessages(t *testing.T) *Messages {
	t.Helper()

	m := acquireMessage()
	m.Name = "check-client-ip"

	owned := NewMessages()
	*owned = append(*owned, m)

	t.Cleanup(owned.Reset)

	return owned
}
