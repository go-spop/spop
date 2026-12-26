// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package logtest

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRecorder(t *testing.T) {
	var r Recorder

	assert.Empty(t, r.Lines())

	log := r.Logger().With("remote", "pipe")

	log.Error("request failed", "error", errors.New("a\nb"))
	log.Warn("close connection")
	log.Debug("not recorded")

	assert.Equal(t, []string{
		`level=ERROR msg="request failed" remote=pipe error="a\nb"`,
		`level=WARN msg="close connection" remote=pipe`,
	}, r.Lines())
}
