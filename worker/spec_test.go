// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSpecificationVersions(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected bool
	}{
		// Section 3.2.4: "2.0, 1.5" means HAProxy supports SPOP 2.0 and 1.0 to 1.5.
		{"ShouldAcceptExample", "2.0, 1.5", true},
		// Section 3.2.4: when a major version is announced, all previous minor versions are supported.
		{"ShouldAcceptLaterMinorVersion", "2.4", true},
		{"ShouldRefuseEarlierMajorVersion", "1.5", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, versionSupported(tc.have))
		})
	}
}
