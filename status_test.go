// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/go-spop/spop/internal/frame"
)

func TestStatusString(t *testing.T) {
	testCases := []struct {
		name     string
		have     Status
		expected string
	}{
		{"ShouldNameNormal", StatusNormal, "normal"},
		{"ShouldNameIO", StatusIO, "I/O error"},
		{"ShouldNameTimeout", StatusTimeout, "a timeout occurred"},
		{"ShouldNameTooBig", StatusTooBig, "frame is too big"},
		{"ShouldNameInvalid", StatusInvalid, "invalid frame received"},
		{"ShouldNameNoVersion", StatusNoVersion, "version value not found"},
		{"ShouldNameNoFrameSize", StatusNoFrameSize, "max-frame-size value not found"},
		{"ShouldNameNoCapabilities", StatusNoCapabilities, "capabilities value not found"},
		{"ShouldNameBadVersion", StatusBadVersion, "unsupported version"},
		{"ShouldNameBadFrameSize", StatusBadFrameSize, "max-frame-size too big or too small"},
		{"ShouldNameFragmentation", StatusFragmentation, "payload fragmentation is not supported"},
		{"ShouldNameInterlaced", StatusInterlaced, "invalid interlaced frames"},
		{"ShouldNameFrameID", StatusFrameID, "frame-id not found"},
		{"ShouldNameResource", StatusResource, "resource allocation error"},
		{"ShouldNameUnknown", StatusUnknown, "an unknown error occurred"},
		{"ShouldNumberUnassigned", Status(14), "status 14"},
		{"ShouldNumberOwnStatus", Status(1000), "status 1000"},
	}

	// Section 3.5: the list of all known errors.
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.String())
		})
	}
}

func TestStatusOf(t *testing.T) {
	testCases := []struct {
		name     string
		have     error
		expected Status
	}{
		{"ShouldBeTimeoutForDeadline", fmt.Errorf("error read frame, %w", os.ErrDeadlineExceeded), StatusTimeout},
		{"ShouldBeTooBig", fmt.Errorf("%w: 300 exceeds the 256 byte maximum", frame.ErrFrameTooBig), StatusTooBig},
		{"ShouldBeFragmentation", frame.ErrFragmented, StatusFragmentation},
		{"ShouldBeInvalid", fmt.Errorf("%w: length 2", frame.ErrInvalid), StatusInvalid},
		{"ShouldBeInvalidForPayload", fmt.Errorf("%w: %w", frame.ErrInvalid, ErrTruncatedVarint), StatusInvalid},
		{"ShouldBeIOForFrameCutShort", fmt.Errorf("error read frame, %w", io.ErrUnexpectedEOF), StatusIO},
		{"ShouldBeIOForReset", fmt.Errorf("error read frame, %w", syscall.ECONNRESET), StatusIO},
		{"ShouldBeIOForOther", errors.New("broken"), StatusIO},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, statusOf(tc.have))
		})
	}
}

func TestDisconnectError(t *testing.T) {
	testCases := []struct {
		name     string
		have     *DisconnectError
		expected string
	}{
		{"ShouldHaveMessageAndStatus", &DisconnectError{StatusBadVersion, "agent speaks SPOP 2.0"}, "agent speaks SPOP 2.0 (status code 8)"},
		{"ShouldHaveOwnStatus", &DisconnectError{Status(1000), "no"}, "no (status code 1000)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.EqualError(t, tc.have, tc.expected)
		})
	}
}
