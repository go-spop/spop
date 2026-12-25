// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/payload/kv"
)

func TestFrameReadHelloMistypedKVValue(t *testing.T) {
	frameTypes := []struct {
		name string
		have Type
	}{
		{"ShouldCheckHAProxyHello", TypeHAProxyHello},
		{"ShouldCheckHAProxyDisconnect", TypeHAProxyDisconnect},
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
					f := NewFrame()

					assert.Error(t, f.Read(bytes.NewReader(helloFrame(t, ft.have, tc.item, tc.have))))
				})
			}
		})
	}
}

func TestFrameReadHelloWellTypedKVValue(t *testing.T) {
	testCases := []struct {
		name         string
		item         string
		have         any
		healthcheck  bool
		maxFrameSize uint32
		engineID     string
	}{
		{"ShouldReadHealthcheck", "healthcheck", true, true, 0, ""},
		{"ShouldReadMaxFrameSize", "max-frame-size", uint32(16384), false, 16384, ""},
		{"ShouldReadEngineID", "engine-id", "abc", false, 0, "abc"},
		{"ShouldReadHealthcheckFalse", "healthcheck", false, false, 0, ""},
		{"ShouldIgnoreUnrelatedItemOfUnexpectedType", "capabilities", []byte("pipelining"), false, 0, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := NewFrame()

			require.NoError(t, actual.Read(bytes.NewReader(helloFrame(t, TypeHAProxyHello, tc.item, tc.have))))
			assert.Equal(t, tc.healthcheck, actual.Healthcheck)
			assert.Equal(t, tc.maxFrameSize, actual.MaxFrameSize)
			assert.Equal(t, tc.engineID, actual.EngineID)
		})
	}
}

func helloFrame(t *testing.T, frameType Type, name string, value any) []byte {
	t.Helper()

	k := kv.NewKV()
	k.Add(name, value)

	payload, err := k.Bytes()
	require.NoError(t, err)

	body := append([]byte{byte(frameType), 0x00, 0x00, 0x00, 0x01, 0x00, 0x00}, payload...)

	return append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...) //nolint:gosec
}
