// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package message

import (
	"fmt"

	"github.com/go-spop/spop/varint"
)

// Encode appends the messages to buf as a LIST-OF-MESSAGES (section 3.2).
func (m *Messages) Encode(buf []byte) ([]byte, error) {
	for _, message := range *m {
		args := len(message.KV.Data())
		if args > maxArgs {
			return nil, fmt.Errorf("%w: %q has %d", ErrTooManyArguments, message.Name, args)
		}

		var length [varint.MaxLen]byte

		buf = append(buf, length[:varint.PutUvarint(length[:], uint64(len(message.Name)))]...)
		buf = append(buf, message.Name...)
		buf = append(buf, byte(args))

		list, err := message.KV.Bytes()
		if err != nil {
			return nil, err
		}

		buf = append(buf, list...)
	}

	return buf, nil
}
