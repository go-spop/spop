// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import "errors"

// errEncodeFrame reports a frame this agent could not turn into bytes, which is
// an agent-side fault rather than anything the peer did or the socket suffered.
// Distinguished from a write that failed so the two can be reported to the peer
// under the status codes that describe them.
var errEncodeFrame = errors.New("cannot marshal frame")

// errAfterDisconnect reports a frame abandoned because this connection had
// already said goodbye. Not a failure to report to the peer: the peer has been
// told the connection is over, and this is the agent honouring that.
var errAfterDisconnect = errors.New("frame not sent: the AGENT-DISCONNECT has already gone out")
