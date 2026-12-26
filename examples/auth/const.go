// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package main

import "time"

const (
	loginURL      = "https://auth.example.com/"
	shutdownGrace = 10 * time.Second
)

var sessions = map[string]user{
	"john-secret": {name: "john", groups: []string{"dev", "ops"}},
}
