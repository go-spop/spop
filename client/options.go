// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package client

// Option changes the HAPROXY-HELLO frame (SPOE section 3.2.4).
type Option func(*hello)

type hello struct {
	versions     string
	maxFrameSize uint32
	capabilities string
	engineID     string
	healthcheck  bool
}

// WithSupportedVersions sets "supported-versions", which is 2.0 by default.
func WithSupportedVersions(versions string) Option {
	return func(h *hello) { h.versions = versions }
}

// WithMaxFrameSize sets "max-frame-size", which is 16384 by default.
func WithMaxFrameSize(size uint32) Option {
	return func(h *hello) { h.maxFrameSize = size }
}

// WithCapabilities sets "capabilities", a list separated by commas that is empty by
// default. HAProxy sends "pipelining", and some agents insist on that.
func WithCapabilities(capabilities string) Option {
	return func(h *hello) { h.capabilities = capabilities }
}

// WithEngineID adds "engine-id". It is optional in the specification, but HAProxy
// always sends it, and some agents insist on that.
func WithEngineID(id string) Option {
	return func(h *hello) { h.engineID = id }
}

// WithHealthcheck makes this a health check, after which the agent can close the
// connection.
func WithHealthcheck() Option {
	return func(h *hello) { h.healthcheck = true }
}
