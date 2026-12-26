// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spoptest

// Option changes the HAPROXY-HELLO frame (SPOE section 3.2.4).
type Option func(*hello)

type hello struct {
	versions     string
	maxFrameSize uint32
	capabilities string
	engineID     string
	healthcheck  bool
	anyInteger   bool
}

// WithSupportedVersions sets "supported-versions", which is 2.0 by default.
func WithSupportedVersions(versions string) Option {
	return func(h *hello) { h.versions = versions }
}

// WithMaxFrameSize sets "max-frame-size", which is 16384 by default. It can be more
// than spop.MaxFrameSize, to see what an agent makes of that, but the client doesn't
// read a larger frame whatever was agreed on.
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

// WithAnyInteger accepts a "max-frame-size" of the agent that is another type of
// integer than the UINT32 of SPOE section 3.2.5. HAProxy does so too.
//
// WARNING: this hides that the agent departs from the specification. Only use it with
// an agent that is known to need it, such as one made with criteo/haproxy-spoe-go.
func WithAnyInteger() Option {
	return func(h *hello) { h.anyInteger = true }
}
