// SPDX-FileCopyrightText: 2019 Andrew Privalov
// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop

import (
	"bytes"
	"fmt"
	"iter"

	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/varint"
)

// Actions is the LIST-OF-ACTIONS of section 3.4: what a NOTIFY frame is answered
// with. An action is encoded when it is added, into the frame that has the answer.
//
// One that doesn't fit in what is left of that frame is not added, and neither is one
// with a scope that section 3.4 doesn't have. Nothing is added after that, and Err
// returns why. A request whose handler returns with such an error fails, as an answer
// with only some of the actions would not be what the handler meant.
//
// The zero value is a list with no limit, to call a handler with in a test.
//
// The buffer of a list is used again once the handler has returned. A handler must not
// keep a copy of its list, or use one after it was added to.
type Actions struct {
	// buf has the list after what is before it in the frame, which is start bytes.
	buf   []byte
	start int

	// limit is the most bytes that buf can have. Zero is no limit.
	limit int

	count int
	err   error

	// base is how many bytes of buf stay with Reset, and baseCount how many actions
	// those have: none, or the variable for errors that an error handler finds.
	base      int
	baseCount int

	// keep is the name of a variable of the transaction that can be set, but not
	// unset. It is for the error handler, which can't take back that there was one.
	keep string
}

// newActions returns the list for the ACK of that stream and frame, which is at most
// limit bytes after its FRAME-LENGTH. The frame is appended to buf.
func newActions(buf []byte, id notify, limit uint32) Actions {
	buf = frame.AppendHeader(buf[:0], frame.TypeAgentAck, id.streamID, id.frameID)

	return Actions{buf: buf, start: len(buf), base: len(buf), limit: len(buf) - int(frame.Length(buf)) + int(limit)}
}

// SetVar adds an action that sets the variable name to value, which ValueOf makes a
// Value of. A value that is NULL unsets the variable.
func (a *Actions) SetVar[T Encodable](scope Scope, name string, value T) {
	a.add(ActionSetVar, scope, name, ValueOf(value))
}

// UnsetVar adds an action that unsets the variable name.
func (a *Actions) UnsetVar(scope Scope, name string) {
	a.add(ActionUnsetVar, scope, name, Value{})
}

// Err returns why an action was not added, which is ErrFrameTooBig if the answer
// would be larger than what the connection agreed on. It is nil if all were.
func (a *Actions) Err() error {
	return a.err
}

// Len returns the number of actions.
func (a *Actions) Len() int {
	return a.count
}

// Reset removes all actions, and the error of one that was not added. For an
// [ErrorHandler] the variable for errors stays.
func (a *Actions) Reset() {
	a.buf = a.buf[:a.base]
	a.count = a.baseCount
	a.err = nil
}

// All returns an iterator over the actions, in the order they were added.
func (a *Actions) All() iter.Seq[Action] {
	return func(yield func(Action) bool) {
		for buf := a.buf[a.start:]; len(buf) > 0; {
			action, n, err := decodeAction(buf)
			if err != nil || !yield(action) {
				return
			}

			buf = buf[n:]
		}
	}
}

// AppendBinary appends the actions to buf as a LIST-OF-ACTIONS. It implements
// [encoding.BinaryAppender].
func (a *Actions) AppendBinary(buf []byte) ([]byte, error) {
	return append(buf, a.buf[a.start:]...), nil
}

// UnmarshalBinary replaces the actions with those of a LIST-OF-ACTIONS, of which
// nothing is kept, as Reset and adding each of them does. It implements
// [encoding.BinaryUnmarshaler].
//
// Section 3.4 gives the list no item count, so entries are read back to back
// until the buffer is exhausted, exactly as they are written. Every length
// the peer declares is checked against what is left before it is used: the
// payload is peer-chosen, so a truncated or oversized field is malformed input
// rather than a slice expression to trust.
func (a *Actions) UnmarshalBinary(buf []byte) error {
	var actions []Action

	for len(buf) > 0 {
		action, n, err := decodeAction(buf)
		if err != nil {
			return err
		}

		actions = append(actions, action)
		buf = buf[n:]
	}

	a.Reset()

	for _, action := range actions {
		a.add(action.Type, action.Scope, action.Name, action.Value)
	}

	return a.err
}

// add encodes an action, unless one was not added before.
func (a *Actions) add(action ActionType, scope Scope, name string, value Value) {
	if a.err != nil {
		return
	}

	if !scope.valid() {
		a.err = fmt.Errorf("%w: unknown scope %d", ErrMalformedAction, scope)

		return
	}

	// To set a variable to NULL unsets it as well.
	if a.keep != "" && a.keep == name && scope == ScopeTransaction && value.IsNull() {
		return
	}

	size := len(a.buf)

	if action == ActionSetVar {
		a.buf = append(a.buf, byte(ActionSetVar), nbVarsSetVar, byte(scope))
	} else {
		a.buf = append(a.buf, byte(ActionUnsetVar), nbVarsUnsetVar, byte(scope))
	}

	a.buf = varint.AppendUvarint(a.buf, uint64(len(name)))
	a.buf = append(a.buf, name...)

	// ACTION-UNSET-VAR has no value field: its NB-ARGS of 2 governs the scope
	// and the name and nothing more. LIST-OF-ACTIONS has no item count, so a
	// trailing byte here is read as the next entry's ACTION-TYPE.
	if action == ActionSetVar {
		a.buf = appendTypedData(a.buf, value)
	}

	if a.limit > 0 && len(a.buf) > a.limit {
		a.err = fmt.Errorf("%w: the answer has %d bytes with %q, which exceeds the %d byte maximum", frame.ErrFrameTooBig, len(a.buf)-a.prefix(), name, a.limit-a.prefix())
		a.buf = a.buf[:size]

		return
	}

	a.count++
}

// prefix returns how many bytes of buf don't count for the FRAME-LENGTH, which is that
// field itself if the list is in a frame.
func (a *Actions) prefix() int {
	if a.start == 0 {
		return 0
	}

	return len(a.buf[:a.start]) - int(frame.Length(a.buf[:a.start]))
}

// protect has what is in the list stay with Reset, and the variable name of the
// transaction not be unset. It returns the list as it is now, for adopt.
func (a *Actions) protect(name string) Actions {
	a.keep, a.base, a.baseCount = name, len(a.buf), a.count

	own := *a
	own.buf = bytes.Clone(a.buf)

	return own
}

// adopt is for when a handler has returned, which can have put another list in the
// place of the one it was given: own is that one, before it was. The actions are then
// moved to a list with the frame, the limit and what is protected of own. It returns
// why an action is missing, as Err does.
func (a *Actions) adopt(own Actions) error {
	if a.start == own.start && a.base == own.base && a.limit == own.limit && a.keep == own.keep && bytes.Equal(a.buf[:a.base], own.buf[:own.base]) {
		return a.err
	}

	other := *a

	*a = own
	a.buf = bytes.Clone(own.buf[:own.base])

	if other.err != nil {
		a.err = other.err

		return a.err
	}

	return a.UnmarshalBinary(other.buf[other.start:])
}

// ack returns the frame with the answer, and leaves the list empty. The writer owns
// the frame from here and uses its buffer again, so a handler that keeps its request
// and adds to it later must not reach it.
func (a *Actions) ack() []byte {
	buf := a.buf

	*a = Actions{}

	frame.SetLength(buf)

	return buf
}
