//go:build interop

// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package interop

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop/action"
	"github.com/go-spop/spop/headers"
	"github.com/go-spop/spop/payload/kv"
	"github.com/go-spop/spop/request"
)

func TestAuth(t *testing.T) {
	testCases := []struct {
		name     string
		path     string
		have     http.Header
		status   int
		backend  bool
		expected func(t *testing.T, version string, resp *http.Response, forwarded *http.Request)
	}{
		{
			"ShouldAllow",
			"/private?a=b",
			http.Header{"Cookie": {"session=john"}, "Remote-User": {"admin"}, "Remote-Groups": {"admins"}, "X-Forwarded-Secret": {"1"}},
			http.StatusOK,
			true,
			func(t *testing.T, version string, resp *http.Response, forwarded *http.Request) {
				assert.Equal(t, []string{"john"}, forwarded.Header.Values("Remote-User"))
				assert.Equal(t, "200", resp.Header.Get("X-Status-Seen"))

				if !atLeast(version, "3.4") {
					assert.Empty(t, forwarded.Header.Values("Remote-Groups"))

					return
				}

				assert.Equal(t, []string{"dev,ops"}, forwarded.Header.Values("Remote-Groups"))
				assert.Empty(t, forwarded.Header.Values("X-Forwarded-Secret"))
				assert.Empty(t, resp.Header.Values("X-Internal"))
				assert.Equal(t, "secret", resp.Header.Get("X-Backend"))
				assert.Equal(t, []string{"backend=1", "a=1; HttpOnly", "b=2"}, resp.Header.Values("Set-Cookie"))
			},
		},
		{
			"ShouldRedirect", "/private?a=b", nil, http.StatusFound, false,
			func(t *testing.T, _ string, resp *http.Response, _ *http.Request) {
				assert.Equal(t, "https://auth.example.com/?rd=/private?a=b", resp.Header.Get("Location"))
			},
		},
		{"ShouldDeny", "/", http.Header{"Cookie": {"session=mallory"}}, http.StatusUnauthorized, false, nil},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		s := startAgent(t, authenticate(t))
		h := startHAProxy(t, version, s.addr)

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				_, before := h.backend.request()
				resp := h.get(t, tc.path, tc.have)
				forwarded, after := h.backend.request()

				require.Equal(t, tc.status, resp.StatusCode)
				require.Equal(t, tc.backend, after > before)

				if tc.expected != nil {
					tc.expected(t, version, resp, forwarded)
				}
			})
		}

		assert.Empty(t, s.log.Lines())
	})
}

func authenticate(t *testing.T) func(context.Context, *request.Request) error {
	return func(_ context.Context, req *request.Request) error {
		if m, err := req.Messages.GetByName("check-request"); err == nil {
			authenticateRequest(t, req, m.KV)

			return nil
		}

		m, err := req.Messages.GetByName("check-response")
		if !assert.NoError(t, err) {
			return nil
		}

		status, err := m.KV.GetAs[int64]("status")
		assert.NoError(t, err)
		req.Actions.SetVar(action.ScopeTransaction, "status", status)

		list := parseHeaders(t, m.KV)
		if list.Get("X-Internal") != "" {
			remove, err := headers.NamesBytes("X-Internal")
			assert.NoError(t, err)
			req.Actions.SetVar(action.ScopeTransaction, "response_remove", remove)
		}

		return nil
	}
}

func authenticateRequest(t *testing.T, req *request.Request, arguments *kv.KV) {
	list := parseHeaders(t, arguments)
	path, err := arguments.GetAs[string]("path")
	assert.NoError(t, err)

	switch list.Get("Cookie") {
	case "":
		req.Actions.SetVar(action.ScopeTransaction, "location", "https://auth.example.com/?rd="+path)
	case "session=john":
		remove, err := headers.NamesBytes("X-Forwarded-Secret")
		assert.NoError(t, err)

		toBackend, err := headers.Headers{{Name: "Remote-Groups", Value: "dev,ops"}}.Bytes()
		assert.NoError(t, err)

		toClient, err := headers.Headers{{Name: "Set-Cookie", Value: "a=1; HttpOnly"}, {Name: "Set-Cookie", Value: "b=2"}}.Bytes()
		assert.NoError(t, err)

		req.Actions.SetVar(action.ScopeTransaction, "allow", true)
		req.Actions.SetVar(action.ScopeTransaction, "user", "john")
		req.Actions.SetVar(action.ScopeTransaction, "request_remove", remove)
		req.Actions.SetVar(action.ScopeTransaction, "request_headers", toBackend)
		req.Actions.SetVar(action.ScopeTransaction, "response_headers", toClient)
	default:
		req.Actions.SetVar(action.ScopeTransaction, "allow", false)
	}
}

func parseHeaders(t *testing.T, arguments *kv.KV) headers.Headers {
	data, err := arguments.GetAs[[]byte]("headers")
	assert.NoError(t, err)

	list, err := headers.Parse(data)
	assert.NoError(t, err)

	return list
}
