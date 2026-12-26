// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package worker

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/frame"
	"github.com/go-spop/spop/internal/frametest"
)

func TestDecodeHelloMistypedKVValue(t *testing.T) {
	frameTypes := []struct {
		name string
		have frame.Type
	}{
		{"ShouldCheckHAProxyHello", frame.TypeHAProxyHello},
		{"ShouldCheckHAProxyDisconnect", frame.TypeHAProxyDisconnect},
	}

	testCases := []struct {
		name string
		item string
		have any
	}{
		{"ShouldRefuseHealthcheckAsString", "healthcheck", "true"},
		{"ShouldRefuseHealthcheckAsUint32", "healthcheck", uint32(1)},
		{"ShouldRefuseHealthcheckAsNull", "healthcheck", nil},
		{"ShouldRefuseMaxFrameSizeAsString", "max-frame-size", "16384"},
		{"ShouldRefuseMaxFrameSizeAsInt32", "max-frame-size", int32(16384)},
		{"ShouldRefuseMaxFrameSizeAsNull", "max-frame-size", nil},
		{"ShouldRefuseEngineIDAsUint32", "engine-id", uint32(7)},
		{"ShouldRefuseEngineIDAsBinary", "engine-id", []byte("abc")},
		{"ShouldRefuseEngineIDAsNull", "engine-id", nil},
	}

	for _, ft := range frameTypes {
		t.Run(ft.name, func(t *testing.T) {
			for _, tc := range testCases {
				t.Run(tc.name, func(t *testing.T) {
					f := frame.NewFrame()
					f.Type = ft.have
					frametest.Add(f, tc.item, tc.have)

					_, _, err := decode(f)
					assert.Error(t, err)
				})
			}
		})
	}
}

func TestDecodeHelloWellTypedKVValue(t *testing.T) {
	testCases := []struct {
		name string
		item string
		have any
	}{
		{"ShouldReadHealthcheck", "healthcheck", true},
		{"ShouldReadMaxFrameSize", "max-frame-size", uint32(16384)},
		{"ShouldReadEngineID", "engine-id", "abc"},
		{"ShouldReadHealthcheckFalse", "healthcheck", false},
		{"ShouldIgnoreUnrelatedItemOfUnexpectedType", "capabilities", []byte("pipelining")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := frame.NewFrame()
			f.Type = frame.TypeHAProxyHello
			frametest.Add(f, tc.item, tc.have)

			list, messages, err := decode(f)
			require.NoError(t, err)
			assert.Nil(t, messages)

			actual, ok := list.Get(tc.item)
			assert.True(t, ok)
			assert.Equal(t, tc.have, actual)
		})
	}
}

func TestDecodeMalformedPayload(t *testing.T) {
	testCases := []struct {
		name string
		have frame.Type
	}{
		{"ShouldRefuseHAProxyHello", frame.TypeHAProxyHello},
		{"ShouldRefuseHAProxyDisconnect", frame.TypeHAProxyDisconnect},
		{"ShouldRefuseNotify", frame.TypeNotify},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := frame.NewFrame()
			f.Type = tc.have
			f.Payload = []byte{0x03, 'a'}

			_, _, err := decode(f)
			assert.Error(t, err)
		})
	}
}
