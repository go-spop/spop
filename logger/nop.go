// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package logger

// Nop is Logger implementation which never logs.
type Nop struct{}

// NewNop returns a Nop logger.
func NewNop() *Nop { return nop }

// Errorf does nothing.
func (*Nop) Errorf(_ string, _ ...any) {}

var (
	_ Logger = (*Nop)(nil)
)
