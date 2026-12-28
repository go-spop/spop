// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package haproxy

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sync"
)

var root = filepath.Join("..", "..", "..")

var images = []struct{ version, name string }{
	{"2.8", "haproxy:2.8.34@sha256:ed00bd03b843df532fd6d7664d81890d6d61e57c7b0b54832e929584755961cf"},
	{"3.0", "haproxy:3.0.33@sha256:373cf9824183abde2c1410401257b4ed332dbdc1361e158081de3894c57c27c5"},
	{"3.2", "haproxy:3.2.29@sha256:c7c13243c8cc6793365e823506234e8d03857faa12eef4bedc1ae0cfc0da81a8"},
	{"3.3", "haproxy:3.3.20@sha256:4eaa71e8c3feb41ebbe8e947e54b9277124e909666e58134606b4b24744d5e9c"},
	{"3.4", "haproxy:3.4.10@sha256:8d21e6334057c422ccebaed3d02a5c477569fa7bb2580c5d44185c07dd358bad"},
	{"3.5", "haproxy:3.5.1@sha256:8d60bbe05933ed78b6608369fdb425d5344a486b2ecdda10bf407cf67b80c65a"},
}

const (
	appHost       = "app.example.com"
	authorization = "Authorization: Bearer john-token"

	godocMain = `
func main() {
	listener, err := net.Listen("tcp", os.Args[1])
	if err != nil {
		panic(err)
	}

	panic(spop.NewAgent(%s).Serve(listener))
}
`
)

var docker = sync.OnceValue(func() error {
	output, err := exec.Command("docker", "version", "--format", "{{.Server.Version}}").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, output)
	}

	return nil
})
