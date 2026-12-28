// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Package spop implements an SPOA: a Stream Processing Offload Agent, which HAProxy asks about its streams with the
// SPOP protocol. HAProxy sends what it knows about a request or a connection, and the agent answers with variables that
// the rules of HAProxy can use.
//
// An [Agent] calls a [Handler] for each question, which is a [Request] with the messages of HAProxy and the actions to
// answer with. A [Mux] is a handler that calls a function for each message by its name. [Agent.Shutdown] stops the
// agent without losing the questions that wait for an answer.
//
// Package headers reads and writes lists of HTTP headers, and package spoptest is the HAProxy side of the protocol, to
// test an agent with.
//
// # Deny by default
//
// HAProxy lets requests through when an agent is down, slow, or fails, unless its configuration denies what the agent
// hasn't allowed:
//
//	http-request send-spoe-group auth check-request
//	http-request deny deny_status 403 unless { var(txn.auth.allow) -m bool }
//
// A rule that only denies when there is an error isn't enough, as it lets an answer without the variable through.
//
// # Errors
//
// An error of a handler only affects the request it is for, and so does a panic, which is a [PanicError]. The agent
// logs it, and sets the variable "error" instead of those of the handler, as "option set-on-error error" of HAProxy
// does. See [WithErrorVariable] for its name and values, and [WithErrorHandler] to add to it.
//
// # Limits and timeouts
//
//   - [WithHandshakeTimeout] and [WithWriteTimeout] are on by default, and only end a connection that has stalled.
//   - [WithHandlerTimeout] and [WithIdleTimeout] are off by default.
//   - [WithMaxInFlight] is how many requests a connection can have at once, and [WithMaxConnections] is how many
//     connections there can be.
//   - [WithMaxFrameSize] is the largest frame that the agent agrees to.
//
// # Requests that can be read in two ways
//
// If the agent and the backend don't read a request in the same way, a client can have one checked and another one
// served. The configurations of the examples don't let these through, and tests with HAProxy make sure of it. These
// have a rule in the configuration:
//
//   - A Host that is missing, unknown or has another port is a 400 or 421, and one of another site than the TLS
//     connection is for is a 421.
//   - X-Forwarded headers, Forwarded, X-Real-IP and X-Original-URL from the client are removed, and HAProxy sets some.
//   - Remote headers from the client, such as Remote-User, are removed, and then set by the agent.
//   - Remote_User, which some backends read as Remote-User, is a 400.
//   - "Connection: Remote-User", which makes some backends remove that header, is a 400.
//   - "/../", "//", "\" and their encoded forms in the path are a 400.
//
// HAProxy does this itself:
//
//   - Two Host headers that differ, and a user, a list or a path in Host, are a 400.
//   - An HTTP/1 target with another host than Host is a 400.
//   - If :authority differs from Host, :authority is used for both.
//
// The examples ask the agent with "send-spoe-group", after these rules. A message with "event on-frontend-http-request"
// would be sent before them.
package spop
