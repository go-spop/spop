// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/payload/kv"
)

// sendAgentDisconnect writes the last frame this connection will carry.
//
// The latch is set before the write and under the same lock an ACK takes, so
// section 3.2.9's "nothing after the AGENT-DISCONNECT" holds against a NOTIFY
// handler finishing on another goroutine. It is set even if the write below
// fails: the connection has committed to closing either way, and an ACK sent
// after a failed goodbye is no more deliverable than one sent after a good one.
func (w *worker) sendAgentDisconnect(statusCode uint32, message string) error {
	w.sendMu.Lock()
	defer w.sendMu.Unlock()

	w.goodbyeSent = true

	list := kv.NewKV()

	list.Add("status-code", statusCode)
	list.Add("message", message)

	buf, err := encode(frame.TypeAgentDisconnect, list)
	if err != nil {
		return err
	}

	return w.conn.WriteFrame(buf)
}

// logDisconnect logs why HAProxy ends the connection, unless nothing is wrong.
// Section 3.2.8 has it say so in the frame, which is the only place where a frame
// of this agent that HAProxy refused shows up.
func (w *worker) logDisconnect(list *kv.KV) {
	code, _ := list.Get("status-code")
	if code == statusCodeNormal {
		return
	}

	message, _ := list.Get("message")

	w.logger.Warn("HAProxy closed the connection", "status", code, "message", message)
}
