//go:build interop

// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package interop

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"go/ast"
	"go/doc/comment"
	"go/parser"
	"go/token"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGodocRequestMixups(t *testing.T) {
	testCases := []struct {
		name     string
		sni      string
		have     string
		expected string
	}{
		{"ShouldAllow", appHost, "GET / HTTP/1.1\nHost: app.example.com\n", "200"},
		{"ShouldAllowDefaultPort", appHost, "GET / HTTP/1.1\nHost: APP.example.com:443\n", "200"},
		{"ShouldAllowDotsInNames", appHost, "GET /.well-known/a..b HTTP/1.1\nHost: app.example.com\n", "200"},
		// RFC 9112 section 3.2: a server must answer 400 without Host, with more than one, or with an invalid one.
		{"ShouldRejectWithoutHost", appHost, "GET / HTTP/1.1\n", "400"},
		{"ShouldRejectOldVersionWithoutHost", appHost, "GET / HTTP/1.0\n", "400"},
		{"ShouldRejectTwoHosts", appHost, "GET / HTTP/1.1\nHost: app.example.com\nHost: evil.example.com\n", "400"},
		{"ShouldRejectHostWithUser", appHost, "GET / HTTP/1.1\nHost: evil@app.example.com\n", "400"},
		{"ShouldRejectHostList", appHost, "GET / HTTP/1.1\nHost: app.example.com,evil.example.com\n", "400"},
		{"ShouldRejectHostWithPath", appHost, "GET / HTTP/1.1\nHost: app.example.com/a\n", "400"},
		{"ShouldRejectTargetOfOtherHost", appHost, "GET https://evil.example.com/ HTTP/1.1\nHost: app.example.com\n", "400"},
		{"ShouldRejectEmptyHost", appHost, "GET / HTTP/1.1\nHost:\n", "421"},
		{"ShouldRejectUnknownHost", appHost, "GET / HTTP/1.1\nHost: evil.example.com\n", "421"},
		{"ShouldRejectUnknownHostOfCertificate", "other.example.com", "GET / HTTP/1.1\nHost: other.example.com\n", "421"},
		{"ShouldRejectOtherPort", appHost, "GET / HTTP/1.1\nHost: app.example.com:8443\n", "421"},
		{"ShouldRejectTrailingDot", appHost, "GET / HTTP/1.1\nHost: app.example.com.\n", "421"},
		// RFC 9110 section 15.5.20: 421 (Misdirected Request).
		{"ShouldRejectHostOfOtherConnection", appHost, "GET / HTTP/1.1\nHost: wiki.example.com\n", "421"},
		{"ShouldDenyHostThatAgentRefuses", "wiki.example.com", "GET / HTTP/1.1\nHost: wiki.example.com\n", "401"},
		{"ShouldRejectUnderscore", appHost, "GET / HTTP/1.1\nHost: app.example.com\nRemote_User: admin\n", "400"},
		// RFC 9110 section 7.6.1: the fields that Connection lists are removed before a message is forwarded.
		{"ShouldRejectConnectionOption", appHost, "GET / HTTP/1.1\nHost: app.example.com\nConnection: close, Remote-User\n", "400"},
		{"ShouldRejectParentPath", appHost, "GET /public/../private HTTP/1.1\nHost: app.example.com\n", "400"},
		{"ShouldRejectEncodedPath", appHost, "GET /public/%2E%2e/private HTTP/1.1\nHost: app.example.com\n", "400"},
		{"ShouldRejectDoubleSlash", appHost, "GET //private HTTP/1.1\nHost: app.example.com\n", "400"},
		{"ShouldRejectBackslash", appHost, "GET /public\\private HTTP/1.1\nHost: app.example.com\n", "400"},
	}

	forEachGodoc(t, "2.8", "client_request", func(t *testing.T, h *godoc) {
		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				raw := strings.ReplaceAll(tc.have+authorization+"\n\n", "\n", "\r\n")
				require.Equal(t, tc.expected, h.http1(t, tc.sni, raw))

				if tc.expected == "200" {
					forwarded, _ := h.backend.request()
					assert.Equal(t, appHost, forwarded.Host)
				}
			})
		}

		for _, name := range []string{"", "app.example.net"} {
			_, err := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", h.port), &tls.Config{InsecureSkipVerify: true, ServerName: name})
			assert.Error(t, err)
		}

		two := "GET / HTTP/1.1\r\nHost: app.example.com\r\n" + authorization + "\r\nAuthorization: Bearer other\r\n\r\n"
		assert.Equal(t, "401", h.http1(t, appHost, two))
	})
}

