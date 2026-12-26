// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import "errors"

// ErrAbortWithoutFin reports the one FLAGS combination section 3.2 forbids, at
// docs/SPOE.txt:718: "When it is set, the FIN bit must also be set.".
var ErrAbortWithoutFin = errors.New("frame: ABORT set without FIN")

// ErrInvalid reports a frame that isn't as section 3.2 has it, apart from what the
// other errors here are for.
var ErrInvalid = errors.New("invalid frame")

// ErrFrameTooBig reports a frame whose declared length is above the maximum the
// reader was given. Section 3.5 reserves status code 3 for this condition.
var ErrFrameTooBig = errors.New("frame is too big")

// ErrFragmented reports a frame without the FIN flag, which is a fragment of a
// payload. Section 3.2: "The payload fragmentation was removed and is now
// deprecated. It means the FIN flag must be set on all frames." Section 3.5 has
// status code 10 for it.
var ErrFragmented = errors.New("frame: FIN is not set and payload fragmentation is not supported")
