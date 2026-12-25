// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package frame

import (
	"bytes"
	"io"
	"testing"
)

func TestFrameRead(t *testing.T) {
	r := bytes.NewBuffer(testFrame)
	f := NewFrame()

	err := f.Read(r)
	if err != nil {
		t.Fatal()
	}

	if f.FrameID != 1 {
		t.Fatal("wrong FrameID")
	}

	if f.StreamID != 542 {
		t.Fatal("wrong StreamID")
	}

	if f.Type != TypeNotify {
		t.Fatal("wrong type")
	}

	messages := *f.Messages
	if len(messages) != 1 {
		t.Fatal("wrong messages len")
	}

	host, found := messages[0].KV.Get("host")
	if !found {
		t.Fatal("host not found")
	}

	hostString, ok := host.(string)
	if !ok {
		t.Fatal("error convert host to string")
	}

	if hostString != "domain.example.com" {
		t.Fatal("wrong hostString")
	}
}

var testFrame = []byte(string(
	"\x00\x00\x00\x53" +
		"\x03" +
		"\x00\x00\x00\x01\xfe\x12\x01\x11\x67\x65\x74" +
		"\x2d\x69\x70\x2d\x72\x65\x70\x75\x74\x61\x74\x69\x6f\x6e\x04\x02" +
		"\x69\x70\x06\xc1\xc8\xe3\xde\x04" +
		"host" +
		"\x08\x12" +
		"domain.example.com" +
		"\x0d\x61\x75\x74\x68\x6f\x72\x69\x7a\x61\x74\x69\x6f\x6e\x00\x06" +
		"\x63\x6f\x6f\x6b\x69\x65\x00",
))

func BenchmarkFrameRead(b *testing.B) {
	readers := make([]io.Reader, b.N)

	for idx := range readers {
		readers[idx] = bytes.NewBuffer(testFrame)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		f := NewFrame()
		_ = f.Read(readers[i])
	}
}
