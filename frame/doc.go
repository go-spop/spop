// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Package frame reads and writes the frames of the SPOE specification, section 3.2.
//
// A frame has its payload as bytes. What they are depends on the type of the frame:
// the KV-LIST of package kv for a HELLO or a DISCONNECT, the LIST-OF-MESSAGES of
// package message for a NOTIFY, and the LIST-OF-ACTIONS of package action for an ACK.
package frame
