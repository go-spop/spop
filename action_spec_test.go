// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpecificationActions(t *testing.T) {
	testCases := []struct {
		name     string
		have     Action
		expected string
	}{
		// Section 3.4: <SET-VAR:1 byte><NB-ARGS:1 byte><VAR-SCOPE:1 byte><VAR-NAME><VAR-VALUE>.
		{"ShouldSetVarInProcess", NewSetVar(ScopeProcess, "user", "john"), "\x01\x03\x00\x04user\x08\x04john"},
		{"ShouldSetVarInSession", NewSetVar(ScopeSession, "user", true), "\x01\x03\x01\x04user\x11"},
		{"ShouldSetVarInTransaction", NewSetVar(ScopeTransaction, "user", Value{}), "\x01\x03\x02\x04user\x00"},
		{"ShouldSetVarInRequest", NewSetVar(ScopeRequest, "user", int64(240)), "\x01\x03\x03\x04user\x04\xf0\x00"},
		{"ShouldSetVarInResponse", NewSetVar(ScopeResponse, "user", []byte{0}), "\x01\x03\x04\x04user\x09\x01\x00"},
		// Section 3.4: <UNSET-VAR:1 byte><NB-ARGS:1 byte><VAR-SCOPE:1 byte><VAR-NAME>.
		{"ShouldUnsetVar", NewUnsetVar(ScopeTransaction, "user"), "\x02\x02\x02\x04user"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.have.AppendBinary(nil)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, string(actual))

			decoded, err := unmarshal(actual)
			require.NoError(t, err)
			assert.Equal(t, Actions{tc.have}, decoded)
		})
	}
}
