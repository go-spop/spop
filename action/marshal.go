// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package action

import (
	"fmt"

	"github.com/go-spop/spop/typeddata"
	"github.com/go-spop/spop/varint"
)

// AppendBinary appends the actions to buf as a LIST-OF-ACTIONS. It implements
// [encoding.BinaryAppender].
func (actions Actions) AppendBinary(buf []byte) ([]byte, error) {
	var err error

	for i := range actions {
		if buf, err = actions[i].AppendBinary(buf); err != nil {
			return nil, err
		}
	}

	return buf, nil
}

// AppendBinary appends the encoded action to buf. It implements
// [encoding.BinaryAppender].
func (action *Action) AppendBinary(buf []byte) ([]byte, error) {
	var nb byte

	switch action.Type {
	case TypeSetVar:
		nb = nbVarsSetVar
	case TypeUnsetVar:
		nb = nbVarsUnsetVar
	default:
		return nil, fmt.Errorf("unexpected action type: %v", action.Type)
	}

	buf = append(buf, byte(action.Type))
	buf = append(buf, nb)
	buf = append(buf, byte(action.Scope))

	var length [varint.MaxLen]byte

	buf = append(buf, length[:varint.PutUvarint(length[:], uint64(len(action.Name)))]...)
	buf = append(buf, action.Name...)

	// ACTION-UNSET-VAR has no value field: its NB-ARGS of 2 governs the scope
	// and the name and nothing more. LIST-OF-ACTIONS has no item count, so a
	// trailing byte here is read as the next entry's ACTION-TYPE.
	if action.Type == TypeUnsetVar {
		return buf, nil
	}

	buf, _, err := typeddata.Encode(action.Value, buf)
	if err != nil {
		return nil, err
	}

	return buf, nil
}