func TestGodocAuthority(t *testing.T) {
	testCases := []struct {
		name     string
		have     [][2]string
		expected string
	}{
		{"ShouldAllowAuthority", [][2]string{{":authority", "app.example.com"}}, "200"},
		{"ShouldAllowHost", [][2]string{{"host", "app.example.com"}}, "200"},
		// RFC 9113 section 8.3.1: a request with a Host that differs from ":authority" can be treated as malformed.
		{"ShouldReplaceOtherHost", [][2]string{{":authority", "app.example.com"}, {"host", "evil.example.com"}}, "200"},
		{"ShouldRejectOtherAuthority", [][2]string{{":authority", "evil.example.com"}, {"host", "app.example.com"}}, "421"},
		{"ShouldRejectWithoutEither", nil, "400"},
		// RFC 9113 section 8.3.1: ":authority" must not include userinfo.
		{"ShouldResetAuthorityWithUser", [][2]string{{":authority", "evil@app.example.com"}}, "reset"},
		{"ShouldResetTwoAuthorities", [][2]string{{":authority", "app.example.com"}, {":authority", "evil.example.com"}}, "reset"},
		{"ShouldRejectUnderscore", [][2]string{{":authority", "app.example.com"}, {"remote_user", "admin"}}, "400"},
	}

	forEachGodoc(t, "2.8", "client_request", func(t *testing.T, h *godoc) {
		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				fields := append([][2]string{{":method", "GET"}, {":scheme", "https"}, {":path", "/"}}, tc.have...)
				fields = append(fields, [2]string{"authorization", "Bearer john-token"})

				require.Equal(t, tc.expected, h.http2(t, fields))

				if tc.expected == "200" {
					forwarded, _ := h.backend.request()
					assert.Equal(t, "app.example.com", forwarded.Host)
				}
			})
		}
	})
}

func TestGodocClientResponse(t *testing.T) {
	testCases := []struct {
		name     string
		have     http.Header
		status   int
		location string
		expected []string
	}{
		{
			"ShouldRedirect", http.Header{"Cookie": {"session=other"}}, http.StatusFound, "https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com%2Fa%3Fb%3Dc",
			[]string{"session=; Max-Age=0; Path=/; Secure; HttpOnly; SameSite=Lax"},
		},
		{
			"ShouldRenew", http.Header{"Cookie": {"session=john-secret"}}, http.StatusOK, "",
			[]string{"backend=1", "session=john-secret; Max-Age=3600; Path=/; Secure; HttpOnly; SameSite=Lax"},
		},
	}

	forEachGodoc(t, "3.4", "client_response", func(t *testing.T, h *godoc) {
		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				resp := h.get(t, "/a?b=c", tc.have)

				require.Equal(t, tc.status, resp.StatusCode)
				assert.Equal(t, tc.location, resp.Header.Get("Location"))
				assert.Equal(t, tc.expected, resp.Header.Values("Set-Cookie"))
				assert.Equal(t, []string{"private, no-store"}, resp.Header.Values("Cache-Control"))
			})
		}
	})
}

func TestGodocServerRequest(t *testing.T) {
	forEachGodoc(t, "3.4", "server_request", func(t *testing.T, h *godoc) {
		resp := h.get(t, "/", http.Header{
			"Cookie":            {"session=john-secret"},
			"Remote-User":       {"admin"},
			"Remote-Other":      {"admin"},
			"Forwarded":         {"for=192.0.2.1"},
			"X-Forwarded-For":   {"192.0.2.1"},
			"X-Forwarded-Host":  {"evil.example.com"},
			"X-Forwarded-Other": {"1"},
			"X-Forwarded-Proto": {"http"},
			"X-Original-Url":    {"/public"},
			"X-Real-Ip":         {"192.0.2.1"},
			"X-Rewrite-Url":     {"/public"},
			"X-Kept":            {"1"},
		})
		require.Equal(t, http.StatusOK, resp.StatusCode)

		forwarded, _ := h.backend.request()
		actual := forwarded.Header.Clone()
		actual.Del("Accept-Encoding")
		actual.Del("User-Agent")

		assert.Equal(t, "app.example.com", forwarded.Host)
		assert.Equal(t, http.Header{
			"Remote-User":       {"john"},
			"Remote-Groups":     {"dev,ops"},
			"Remote-Email":      {"john@example.com"},
			"X-Forwarded-For":   {"127.0.0.1"},
			"X-Forwarded-Host":  {"app.example.com"},
			"X-Forwarded-Proto": {"https"},
			"X-Kept":            {"1"},
		}, actual)

		assert.Equal(t, http.StatusUnauthorized, h.get(t, "/", http.Header{"Remote-User": {"admin"}}).StatusCode)
	})
}

