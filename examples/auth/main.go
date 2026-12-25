// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Command auth is an authentication service for HAProxy. It knows one session, which
// is the cookie "session=john-secret".
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/agent"
	"github.com/go-spop/spop/headers"
	"github.com/go-spop/spop/logger"
	"github.com/go-spop/spop/message"
	"github.com/go-spop/spop/request"
)

type user struct {
	name   string
	groups []string
}

func main() {
	address := flag.String("listen", "127.0.0.1:9000", "address to listen on")

	flag.Parse()

	listener, err := net.Listen("tcp", *address)
	if err != nil {
		log.Fatal(err)
	}

	a := agent.New(handle, logger.NewDefaultLog())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	drained := make(chan struct{})

	go func() {
		defer close(drained)

		<-ctx.Done()

		grace, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()

		if err := a.Shutdown(grace); err != nil {
			log.Print(err)
		}
	}()

	if err := a.Serve(listener); err != nil && !errors.Is(err, agent.ErrShutdown) {
		log.Print(err)

		return
	}

	<-drained
}

// handle answers without any action if something is wrong. HAProxy then has no
// txn.auth.allow, and denies the request.
func handle(_ context.Context, req *request.Request) {
	var err error

	if m, missing := req.Messages.GetByName("check-request"); missing == nil {
		err = checkRequest(req, m)
	} else if m, missing := req.Messages.GetByName("check-response"); missing == nil {
		err = checkResponse(req, m)
	}

	if err == nil {
		// An answer that can't be sent would end the connection, and with it the other
		// requests that wait for an answer on it.
		err = req.Check()
	}

	if err != nil {
		log.Print(err)
		req.Actions.Reset()
	}
}

func checkRequest(req *request.Request, m *message.Message) error {
	list, err := arguments(m)
	if err != nil {
		return err
	}

	path, _ := m.KV.Get("path")

	target, ok := path.(string)
	if !ok {
		return errArgument
	}

	r := http.Request{Header: list.HTTP()}

	cookie, err := r.Cookie("session")
	if err != nil {
		req.Actions.SetVar(action.ScopeTransaction, "location", loginURL+"?rd="+url.QueryEscape(target))

		return nil
	}

	u, ok := sessions[cookie.Value]
	if !ok {
		req.Actions.SetVar(action.ScopeTransaction, "allow", false)

		return nil
	}

	groups := strings.Join(u.groups, ",")

	// The backend must not get the session, only the other cookies.
	cookies := without(list, "session")

	toBackend := headers.Headers{
		{Name: "Remote-User", Value: u.name},
		{Name: "Remote-Groups", Value: groups},
	}
	if cookies != "" {
		toBackend = append(toBackend, headers.Header{Name: "Cookie", Value: cookies})
	}

	set, err := toBackend.Bytes()
	if err != nil {
		return err
	}

	remove, err := headers.NamesBytes("Cookie")
	if err != nil {
		return err
	}

	req.Actions.SetVar(action.ScopeTransaction, "allow", true)
	req.Actions.SetVar(action.ScopeTransaction, "request_headers", set)
	req.Actions.SetVar(action.ScopeTransaction, "request_remove", remove)

	// Before HAProxy 3.4 the configuration names each header.
	req.Actions.SetVar(action.ScopeTransaction, "user", u.name)
	req.Actions.SetVar(action.ScopeTransaction, "groups", groups)
	req.Actions.SetVar(action.ScopeTransaction, "cookies", cookies)

	return nil
}

// checkResponse sees what the backend sent, and changes what the client gets.
func checkResponse(req *request.Request, m *message.Message) error {
	list, err := arguments(m)
	if err != nil {
		return err
	}

	var internal []string

	for _, header := range list {
		if strings.HasPrefix(strings.ToLower(header.Name), "x-internal-") {
			internal = append(internal, header.Name)
		}
	}

	remove, err := headers.NamesBytes(internal...)
	if err != nil {
		return err
	}

	caching := cacheControl(list)

	toClient, err := headers.Headers{{Name: "Cache-Control", Value: caching}}.Bytes()
	if err != nil {
		return err
	}

	req.Actions.SetVar(action.ScopeTransaction, "checked", true)
	req.Actions.SetVar(action.ScopeTransaction, "response_remove", remove)
	req.Actions.SetVar(action.ScopeTransaction, "response_headers", toClient)

	// Before HAProxy 3.4 the configuration names each header.
	req.Actions.SetVar(action.ScopeTransaction, "cache_control", caching)

	return nil
}

// cacheControl returns the Cache-Control of the backend for a response that is for one
// user: without what lets a cache that others share keep it, and with "private" unless
// the backend says that already, or that nothing may keep it. What the backend asks
// for beyond that stays, such as no-store or no-cache, which "private" alone would
// take away.
func cacheControl(list headers.Headers) string {
	directives := []string{"private"}

	for _, value := range list.Values("Cache-Control") {
		for _, directive := range splitDirectives(value) {
			switch name, _, _ := strings.Cut(strings.ToLower(directive), "="); name {
			case "", "public", "s-maxage":
				continue
			case "private", "no-store":
				// With a value, private is only for the headers it names.
				if name == strings.ToLower(directive) && directives[0] == "private" {
					directives = directives[1:]
				}
			}

			directives = append(directives, directive)
		}
	}

	return strings.Join(directives, ", ")
}

// splitDirectives splits the value of a Cache-Control header at its commas, but not
// at those in a quoted value, such as no-cache="set-cookie, x-user".
func splitDirectives(value string) []string {
	var (
		directives []string
		quoted     bool
		start      int
	)

	for i := 0; i < len(value); i++ {
		switch c := value[i]; {
		case c == '\\' && quoted:
			i++
		case c == '"':
			quoted = !quoted
		case c == ',' && !quoted:
			directives = append(directives, strings.TrimSpace(value[start:i]))
			start = i + 1
		}
	}

	return append(directives, strings.TrimSpace(value[start:]))
}

func without(list headers.Headers, name string) string {
	var cookies []string

	for _, value := range list.Values("Cookie") {
		for cookie := range strings.SplitSeq(value, ";") {
			cookie = strings.TrimSpace(cookie)

			if key, _, _ := strings.Cut(cookie, "="); cookie != "" && strings.TrimSpace(key) != name {
				cookies = append(cookies, cookie)
			}
		}
	}

	return strings.Join(cookies, "; ")
}

func arguments(m *message.Message) (headers.Headers, error) {
	value, _ := m.KV.Get("headers")

	data, ok := value.([]byte)
	if !ok {
		return nil, errArgument
	}

	return headers.Parse(data)
}
