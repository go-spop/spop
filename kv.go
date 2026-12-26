// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"fmt"
	"iter"

	"github.com/go-spop/spop/internal/varint"
)

// acquireKV returns an empty list from the pool.
func acquireKV() *KV {
	return kvPool.Get()
}

// releaseKV returns kv to the pool. It must not be used afterwards.
func releaseKV(kv *KV) {
	kv.Reset()
	kvPool.Put(kv)
}

// kvEntry is a KV-NAME and its KV-VALUE.
type kvEntry struct {
	name  string
	value Value
}

// KV is a KV-LIST, in the order of the frame.
type KV struct {
	m []kvEntry
}

// NewKV returns an empty list.
func NewKV() *KV {
	kv := &KV{
		m: make([]kvEntry, 0),
	}

	return kv
}

// All returns an iterator over the names and values of the items, in the order of the
// frame.
func (kv *KV) All() iter.Seq2[string, Value] {
	return func(yield func(string, Value) bool) {
		for i := range kv.m {
			if !yield(kv.m[i].name, kv.m[i].value) {
				return
			}
		}
	}
}

// Len returns the number of items.
func (kv *KV) Len() int {
	return len(kv.m)
}

// Reset removes all items.
func (kv *KV) Reset() {
	kv.m = make([]kvEntry, 0)
}

// Add appends an item. The zero Value is one without a value, which is NULL.
func (kv *KV) Add[T Encodable](key string, value T) {
	kv.m = append(kv.m, kvEntry{key, ValueOf(value)})
}

// Get returns the value of the first item called key, and whether there is one.
// The value of an item that HAProxy had nothing to put in is NULL.
func (kv *KV) Get(key string) (Value, bool) {
	for i := range kv.m {
		if kv.m[i].name == key {
			return kv.m[i].value, true
		}
	}

	return Value{}, false
}

// GetAs returns the value of the first item called key, if it is a T. The error is
// ErrNotFound if there is no such item, and ErrType if its value is something else,
// which includes one that HAProxy had nothing to put in.
//
// An integer is a T if T can hold it, whichever of the four types HAProxy sent it as:
// GetAs[int64] takes an INT32, and GetAs[uint32] refuses a negative INT64.
//
//	path, err := m.Args.GetAs[string]("path")
func (kv *KV) GetAs[T Decoded](key string) (T, error) {
	var zero T

	item, found := kv.Get(key)
	if !found {
		return zero, fmt.Errorf("%w: %q", ErrNotFound, key)
	}

	value, ok := valueAs[T](item)
	if !ok {
		return zero, fmt.Errorf("%w: %q is %s, not %T", ErrType, key, describe(item), zero)
	}

	return value, nil
}

// AppendBinary appends the encoded list to dst. It implements
// [encoding.BinaryAppender].
func (kv *KV) AppendBinary(dst []byte) ([]byte, error) {
	var length [varint.MaxLen]byte

	for _, item := range kv.m {
		dst = append(dst, length[:varint.PutUvarint(length[:], uint64(len(item.name)))]...)
		dst = append(dst, item.name...)
		dst = appendTypedData(dst, item.value)
	}

	return dst, nil
}

// UnmarshalBinary adds the items of an encoded list that takes up all of buf. It
// implements [encoding.BinaryUnmarshaler].
func (kv *KV) UnmarshalBinary(buf []byte) error {
	var (
		key    string
		value  Value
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

		value, n, err = decodeTypedData(buf)
		if err != nil {
			return err
		}

		buf = buf[n:]

		kv.m = append(kv.m, kvEntry{key, value})
	}

	return nil
}

// unmarshalNB decodes a list of count items at the start of buf, and returns the
// number of bytes they took.
func (kv *KV) unmarshalNB(buf []byte, count int) (int, error) {
	var (
		key    string
		value  Value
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

		value, n, err = decodeTypedData(buf)
		if err != nil {
			return readBytes, err
		}

		buf = buf[n:]
		readBytes += n

		kv.m = append(kv.m, kvEntry{key, value})
	}

	return readBytes, nil
}
