// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/headers"
	"github.com/go-spop/spop/spoptest"
)

// This reads the headers that the client sent, and allows or denies the request. All
// headers are in one argument of the message, so the configuration doesn't have to
// name them.
//
// The agent has to see the same request as the backend, or a client can have one
// request checked and another one served. So the rules of this configuration reject
// what can be read in two ways, and only then ask the agent. That takes
// "send-spoe-group": a message with "event on-frontend-http-request" is sent before
// any "http-request" rule, with the Host and X-Forwarded headers just as the client
// wrote them.
//
//	defaults
//	    mode http
//	    timeout connect 5s
//	    timeout client 30s
//	    timeout server 30s
//
//	frontend web
//	    bind :443 ssl crt /etc/haproxy/certs/ alpn h2,http/1.1 strict-sni
//	    default_backend app
//	    filter spoe engine auth config /etc/haproxy/spoe.cfg
//
//	    # One Host, which is known, and is the one that the TLS connection is for.
//	    http-request deny deny_status 400 unless { req.fhdr_cnt(host) eq 1 }
//	    http-request set-var(txn.host) req.fhdr(host),lower,regsub(:443$,)
//	    http-request deny deny_status 421 unless { var(txn.host) -m str app.example.com wiki.example.com }
//	    http-request deny deny_status 421 unless { ssl_fc_sni,lower,strcmp(txn.host) eq 0 }
//	    http-request set-header Host %[var(txn.host)]
//
//	    # Some backends read Remote_User as Remote-User, and some remove the headers
//	    # that Connection lists.
//	    http-request deny deny_status 400 if { req.hdr_names -m sub _ }
//	    http-request deny deny_status 400 if { req.hdr(connection) -i -m beg remote- x-forwarded- }
//
//	    # Paths that the agent and the backend could read differently.
//	    http-request deny deny_status 400 if { path -i -m reg '/\.\.?(/|$)|//|%2e|%2f|%5c|\\' }
//
//	    # Only HAProxy and the agent set these.
//	    http-request del-header remote- -m beg
//	    http-request del-header ^(x-forwarded-.*|forwarded|x-real-ip|x-original-url|x-rewrite-url)$ -m reg
//	    http-request set-header X-Forwarded-For %[src]
//	    http-request set-header X-Forwarded-Proto https
//	    http-request set-header X-Forwarded-Host %[var(txn.host)]
//
//	    # The agent is asked here, after all of the above.
//	    http-request send-spoe-group auth check
//	    http-request deny deny_status 503 if { var(txn.auth.error) -m found }
//	    http-request deny deny_status 401 unless { var(txn.auth.allow) -m bool }
//
//	backend app
//	    server app 127.0.0.1:3000
//
//	backend spoe-auth
//	    mode spop
//	    timeout server 1m
//	    server agent 127.0.0.1:9000
//
// This is /etc/haproxy/spoe.cfg:
//
//	[auth]
//	spoe-agent auth
//	    groups check
//	    option var-prefix auth
//	    option set-on-error error
//	    timeout processing 500ms
//	    use-backend spoe-auth
//
//	spoe-message check-request
//	    args host=var(txn.host) path=pathq headers=req.hdrs_bin
//
//	spoe-group check
//	    messages check-request
//
// HAProxy itself answers 400 if there are two Host headers that differ, if the target
// of an HTTP/1 request has another host than the header, and if either has characters
// that a host can't have. That is not so with "option
// accept-unsafe-violations-in-http-request", which must not be used here. In HTTP/2 it
// replaces Host with :authority if a request has both, without an error, so that only
// one is left.
//
// If HAProxy is behind another proxy, keep the X-Forwarded headers only if they come
// from its address, by adding a condition such as "unless { src 192.0.2.10 }" to the
// rules that remove and set them. Never add one to the rule that removes "Remote-".
//
// The rule for paths is an extra filter, and can't know all the ways in which a backend
// reads one. So allow the paths that need no login, instead of denying those that do.
// HAProxy 3.5 has a notice about this when it starts.
//
// This works with HAProxy 2.8 and newer. Before 3.1, the backend of the agent needs
// "mode tcp", and the spoe-agent needs "timeout hello" and "timeout idle".
func Example_clientRequestHeaders() {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println(err)

		return
	}

	a := spop.NewAgent(readClientHeaders)

	go func() { _ = a.Serve(listener) }()

	defer func() { _ = a.Shutdown(context.Background()) }()

	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		fmt.Println(err)

		return
	}
	defer conn.Close()

	// As HAProxy has a "timeout processing".
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// This takes the place of HAProxy.
	haproxy := spoptest.NewClient(conn)
	if err := haproxy.Hello(ctx); err != nil {
		fmt.Println(err)

		return
	}

	for _, list := range []headers.Headers{
		{{Name: "Authorization", Value: "Bearer john-token"}},
		{{Name: "Authorization", Value: "Bearer other"}},
		{{Name: "Authorization", Value: "Bearer john-token"}, {Name: "Authorization", Value: "Bearer other"}},
	} {
		data, err := list.MarshalBinary()
		if err != nil {
			fmt.Println(err)

			return
		}

		var messages spop.Messages

		check := messages.Add("check-request")
		check.Args.Add("host", "app.example.com")
		check.Args.Add("path", "/")
		check.Args.Add("headers", data)

		actions, err := haproxy.Send(ctx, 1, 1, messages)
		if err != nil {
			fmt.Println(err)

			return
		}

		fmt.Println(len(actions) == 1 && actions[0].Value.Equal(spop.ValueOf(true)))
	}

	// Output:
	// true
	// false
	// false
}

// readClientHeaders sets txn.auth.allow if the request has the token of someone who
// can use this host. In any other case it sets nothing, and HAProxy denies the request.
func readClientHeaders(_ context.Context, req *spop.Request) error {
	m, ok := req.Messages.Get("check-request")
	if !ok {
		return errors.New("no check-request message")
	}

	host, _ := m.Args.GetAs[string]("host")

	data, err := m.Args.GetAs[[]byte]("headers")
	if err != nil {
		return err
	}

	// An incomplete list is an error too. What is missing could be what matters.
	list, err := headers.Parse(data)
	if err != nil {
		return err
	}

	// The backend could use another one than the agent if there are two.
	authorization := list.Values("Authorization")
	if len(authorization) != 1 {
		return nil
	}

	if authorization[0] == "Bearer john-token" && host == "app.example.com" {
		req.Actions.SetVar(spop.ScopeTransaction, "allow", true)
	}

	return nil
}
