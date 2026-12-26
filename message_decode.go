// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"fmt"

	"github.com/go-spop/spop/internal/varint"
)

// UnmarshalBinary appends the messages of a LIST-OF-MESSAGES to the list. It
// implements [encoding.BinaryUnmarshaler].
func (m *Messages) UnmarshalBinary(buf []byte) error {
	for len(buf) != 0 {
		message := acquireMessage()

		messageNameLen, n := varint.Uvarint(buf)
		if n < 0 {
			releaseMessage(message)
			return fmt.Errorf("error decode message, truncated name length varint")
		}

		buf = buf[n:]
		if uint64(len(buf)) < messageNameLen {
			releaseMessage(message)
			return fmt.Errorf("error decode message, name length %d exceeds %d remaining bytes", messageNameLen, len(buf))
		}

		message.Name = string(buf[:messageNameLen])
		buf = buf[messageNameLen:]

		if len(buf) == 0 {
			releaseMessage(message)
			return fmt.Errorf("error decode message %q, missing NB-ARGS byte", message.Name)
		}

		nbArgs := int(buf[0])
		buf = buf[1:]

		n, err := message.Args.unmarshalNB(buf, nbArgs)
		if err != nil {
			releaseMessage(message)
			return err
		}

		buf = buf[n:]

		*m = append(*m, message)
	}

	return nil
}
