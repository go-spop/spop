// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Package transport carries SPOP frames over a network connection, adding the
// write serialisation, close-once and deadline handling every frame written to
// a peer depends on.
package transport
