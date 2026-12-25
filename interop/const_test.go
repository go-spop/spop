//go:build interop

// SPDX-FileCopyrightText: 2026 The go-spop Authors
//
// SPDX-License-Identifier: MIT

package interop

import (
	"errors"
	"sync"
)

const (
	firstPort = 20000
	lastPort  = 32000
)

var ports sync.Map

var defaultVersions = []string{"2.8", "3.0", "3.2", "3.3", "3.4", "3.5"}

var errAny = errors.New("any")

const (
	appHost       = "app.example.com"
	authorization = "Authorization: Bearer john-token"

	godocMain = `
func main() {
	listener, err := net.Listen("tcp", os.Args[1])
	if err != nil {
		panic(err)
	}

	panic(agent.New(%s, logger.NewDefaultLog()).Serve(listener))
}
`
)
