// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package agent

import (
	"syscall"
	"time"
)

// Defaults for the deadlines that are on unless a caller turns them off. Both
// fire only against a peer that has stalled, so a generous value costs nothing
// and their absence pins a goroutine indefinitely.
const (
	DefaultHandshakeTimeout = 10 * time.Second
	DefaultWriteTimeout     = 10 * time.Second
)

// DefaultMaxInFlight is the agent-side counterpart of HAProxy's
// "max-waiting-frames" (SPOE 2.0 section 2.2), which defaults to 20. Matching
// it means a conformant peer never reaches this limit; a peer that raised its
// own, or ignores it, is throttled rather than allowed to spawn a goroutine
// per pipelined NOTIFY.
const DefaultMaxInFlight = 20

// Accept backoff bounds, matching [net/http.Server.Serve]. A temporary accept
// error is usually the descriptor table filling up, and retrying it as fast as
// the CPU allows pins a core on top of the exhaustion that caused it;
// starving the connections already being served of the very goroutine that
// would run them.
const (
	minAcceptBackoff = 5 * time.Millisecond
	maxAcceptBackoff = 1 * time.Second
)

// transientAcceptErrors are the accept failures a backoff can outlast: the
// listener is intact and the resource it wants will be returned by the
// connections already being served. Everything else ends Serve, because an
// agent that cannot tell whether an error will clear should not retry it
// forever.
//
// This is the list net.Error.Temporary reports, minus the guesswork: that
// method is deprecated precisely because "temporary" was never well defined,
// and it answers false for ENOBUFS and ENOMEM, which are exactly the
// exhaustion this loop exists to ride out.
var transientAcceptErrors = []error{
	syscall.EINTR,
	syscall.EMFILE,
	syscall.ENFILE,
	syscall.ENOBUFS,
	syscall.ENOMEM,
}
