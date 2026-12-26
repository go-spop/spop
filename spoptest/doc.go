// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Package spoptest is the HAProxy side of the SPOP protocol, for testing agents.
//
// A [Client] sends the frames of one connection. Send waits for the answer of a
// NOTIFY, and Start doesn't, which is how to have several in flight as HAProxy does
// with "pipelining". Each call takes a context, and gives up when that is done.
package spoptest
