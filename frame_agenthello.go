// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"fmt"

	"github.com/go-spop/spop/internal/frame"
)

// encode returns the frame of that type with the list as its payload. Section 3.2.5
// and 3.2.9: a HELLO and a DISCONNECT are not attached to a stream, so their
// STREAM-ID and FRAME-ID must be set 0.
func encode(frameType frame.Type, list *KV) ([]byte, error) {
	buf, err := list.AppendBinary(frame.AppendHeader(nil, frameType, 0, 0))
	if err != nil {
		return nil, err
	}

	frame.SetLength(buf)

	return buf, nil
}

// sendAgentHello replies to a HAPROXY-HELLO. It deliberately takes nothing from
// that frame beyond what negotiate already distilled into agreed: section 3.2.5
// fixes this reply's identifiers at 0, so there is nothing left to echo.
func (w *worker) sendAgentHello(agreed negotiated) error {
	list := NewKV()

	list.Add(frame.KeyVersion, version)
	list.Add(frame.KeyMaxFrameSize, agreed.maxFrameSize)
	// Section 3.2.1's capabilities are negotiated, and an agent may announce
	// fewer than the peer offers. This agent takes part in pipelining and
	// nothing else: an ACK always returns on the connection its NOTIFY arrived
	// on, and no payload is ever fragmented.
	list.Add(frame.KeyCapabilities, frame.CapabilityPipelining)

	buf, err := encode(frame.TypeAgentHello, list)
	if err != nil {
		return fmt.Errorf("marshaling error: %w", err)
	}

	// Not through the writer, which has nothing to write before this: the handshake is
	// over when the frame is written, and not when it waits for that.
	return w.conn.WriteFrame(buf)
}
