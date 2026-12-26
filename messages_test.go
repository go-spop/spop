// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMessagesGet(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected bool
	}{
		{"ShouldReturnFirst", "auth", true},
		{"ShouldReturnSecond", "log", true},
		{"ShouldNotReturnOtherName", "Auth", false},
		{"ShouldNotReturnEmptyName", "", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			messages := Messages{{Name: "auth"}, {Name: "log"}}

			actual, ok := messages.Get(tc.have)

			assert.Equal(t, tc.expected, ok)
			assert.Equal(t, tc.expected, actual != nil)

			if actual != nil {
				assert.Equal(t, tc.have, actual.Name)
			}
		})
	}
}

func TestMessagesAll(t *testing.T) {
	testCases := []struct {
		name     string
		have     []string
		limit    int
		expected []string
	}{
		{"ShouldYieldNothingWhenEmpty", nil, 0, nil},
		{"ShouldYieldInOrder", []string{"auth", "log"}, 0, []string{"auth", "log"}},
		{"ShouldYieldRepeatedNames", []string{"auth", "log", "auth"}, 0, []string{"auth", "log", "auth"}},
		{"ShouldStopWhenLoopBreaks", []string{"auth", "log"}, 1, []string{"auth"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var messages Messages

			for _, name := range tc.have {
				messages = append(messages, &Message{Name: name})
			}

			var actual []string

			for m := range messages.All() {
				actual = append(actual, m.Name)

				if len(actual) == tc.limit {
					break
				}
			}

			assert.Equal(t, tc.expected, actual)
		})
	}
}
