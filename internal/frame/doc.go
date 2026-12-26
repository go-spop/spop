// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Package frame reads and writes the frames of the SPOE specification, section 3.2.
//
// A frame has its payload as bytes. What they are depends on the type of the frame:
// a KV-LIST for a HELLO or a DISCONNECT, a LIST-OF-MESSAGES for a NOTIFY, and a
// LIST-OF-ACTIONS for an ACK. The package spop has the types for them.
package frame
