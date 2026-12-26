// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package spop_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/headers"
	"github.com/go-spop/spop/spoptest"
)

// This sets headers of the response to the client: a redirect to the login page with a
// cookie if there is no session, and a new cookie if there is one.
//
// The address to return to after the login has the Host of the request in it. That is
// only safe because the configuration rejects a Host that isn't known. Without that,
// anyone could make a link that leads somewhere else after the login.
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
//	    http-request return status 302 if { var(txn.auth.login) -m bool }
//	    http-request deny deny_status 401 unless { var(txn.auth.allow) -m bool }
//
//	    # These rules also apply to the redirect and to the errors above. A cache must
//	    # not give the cookies of one client to another.
//	    http-after-response set-header Cache-Control "private, no-store"
//	    http-after-response add-headers-bin var(txn.auth.response_headers)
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
// Use "add-headers-bin" for Set-Cookie, since "set-headers-bin" only keeps the last of
// several, and also removes the cookies of the backend.
//
// HAProxy itself answers 400 if there are two Host headers that differ, if the target
// of an HTTP/1 request has another host than the header, and if either has characters
// that a host can't have. That is not so with "option
// accept-unsafe-violations-in-http-request", which must not be used here. In HTTP/2 it
// replaces Host with :authority if a request has both, without an error, so that only
// one is left.
//
// This needs HAProxy 3.4. Before that, set a variable for each header and use
// "set-header" and "add-header", as in examples/auth/haproxy-3.3.cfg.
func Example_clientResponseHeaders() {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println(err)

		return
	}

	a := spop.NewAgent(setResponseHeaders)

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

	data, err := headers.Headers{{Name: "Cookie", Value: "session=expired"}}.MarshalBinary()
	if err != nil {
		fmt.Println(err)

		return
	}

	var messages spop.Messages

	check := messages.Add("check-request")
	check.Args.Add("host", "app.example.com")
	check.Args.Add("path", "/a?b=c")
	check.Args.Add("headers", data)

	actions, err := haproxy.Send(ctx, 1, 1, messages)
	if err != nil {
		fmt.Println(err)

		return
	}

	for _, a := range actions {
		data, ok := a.Value.Binary()
		if !ok {
			fmt.Println(a.Name, a.Value)

			continue
		}

		list, err := headers.Parse(data)
		if err != nil {
			fmt.Println(err)

			return
		}

		for _, header := range list {
			fmt.Printf("%s %s: %s\n", a.Name, header.Name, header.Value)
		}
	}

	// Output:
	// login true
	// response_headers Location: https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com%2Fa%3Fb%3Dc
	// response_headers Set-Cookie: session=; Max-Age=0; Path=/; Secure; HttpOnly; SameSite=Lax
}

// setResponseHeaders sets txn.auth.login or txn.auth.allow, and the headers of the
// response in txn.auth.response_headers.
func setResponseHeaders(_ context.Context, req *spop.Request) error {
	m, ok := req.Messages.Get("check-request")
	if !ok {
		return errors.New("no check-request message")
	}

	host, _ := m.Args.GetAs[string]("host")
	path, _ := m.Args.GetAs[string]("path")

	data, err := m.Args.GetAs[[]byte]("headers")
	if err != nil {
		return err
	}

	list, err := headers.Parse(data)
	if err != nil {
		return err
	}

	var response headers.Headers

	result := "login"

	r := http.Request{Header: list.HTTP()}
	if cookie, err := r.Cookie("session"); err == nil && cookie.Value == "john-secret" {
		result = "allow"

		response.Add("Set-Cookie", "session=john-secret; Max-Age=3600; Path=/; Secure; HttpOnly; SameSite=Lax")
	} else {
		// Query escaping also takes care of line breaks and other special characters.
		target := url.QueryEscape(fmt.Sprintf("https://%s%s", host, path))

		response.Add("Location", "https://auth.example.com/?rd="+target)
		response.Add("Set-Cookie", "session=; Max-Age=0; Path=/; Secure; HttpOnly; SameSite=Lax")
	}

	encoded, err := response.MarshalBinary()
	if err != nil {
		return err
	}

	req.Actions.SetVar(spop.ScopeTransaction, result, true)
	req.Actions.SetVar(spop.ScopeTransaction, "response_headers", encoded)

	return nil
}
