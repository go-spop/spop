// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import "errors"

// errAfterDisconnect reports a frame abandoned because this connection had
// already said goodbye. Not a failure to report to the peer: the peer has been
// told the connection is over, and this is the agent honouring that.
var errAfterDisconnect = errors.New("frame not sent: the AGENT-DISCONNECT has already gone out")

// errUnsendable reports an answer that has a value SPOP has no type for, or that is
// larger than what the connection agreed on. Nothing was sent, so there can be another.
var errUnsendable = errors.New("the answer can't be sent")
