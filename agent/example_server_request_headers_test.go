// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package agent_test

import (
	"context"
	"fmt"
	"net"
	"net/http"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/agent"
	"github.com/go-spop/spop/client"
	"github.com/go-spop/spop/headers"
	"github.com/go-spop/spop/logger"
	"github.com/go-spop/spop/message"
	"github.com/go-spop/spop/request"
)

// This sets headers of the request to the backend, which say who the user is, and
// removes the session, which the backend has no use for.
//
// The backend trusts these headers, so nobody else may be able to set them. The
// configuration removes all that begin with "Remote-" before it asks the agent, also
// those that the agent doesn't set, and rejects names that a backend could take for
// one of them. The backend must not be reachable except through HAProxy.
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
//	    http-request del-headers-bin var(txn.auth.request_remove)
//	    http-request set-headers-bin var(txn.auth.request_headers)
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
// This needs HAProxy 3.4. Before that, set a variable for each header and use
// "set-header", as in examples/auth/haproxy-3.3.cfg.
func Example_serverRequestHeaders() {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println(err)

		return
	}

	a := agent.New(setRequestHeaders, logger.NewDefaultLog())

	go func() { _ = a.Serve(listener) }()

	defer func() { _ = a.Shutdown(context.Background()) }()

	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		fmt.Println(err)

		return
	}
	defer conn.Close()

	// This takes the place of HAProxy.
	haproxy := client.NewClient(conn)
	if err := haproxy.Init(); err != nil {
		fmt.Println(err)

		return
	}

	data, err := headers.Headers{{Name: "Cookie", Value: "session=john-secret"}}.Bytes()
	if err != nil {
		fmt.Println(err)

		return
	}

	messages := message.NewMessages()
	check := messages.Add("check-request")
	check.KV.Add("host", "app.example.com")
	check.KV.Add("path", "/")
	check.KV.Add("headers", data)

	actions, err := haproxy.Send(1, 1, messages)
	if err != nil {
		fmt.Println(err)

		return
	}

	for _, a := range actions {
		// The names in request_remove are not a list of headers with values.
		if a.Name != "request_headers" {
			continue
		}

		list, err := headers.Parse(a.Value.([]byte))
		if err != nil {
			fmt.Println(err)

			return
		}

		for _, header := range list {
			fmt.Printf("%s: %s\n", header.Name, header.Value)
		}
	}

	// Output:
	// Remote-User: john
	// Remote-Groups: dev,ops
	// Remote-Email: john@example.com
}

// setRequestHeaders sets txn.auth.allow, and the headers for the backend in
// txn.auth.request_headers and txn.auth.request_remove.
func setRequestHeaders(_ context.Context, req *request.Request) {
	m, err := req.Messages.GetByName("check-request")
	if err != nil {
		return
	}

	value, _ := m.KV.Get("headers")

	data, ok := value.([]byte)
	if !ok {
		return
	}

	list, err := headers.Parse(data)
	if err != nil {
		return
	}

	r := http.Request{Header: list.HTTP()}

	cookie, err := r.Cookie("session")
	if err != nil || cookie.Value != "john-secret" {
		return
	}

	// Bytes returns an error for a name or value that would add another header.
	set, err := headers.Headers{
		{Name: "Remote-User", Value: "john"},
		{Name: "Remote-Groups", Value: "dev,ops"},
		{Name: "Remote-Email", Value: "john@example.com"},
	}.Bytes()
	if err != nil {
		return
	}

	// This removes all cookies. See examples/auth for how to keep the others.
	remove, err := headers.NamesBytes("Cookie", "Authorization")
	if err != nil {
		return
	}

	req.Actions.SetVar(action.ScopeTransaction, "allow", true)
	req.Actions.SetVar(action.ScopeTransaction, "request_headers", set)
	req.Actions.SetVar(action.ScopeTransaction, "request_remove", remove)

	// Without this, an answer that is too big would fail other requests too.
	if err := req.Check(); err != nil {
		req.Actions.Reset()
	}
}
