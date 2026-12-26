// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKVAll(t *testing.T) {
	type pair struct {
		name  string
		value any
	}

	testCases := []struct {
		name     string
		have     []pair
		limit    int
		expected []pair
	}{
		{"ShouldYieldNothingWhenEmpty", nil, 0, nil},
		{"ShouldYieldInOrder", []pair{{"b", "1"}, {"a", int64(2)}}, 0, []pair{{"b", "1"}, {"a", int64(2)}}},
		{"ShouldYieldRepeatedNames", []pair{{"a", "1"}, {"a", "2"}}, 0, []pair{{"a", "1"}, {"a", "2"}}},
		{"ShouldYieldNull", []pair{{"a", nil}}, 0, []pair{{"a", nil}}},
		{"ShouldStopWhenLoopBreaks", []pair{{"a", "1"}, {"b", "2"}}, 1, []pair{{"a", "1"}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			kv := NewKV()

			for _, item := range tc.have {
				kv.Add(item.name, value(item.value))
			}

			var actual []pair

			for name, value := range kv.All() {
				actual = append(actual, pair{name, value.Any()})

				if len(actual) == tc.limit {
					break
				}
			}

			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, len(tc.have), kv.Len())
		})
	}
}
