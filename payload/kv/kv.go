// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package kv

import (
	"fmt"

	"github.com/go-spop/spop/typeddata"
	"github.com/go-spop/spop/varint"
)

// AcquireKV returns an empty list from the pool.
func AcquireKV() *KV {
	return kvPool.Get()
}

// ReleaseKV returns kv to the pool. It must not be used afterwards.
func ReleaseKV(kv *KV) {
	kv.Reset()
	kvPool.Put(kv)
}

// Item is a KV-NAME and its KV-VALUE.
type Item struct {
	Name  string
	Value any
}

// KV is a KV-LIST, in the order of the frame.
type KV struct {
	m []Item
}

// NewKV returns an empty list.
func NewKV() *KV {
	kv := &KV{
		m: make([]Item, 0),
	}

	return kv
}

// Data returns the items.
func (kv *KV) Data() []Item {
	return kv.m
}

// Reset removes all items.
func (kv *KV) Reset() {
	kv.m = make([]Item, 0)
}

// Add appends an item.
func (kv *KV) Add(key string, value any) {
	kv.m = append(kv.m, Item{key, value})
}

// Get returns the value of the first item called key, and whether there is one.
// The value of an item that HAProxy had nothing to put in is nil.
func (kv *KV) Get(key string) (any, bool) {
	for i := range kv.m {
		if kv.m[i].Name == key {
			return kv.m[i].Value, true
		}
	}

	return nil, false
}

// GetAs returns the value of the first item called key, if it is a T. The error is
// ErrNotFound if there is no such item, and ErrType if its value is something else,
// which includes one that HAProxy had nothing to put in.
//
//	path, err := m.KV.GetAs[string]("path")
func (kv *KV) GetAs[T typeddata.Decoded](key string) (T, error) {
	var zero T

	item, found := kv.Get(key)
	if !found {
		return zero, fmt.Errorf("%w: %q", ErrNotFound, key)
	}

	value, ok := item.(T)
	if !ok {
		return zero, fmt.Errorf("%w: %q is %T, not %T", ErrType, key, item, zero)
	}

	return value, nil
}

// AppendBinary appends the encoded list to dst. It implements
// [encoding.BinaryAppender].
func (kv *KV) AppendBinary(dst []byte) ([]byte, error) {
	var (
		length [varint.MaxLen]byte
		err    error
	)

	for _, item := range kv.m {
		dst = append(dst, length[:varint.PutUvarint(length[:], uint64(len(item.Name)))]...)
		dst = append(dst, item.Name...)

		if dst, _, err = typeddata.Encode(item.Value, dst); err != nil {
			return nil, err
		}
	}

	return dst, nil
}

// UnmarshalBinary adds the items of an encoded list that takes up all of buf. It
// implements [encoding.BinaryUnmarshaler].
func (kv *KV) UnmarshalBinary(buf []byte) error {
	var (
		key    string
		value  any
		n      int
		err    error
		keyLen uint64
	)

	for len(buf) != 0 {
		keyLen, n = varint.Uvarint(buf)
		if n < 0 {
			return fmt.Errorf("error unmarshal KV, truncated key length varint")
		}

		buf = buf[n:]
		if uint64(len(buf)) < keyLen {
			return fmt.Errorf("error unmarshal KV, wrong buf len. Expect %d, got %d", keyLen, len(buf))
		}

		key = string(buf[:keyLen])
		buf = buf[keyLen:]

		value, n, err = typeddata.Decode(buf)
		if err != nil {
			return err
		}

		buf = buf[n:]

		kv.m = append(kv.m, Item{key, value})
	}

	return nil
}

// UnmarshalNB decodes a list of count items at the start of buf, and returns the
// number of bytes they took.
func (kv *KV) UnmarshalNB(buf []byte, count int) (int, error) {
	var (
		key    string
		value  any
		n      int
		err    error
		keyLen uint64
	)

	var readBytes int

	for range count {
		if len(buf) == 0 {
			return readBytes, fmt.Errorf("buffer unexpectly end")
		}

		keyLen, n = varint.Uvarint(buf)
		if n < 0 {
			return readBytes, fmt.Errorf("error unmarshal KV, truncated key length varint")
		}

		buf = buf[n:]

		readBytes += n
		if uint64(len(buf)) < keyLen {
			return readBytes, fmt.Errorf("error unmarshal KV, wrong buf len. Expect %d, got %d", keyLen, len(buf))
		}

		key = string(buf[:keyLen])
		buf = buf[keyLen:]
		readBytes += len(key)

		value, n, err = typeddata.Decode(buf)
		if err != nil {
			return readBytes, err
		}

		buf = buf[n:]
		readBytes += n

		kv.m = append(kv.m, Item{key, value})
	}

	return readBytes, nil
}
