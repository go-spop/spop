// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFrameReadLimit(t *testing.T) {
	testCases := []struct {
		name     string
		have     uint32
		limit    uint32
		expected bool
	}{
		{"ShouldRefuseLengthAboveLimit", 300, 256, true},
		{"ShouldAcceptLengthEqualToLimit", 256, 256, false},
		{"ShouldCapLimitAtMaxFrameSize", MaxFrameSize + 1, ^uint32(0), true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFrame()

			err := f.ReadLimit(bytes.NewReader(helloHeader(tc.have)), tc.limit, FromEither)
			assert.Equal(t, tc.expected, errors.Is(err, ErrFrameTooBig), "actual error: %v", err)
		})
	}
}

func TestFrameReadUsesMaxFrameSize(t *testing.T) {
	f := NewFrame()

	err := f.Read(bytes.NewReader(helloHeader(MaxFrameSize + 1)))
	assert.ErrorIs(t, err, ErrFrameTooBig)
}

func TestFrameReadPreservesTheErrorChain(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	require.NoError(t, server.SetReadDeadline(time.Now().Add(-time.Second)))

	f := NewFrame()

	assert.ErrorIs(t, f.Read(server), os.ErrDeadlineExceeded)
}

func TestFrameReadPreservesTheErrorChainOnTheBody(t *testing.T) {
	have := []byte{0x00, 0x00, 0x00, 0x06, 0x01, 0xaa, 0xbb}

	f := NewFrame()

	assert.ErrorIs(t, f.Read(bytes.NewReader(have)), io.ErrUnexpectedEOF)
}

func helloHeader(length uint32) []byte {
	return append(binary.BigEndian.AppendUint32(nil, length), byte(TypeHAProxyHello))
}
