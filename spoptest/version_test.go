// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/frametest"
)

func TestClientVersion(t *testing.T) {
	testCases := []struct {
		name     string
		offered  string
		version  any
		expected error
	}{
		{"ShouldAcceptOffered", "2.0", "2.0", nil},
		{"ShouldAcceptLowerMinor", "2.5", "2.3", nil},
		{"ShouldAcceptOneOfSeveral", "1.0, 2.0", "1.0", nil},
		{"ShouldAcceptOneOfSeveralWithoutSpace", "2.0,1.0", "1.0", nil},
		{"ShouldAcceptMinorAboveUInt32", "2.4294967296", "2.0", nil},
		{"ShouldRefuseHigherMinor", "2.0", "2.1", ErrVersion},
		{"ShouldRefuseOtherMajor", "2.0", "1.0", ErrVersion},
		{"ShouldRefuseHigherMajor", "2.0", "3.0", ErrVersion},
		{"ShouldRefuseOnlyMajor", "2.0", "2", ErrVersion},
		{"ShouldRefuseThreeParts", "2.0", "2.0.0", ErrVersion},
		{"ShouldRefuseEmpty", "2.0", "", ErrVersion},
		{"ShouldRefuseNegative", "2.0", "2.-1", ErrVersion},
		{"ShouldRefuseOtherType", "2.0", uint32(2), ErrVersion},
		{"ShouldRefuseMissing", "2.0", nil, ErrVersion},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			conn, server := net.Pipe()
			defer conn.Close()

			go func() {
				defer server.Close()

				f := frame.NewFrame()
				if !assert.NoError(t, f.Read(server)) {
					return
				}

				hello := frame.NewFrame()
				hello.Type = frame.TypeAgentHello

				if tc.version != nil {
					frametest.Add(hello, "version", tc.version)
				}

				frametest.Add(hello, "max-frame-size", uint32(16384))
				frametest.Add(hello, "capabilities", "")

				_, err := hello.Encode(server)
				assert.NoError(t, err)
			}()

			c := NewClient(conn, WithSupportedVersions(tc.offered))

			assert.ErrorIs(t, c.Hello(t.Context()), tc.expected)
		})
	}
}
