// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

const (
	expectedStatusCodeNormal         = uint32(0)
	expectedStatusCodeIOError        = uint32(1)
	expectedStatusCodeTimeout        = uint32(2)
	expectedStatusCodeFrameTooBig    = uint32(3)
	expectedStatusCodeInvalidFrame   = uint32(4)
	expectedStatusCodeNoVersion      = uint32(5)
	expectedStatusCodeNoMaxFrameSize = uint32(6)
	expectedStatusCodeNoCapabilities = uint32(7)
	expectedStatusCodeBadVersion     = uint32(8)
	expectedStatusCodeBadFrameSize   = uint32(9)
	expectedStatusCodeUnknown        = uint32(99)
)

const negotiatedSize = 256
