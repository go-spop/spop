// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFrameEncodeWritesTheWholeFrameInOneCall(t *testing.T) {
	f := encodableHello(t)
	defer ReleaseFrame(f)

	w := &countingWriter{}

	n, err := f.Encode(w)
	require.NoError(t, err)
	assert.Equal(t, 1, w.writes)
	assert.Equal(t, w.buf.Len(), n)
}

func TestFrameEncodeReportsTheAttemptedByteCount(t *testing.T) {
	f := encodableHello(t)
	defer ReleaseFrame(f)

	var sized bytes.Buffer

	total, err := f.Encode(&sized)
	require.NoError(t, err)

	const accepted = 3

	n, err := f.Encode(&errAfter{limit: accepted})
	require.ErrorIs(t, err, errWriterFailed)
	assert.Equal(t, accepted, n)
	assert.ErrorContains(t, err, fmt.Sprintf("expect %d", total))
}

func TestFrameEncodeReportsAShortWriteWithoutAnError(t *testing.T) {
	f := encodableHello(t)
	defer ReleaseFrame(f)

	const accepted = 3

	n, err := f.Encode(shortWriter(accepted))
	require.ErrorIs(t, err, io.ErrShortWrite)
	assert.Equal(t, accepted, n)
}

func TestFrameEncodeRecordsTheFrameLength(t *testing.T) {
	f := encodableHello(t)
	defer ReleaseFrame(f)

	var buf bytes.Buffer

	n, err := f.Encode(&buf)
	require.NoError(t, err)
	assert.Equal(t, binary.BigEndian.Uint32(buf.Bytes()[0:4]), f.Len)
	assert.Equal(t, n-4, int(f.Len))
}

func TestFrameEncodeLengthAgreesWithRead(t *testing.T) {
	f := encodableHello(t)
	defer ReleaseFrame(f)

	var buf bytes.Buffer

	_, err := f.Encode(&buf)
	require.NoError(t, err)

	actual := NewFrame()
	defer ReleaseFrame(actual)

	require.NoError(t, actual.Read(&buf))
	assert.Equal(t, f.Len, actual.Len)
}

type countingWriter struct {
	buf    bytes.Buffer
	writes int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.writes++

	return w.buf.Write(p)
}

type shortWriter int

func (w shortWriter) Write(_ []byte) (int, error) {
	return int(w), nil
}

type errAfter struct {
	limit int
}

func (w *errAfter) Write(p []byte) (int, error) {
	if len(p) <= w.limit {
		return len(p), nil
	}

	return w.limit, errWriterFailed
}

func encodableHello(t *testing.T) *Frame {
	t.Helper()

	f := NewFrame()
	f.Type = TypeHAProxyHello
	f.StreamID = 0
	f.FrameID = 0
	f.KV.Add("supported-versions", "2.0")
	f.KV.Add("max-frame-size", uint32(16384))

	return f
}