func TestGodocSharedRules(t *testing.T) {
	const last = "http-request deny deny_status 503 if { var(txn.auth.error) -m found }\n"

	expected, engine := readGodoc(t, filepath.Join("..", "agent", "example_client_request_headers_test.go"))
	expected, _, found := strings.Cut(expected, last)
	require.True(t, found)

	for _, name := range []string{"client_response", "server_request"} {
		t.Run(name, func(t *testing.T) {
			config, actual := readGodoc(t, filepath.Join("..", "agent", "example_"+name+"_headers_test.go"))
			config, _, found := strings.Cut(config, last)

			require.True(t, found)
			assert.Equal(t, expected, config)
			assert.Equal(t, engine, actual)
		})
	}
}

type godoc struct {
	*haproxy

	port int
}

func forEachGodoc(t *testing.T, minimum, name string, fn func(t *testing.T, h *godoc)) {
	t.Helper()

	path := filepath.Join("..", "agent", "example_"+name+"_headers_test.go")
	config, engine := readGodoc(t, path)
	binary := buildGodoc(t, path)

	forEachVersion(t, func(t *testing.T, version string) {
		if !atLeast(version, minimum) {
			t.Skip("this example needs HAProxy " + minimum)
		}

		address := fmt.Sprintf("127.0.0.1:%d", freePort(t))
		example := exec.Command(binary, address)
		require.NoError(t, example.Start())
		t.Cleanup(func() {
			_ = example.Process.Kill()
			_ = example.Wait()
		})

		// Or the first request could get there before the agent listens.
		require.Eventually(t, func() bool {
			conn, err := net.Dial("tcp", address)

			return err == nil && conn.Close() == nil
		}, 10*time.Second, 20*time.Millisecond)

		h := startGodoc(t, version, address, config, engine)
		fn(t, h)

		require.NoError(t, example.Process.Kill())
		assert.Equal(t, http.StatusServiceUnavailable, h.get(t, "/", http.Header{"Cookie": {"session=john-secret"}}).StatusCode)

		h = startGodoc(t, version, address, config, withoutErrors(t, engine))
		assert.Equal(t, http.StatusUnauthorized, h.get(t, "/", http.Header{"Cookie": {"session=john-secret"}}).StatusCode)

		_, hits := h.backend.request()
		assert.Zero(t, hits)
	})
}

func readGodoc(t *testing.T, path string) (config, engine string) {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
	require.NoError(t, err)

	var code []string

	for _, decl := range file.Decls {
		f, ok := decl.(*ast.FuncDecl)
		if !ok || !strings.HasPrefix(f.Name.Name, "Example") {
			continue
		}

		for _, block := range new(comment.Parser).Parse(f.Doc.Text()).Content {
			if c, ok := block.(*comment.Code); ok {
				code = append(code, c.Text)
			}
		}
	}

	require.Len(t, code, 2)

	return code[0], code[1]
}

func buildGodoc(t *testing.T, path string) string {
	t.Helper()

	source, err := os.ReadFile(path)
	require.NoError(t, err)

	handler := regexp.MustCompile(`agent\.New\((\w+)[,)]`).FindSubmatch(source)
	require.NotNil(t, handler)

	source = bytes.Replace(source, []byte("package agent_test"), []byte("package main"), 1)
	source = bytes.Replace(source, []byte("import (\n"), []byte("import (\n\t\"os\"\n"), 1)
	source = fmt.Appendf(source, godocMain, handler[1])

	dir := t.TempDir()
	generated := filepath.Join(dir, "main.go")
	require.NoError(t, os.WriteFile(generated, source, 0o600))

	target, err := filepath.Abs(filepath.Join("generated", "main.go"))
	require.NoError(t, err)

	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {target: generated}})
	require.NoError(t, err)

	overlayPath := filepath.Join(dir, "overlay.json")
	require.NoError(t, os.WriteFile(overlayPath, overlay, 0o600))

	binary := filepath.Join(dir, "example")
	output, err := exec.Command("go", "build", "-overlay", overlayPath, "-o", binary, "./generated").CombinedOutput()
	require.NoError(t, err, string(output))

	return binary
}

