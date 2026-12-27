// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
)

func TestInflight(t *testing.T) {
	testCases := []struct {
		name     string
		limit    int
		have     int
		expected int
	}{
		{"ShouldRunAllWithoutLimit", 0, 5, 5},
		{"ShouldRunAllWithNegativeLimit", -1, 3, 3},
		{"ShouldRunAllBelowLimit", 3, 2, 2},
		{"ShouldRunAllAtLimit", 2, 2, 2},
		{"ShouldHaveOthersWaitAboveLimit", 2, 4, 2},
		{"ShouldHaveOneWaitAboveLimit", 1, 2, 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var actual inflight

				actual.init(t.Context(), nil, tc.limit)

				running := make(chan struct{}, tc.have)
				release := make(chan struct{})

				for range tc.have {
					assert.True(t, actual.admit())

					actual.add()

					go func() {
						defer actual.finish()

						if !actual.acquire() {
							return
						}

						defer actual.release()

						running <- struct{}{}

						<-release
					}()

					synctest.Wait()
				}

				assert.Len(t, running, tc.expected)
				assert.Equal(t, tc.have, int(actual.pending()))

				close(release)
				actual.wait()

				assert.Len(t, running, tc.have)
				assert.Zero(t, actual.pending())
			})
		})
	}
}

func TestInflightRefusesOnceOver(t *testing.T) {
	testCases := []struct {
		name  string
		limit int
		have  func(f *inflight, done chan struct{}, cancel func())
	}{
		{"ShouldRefuseOnceDrainingWithoutLimit", 0, func(_ *inflight, done chan struct{}, _ func()) { close(done) }},
		{"ShouldRefuseOnceConnectionEndedWithoutLimit", 0, func(_ *inflight, _ chan struct{}, cancel func()) { cancel() }},
		{"ShouldRefuseBehindTheLastFrameWithoutLimit", 0, func(f *inflight, _ chan struct{}, _ func()) { f.ended = func() bool { return true } }},
		{"ShouldRefuseOnceDrainingWithLimit", 1, func(_ *inflight, done chan struct{}, _ func()) { close(done) }},
		{"ShouldRefuseOnceConnectionEndedWithLimit", 1, func(_ *inflight, _ chan struct{}, cancel func()) { cancel() }},
		{"ShouldRefuseBehindTheLastFrameWithLimit", 1, func(f *inflight, _ chan struct{}, _ func()) { f.ended = func() bool { return true } }},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			done := make(chan struct{})

			var actual inflight

			actual.init(ctx, done, tc.limit)

			assert.True(t, actual.admit())

			tc.have(&actual, done, cancel)

			assert.False(t, actual.acquire())
			assert.Empty(t, actual.slots)
			assert.Empty(t, actual.backlog)
		})
	}
}

func TestInflightStopsStarting(t *testing.T) {
	testCases := []struct {
		name string
		have func(done chan struct{}, cancel func())
	}{
		{"ShouldNotStartWaitingRequestOnceDraining", func(done chan struct{}, _ func()) { close(done) }},
		{"ShouldNotStartWaitingRequestOnceConnectionEnded", func(_ chan struct{}, cancel func()) { cancel() }},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				done := make(chan struct{})

				var actual inflight

				actual.init(ctx, done, 1)

				running := make(chan struct{}, 2)
				release := make(chan struct{})

				for range 2 {
					assert.True(t, actual.admit())

					actual.add()

					go func() {
						defer actual.finish()

						if !actual.acquire() {
							return
						}

						defer actual.release()

						running <- struct{}{}

						<-release
					}()
				}

				synctest.Wait()

				tc.have(done, cancel)

				synctest.Wait()

				assert.Equal(t, int32(1), actual.pending())

				close(release)
				actual.wait()

				assert.Len(t, running, 1)
				assert.Equal(t, actual.draining(), !actual.admit())
			})
		})
	}
}
