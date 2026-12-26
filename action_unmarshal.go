// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"fmt"

	"github.com/go-spop/spop/internal/varint"
)

// decodeAction returns the action at the start of a LIST-OF-ACTIONS, and the number
// of bytes that it has. Nothing of buf is kept.
func decodeAction(buf []byte) (a Action, n int, err error) {
	size := len(buf)

	if size == 0 {
		return a, 0, fmt.Errorf("%w: missing ACTION-TYPE", ErrMalformedAction)
	}

	a.Type = ActionType(buf[0])
	buf = buf[1:]

	var wantArgs byte

	switch a.Type {
	case ActionSetVar:
		wantArgs = nbVarsSetVar
	case ActionUnsetVar:
		wantArgs = nbVarsUnsetVar
	default:
		return a, 0, fmt.Errorf("%w: unknown action type %d", ErrMalformedAction, a.Type)
	}

	if len(buf) == 0 {
		return a, 0, fmt.Errorf("%w: missing NB-ARGS", ErrMalformedAction)
	}

	if buf[0] != wantArgs {
		return a, 0, fmt.Errorf("%w: action type %d takes %d arguments, got %d", ErrMalformedAction, a.Type, wantArgs, buf[0])
	}

	buf = buf[1:]

	if len(buf) == 0 {
		return a, 0, fmt.Errorf("%w: missing VAR-SCOPE", ErrMalformedAction)
	}

	if a.Scope = Scope(buf[0]); !a.Scope.valid() {
		return a, 0, fmt.Errorf("%w: unknown scope %d", ErrMalformedAction, a.Scope)
	}

	buf = buf[1:]

	// VAR-NAME is a bare length-prefixed string, not a TYPED-DATA one, which is
	// what section 3.4's <STRING> means here.
	nameLen, read := varint.Uvarint(buf)
	if read < 0 {
		return a, 0, fmt.Errorf("%w: truncated VAR-NAME length", ErrMalformedAction)
	}

	buf = buf[read:]

	if uint64(len(buf)) < nameLen {
		return a, 0, fmt.Errorf("%w: VAR-NAME of %d bytes exceeds the %d remaining", ErrMalformedAction, nameLen, len(buf))
	}

	a.Name = string(buf[:nameLen])
	buf = buf[nameLen:]

	if a.Type == ActionUnsetVar {
		return a, size - len(buf), nil
	}

	value, read, err := decodeTypedData(buf)
	if err != nil {
		return a, 0, fmt.Errorf("%w: VAR-VALUE: %w", ErrMalformedAction, err)
	}

	a.Value = value

	return a, size - len(buf) + read, nil
}