func startGodoc(t *testing.T, version, agent, config, engine string) *godoc {
	t.Helper()

	b := newBackend(t)
	port := freePort(t)
	dir := t.TempDir()

	replacements := []string{
		"defaults\n", "global\n    noreuseport\n\ndefaults\n",
		"bind :443", fmt.Sprintf("bind 127.0.0.1:%d", port),
		"/etc/haproxy/certs/", "/cfg/app.pem",
		"/etc/haproxy/", "/cfg/",
		"127.0.0.1:3000", b.Listener.Addr().String(),
		"127.0.0.1:9000", agent,
	}

	if !atLeast(version, "3.1") {
		replacements = append(replacements, "mode spop", "mode tcp")
		engine = strings.Replace(engine, "    timeout processing", "    timeout hello 500ms\n    timeout idle 30s\n    timeout processing", 1)
	}

	for _, pair := range [][2]string{{config, "mode spop"}, {config, "bind :443"}, {config, "/etc/haproxy/certs/"}, {config, "127.0.0.1:3000"}, {config, "127.0.0.1:9000"}} {
		require.Contains(t, pair[0], pair[1])
	}

	require.NoError(t, os.Chmod(filepath.Dir(dir), 0o755))
	require.NoError(t, os.Chmod(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "haproxy.cfg"), []byte(strings.NewReplacer(replacements...).Replace(config)), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "spoe.cfg"), []byte(engine), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app.pem"), newCertificate(t), 0o644))

	h := &godoc{haproxy: runHAProxy(t, version, dir, port, b)}
	h.url = "https://" + appHost
	h.client.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, fmt.Sprintf("127.0.0.1:%d", port))
		},
	}
	h.port = port

	return h
}

func newCertificate(t *testing.T) []byte {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		DNSNames:     []string{"*.example.com"},
		NotAfter:     time.Now().Add(time.Hour),
	}

	certificate, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	require.NoError(t, err)

	private, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	return append(
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})...,
	)
}

func (h *godoc) dial(t *testing.T, sni, protocol string) *tls.Conn {
	t.Helper()

	conn, err := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", h.port), &tls.Config{
		InsecureSkipVerify: true, ServerName: sni, NextProtos: []string{protocol},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	require.Equal(t, protocol, conn.ConnectionState().NegotiatedProtocol)

	return conn
}

func (h *godoc) http1(t *testing.T, sni, raw string) string {
	t.Helper()

	conn := h.dial(t, sni, "http/1.1")
	_, err := io.WriteString(conn, raw)
	require.NoError(t, err)

	status := make([]byte, len("HTTP/1.1 200"))
	_, err = io.ReadFull(conn, status)
	require.NoError(t, err)

	return string(status[len("HTTP/1.1 "):])
}

func (h *godoc) http2(t *testing.T, fields [][2]string) string {
	t.Helper()

	var block []byte

	for _, field := range fields {
		// RFC 7541 section 6.2.2: Literal Header Field without Indexing -- New Name.
		block = append(block, 0, byte(len(field[0])))
		block = append(block, field[0]...)
		block = append(block, byte(len(field[1])))
		block = append(block, field[1]...)
	}

	conn := h.dial(t, appHost, "h2")

	// RFC 9113 section 3.4: the preface is followed by a SETTINGS frame.
	request := []byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")
	request = append(request, http2Frame(4, 0, 0, nil)...)
	request = append(request, http2Frame(1, 5, 1, block)...)

	_, err := conn.Write(request)
	require.NoError(t, err)

	for {
		var header [9]byte

		_, err := io.ReadFull(conn, header[:])
		require.NoError(t, err)

		payload := make([]byte, int(header[0])<<16|int(header[1])<<8|int(header[2]))
		_, err = io.ReadFull(conn, payload)
		require.NoError(t, err)

		switch header[3] {
		case 1:
			return http2Status(t, payload)
		case 3:
			return "reset"
		}
	}
}

func http2Frame(kind, flags byte, stream uint32, payload []byte) []byte {
	frame := []byte{byte(len(payload) >> 16), byte(len(payload) >> 8), byte(len(payload)), kind, flags}
	frame = binary.BigEndian.AppendUint32(frame, stream)

	return append(frame, payload...)
}

func http2Status(t *testing.T, block []byte) string {
	t.Helper()

	// RFC 7541 appendix A: the static table has some of the statuses.
	switch block[0] {
	case 0x88:
		return "200"
	case 0x8c:
		return "400"
	}

	require.GreaterOrEqual(t, len(block), 5)
	require.Equal(t, byte(3), block[1])

	return string(block[2:5])
}
