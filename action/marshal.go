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

// Marshal appends the encoded action to buf.
func (action *Action) Marshal(buf []byte) ([]byte, error) {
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

	b := make([]byte, varint.MaxLen)
	n := varint.PutUvarint(b, uint64(len(action.Name)))

	buf = append(buf, b[:n]...)
	buf = append(buf, action.Name...)

	// ACTION-UNSET-VAR has no value field: its NB-ARGS of 2 governs the scope
	// and the name and nothing more. LIST-OF-ACTIONS has no item count, so a
	// trailing byte here is read as the next entry's ACTION-TYPE.
	if action.Type == TypeUnsetVar {
		return buf, nil
	}

	valueBuf, n, err := typeddata.Encode(action.Value, make([]byte, 0))
	if err != nil {
		return nil, err
	}

	buf = append(buf, valueBuf[:n]...)

	return buf, nil
}
