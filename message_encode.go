// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"fmt"

	"github.com/go-spop/spop/internal/varint"
)

// AppendBinary appends the messages to buf as a LIST-OF-MESSAGES (section 3.2). It
// implements [encoding.BinaryAppender].
func (m *Messages) AppendBinary(buf []byte) ([]byte, error) {
	for _, message := range *m {
		args := len(message.KV.Data())
		if args > maxArgs {
			return nil, fmt.Errorf("%w: %q has %d", ErrTooManyArguments, message.Name, args)
		}

		var length [varint.MaxLen]byte

		buf = append(buf, length[:varint.PutUvarint(length[:], uint64(len(message.Name)))]...)
		buf = append(buf, message.Name...)
		buf = append(buf, byte(args))

		var err error

		if buf, err = message.KV.AppendBinary(buf); err != nil {
			return nil, err
		}
	}

	return buf, nil
}
