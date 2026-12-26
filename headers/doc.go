// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Package headers reads and writes lists of HTTP headers in the binary form that
// HAProxy has for them, so that an agent can see all headers of a request or a
// response, and change any of them without their names being in the configuration
// of HAProxy.
//
// SPOP itself has no headers: a NOTIFY frame carries the arguments of a message,
// and an ACK frame sets variables. What connects the two to the headers is the
// configuration of HAProxy:
//
//	Headers from          Argument of the spoe-message    Event
//	the client            headers=req.hdrs_bin            on-frontend-http-request
//	the backend           headers=res.hdrs_bin            on-http-response
//
//	Headers to            Rule with the variable
//	the backend           http-request set-headers-bin var(txn.auth.request_headers)
//	the client            http-response add-headers-bin var(txn.auth.response_headers)
//
// A message with "event on-frontend-http-request" is sent before all http-request
// rules. To let the agent see the headers after those, use send-spoe-group. The
// examples of the package agent do.
//
// The form is described in the configuration manual of HAProxy, section 7.3.6,
// "req.hdrs_bin": pairs of strings, each with its length in front as a varint of
// SPOE section 3.1, and a pair of empty strings at the end.
//
// req.hdrs_bin and res.hdrs_bin are in all versions of HAProxy that have SPOE. The
// actions set-headers-bin, add-headers-bin and del-headers-bin need HAProxy 3.4.
// Before that, set a variable for each header and use set-header. ValidValue tells
// whether HAProxy will pass on such a value unchanged.
package headers
