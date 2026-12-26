// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"github.com/go-spop/spop/internal/frame"
)

// sendAgentDisconnect writes the last frame this connection will carry, after
// those that wait to be written, and returns when that is done.
//
// Section 3.2.9's "nothing after the AGENT-DISCONNECT" holds against a NOTIFY
// handler finishing on another goroutine, as the writer stops with this frame. It
// does so even if the write fails: the connection has committed to closing either
// way, and an ACK sent after a failed goodbye is no more deliverable than one sent
// after a good one.
func (w *worker) sendAgentDisconnect(status Status, message string) error {
	list := NewKV()

	list.Add(frame.KeyStatusCode, uint32(status))
	list.Add(frame.KeyMessage, message)

	buf, err := encode(frame.TypeAgentDisconnect, list)
	if err != nil {
		return err
	}

	return w.out.finish(buf)
}

// logDisconnect logs why HAProxy ends the connection, unless nothing is wrong.
// Section 3.2.8 has it say so in the frame, which is the only place where a frame
// of this agent that HAProxy refused shows up.
func (w *worker) logDisconnect(list *KV) {
	code, _ := list.Get(frame.KeyStatusCode)
	if status, ok := code.Uint(); ok && status == uint64(StatusNormal) {
		return
	}

	message, _ := list.Get(frame.KeyMessage)

	w.logger.Warn("HAProxy closed the connection", "status", code.Any(), "message", message.Any())
}
