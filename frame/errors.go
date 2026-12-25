// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import "errors"

// ErrAbortWithoutFin reports the one FLAGS combination section 3.2 forbids, at
// docs/SPOE.txt:718: "When it is set, the FIN bit must also be set.".
var ErrAbortWithoutFin = errors.New("frame: ABORT set without FIN")

// ErrFrameTooBig reports a frame whose declared length is above the maximum the
// reader was given. Section 3.5 reserves status code 3 for this condition.
var ErrFrameTooBig = errors.New("frame is too big")
