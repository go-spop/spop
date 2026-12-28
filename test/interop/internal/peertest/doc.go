// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Package peertest tests agents made with other libraries, with the client of package spoptest in the role of HAProxy.
//
// Such an agent takes the address to listen on as its argument, and answers every message by setting a variable in the
// transaction for each of its arguments.
package peertest
