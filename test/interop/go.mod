// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

module github.com/go-spop/spop/test/interop

go 1.27.0

toolchain go1.27.5

replace github.com/go-spop/spop => ../..

require (
	github.com/criteo/haproxy-spoe-go v1.0.8
	github.com/dropmorepackets/haproxy-go v0.2.0
	github.com/go-spop/spop v0.0.0-00010101000000-000000000000
	github.com/negasus/haproxy-spoe-go v1.1.0
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/libp2p/go-buffer-pool v0.1.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/sirupsen/logrus v1.10.2 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)
