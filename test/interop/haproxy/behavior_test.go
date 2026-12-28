// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package haproxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-spop/spop"
	"github.com/go-spop/spop/internal/frame"
	"github.com/go-spop/spop/internal/frametest"
)

func TestFailClosed(t *testing.T) {
	requireDocker(t)

	testCases := []struct {
		name     string
		have     string
		expected string
	}{
		{"ShouldDenyWhenHandlerIsSlow", "slow", "1"},
		{"ShouldDenyWhenAnswerHasUnsupportedValue", "unsupported", "355"},
		{"ShouldDenyWhenAnswerIsTooBig", "big", "259"},
		{"ShouldDenyWhenHandlerFails", "failed", "355"},
		{"ShouldDenyWhenQuestionIsTooBig", "question", "3"},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		s := startAgent(t, answer(t))
		h := startHAProxy(t, version, s.addr, func(c *haproxyConfig) {
			c.Processing = "500ms"
			c.Args = " again=req.hdr(cookie)"
		})

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				header := http.Header{"X-Test": {tc.have}}
				if tc.have == "question" {
					header.Set("Cookie", strings.Repeat("a", 9000))
				}

				resp := h.get(t, "/", header)

				assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
				assert.Equal(t, tc.expected, resp.Header.Get("X-Error"))
			})
		}

		_, hits := h.backend.request()
		assert.Zero(t, hits)
	})
}

func TestFailClosedWithoutAgent(t *testing.T) {
	requireDocker(t)

	testCases := []struct {
		name string
		have func(t *testing.T) string
	}{
		{"ShouldDenyWhenAgentIsDown", func(*testing.T) string { return "127.0.0.1:1" }},
		{"ShouldDenyWhenAgentRefusesHello", refuseHello},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				h := startHAProxy(t, version, tc.have(t))
				resp := h.get(t, "/", nil)

				assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
				assert.NotEmpty(t, resp.Header.Get("X-Error"))
				// Section 3.5: the status code of the agent would be 256 + 8.
				assert.NotEqual(t, "264", resp.Header.Get("X-Error"))
			})
		}
	})
}

func TestResponseError(t *testing.T) {
	requireDocker(t)

	testCases := []struct {
		name     string
		have     string
		expected int
	}{
		{"ShouldPassWithoutRule", "", http.StatusOK},
		{"ShouldDenyWithRule", "    http-response deny deny_status 502 if { var(txn.auth.error) -m found }\n", http.StatusBadGateway},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		s := startAgent(t, func(_ context.Context, req *spop.Request) error {
			if _, ok := req.Messages.Get("check-response"); ok {
				req.Actions.SetVar(spop.Scope(0x7f), "echo", true)

				return nil
			}

			req.Actions.SetVar(spop.ScopeTransaction, "allow", true)

			return nil
		})

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				h := startHAProxy(t, version, s.addr, func(c *haproxyConfig) { c.Frontend = tc.have })

				assert.Equal(t, tc.expected, h.get(t, "/", nil).StatusCode)
			})
		}
	})
}

func TestFailedAnswer(t *testing.T) {
	requireDocker(t)

	const others = 10

	testCases := []struct {
		name string
		have string
	}{
		{"ShouldNotAffectOthersWhenTooBig", "big"},
		{"ShouldNotAffectOthersWhenUnsupported", "unsupported"},
		{"ShouldNotAffectOthersWhenHandlerFails", "failed"},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		var waiting atomic.Int32

		s := startAgent(t, answerCounting(t, &waiting))
		h := startHAProxy(t, version, s.addr, func(c *haproxyConfig) { c.Global = "    nbthread 1" })

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				require.Equal(t, http.StatusOK, h.get(t, "/", nil).StatusCode)

				var (
					wg       sync.WaitGroup
					statuses [others]int
				)

				before := waiting.Load()

				for i := range others {
					wg.Go(func() {
						req, _ := http.NewRequest(http.MethodGet, h.url, nil)
						req.Header.Set("X-Test", "wait")

						if resp, err := h.client.Do(req); assert.NoError(t, err) {
							_ = resp.Body.Close()
							statuses[i] = resp.StatusCode
						}
					})
				}

				// Only then do the others wait for an answer on the connection.
				require.Eventually(t, func() bool { return waiting.Load() >= before+others }, 5*time.Second, 10*time.Millisecond)
				assert.Equal(t, http.StatusServiceUnavailable, h.get(t, "/", http.Header{"X-Test": {tc.have}}).StatusCode)
				wg.Wait()

				for _, actual := range statuses {
					assert.Equal(t, http.StatusOK, actual)
				}
			})
		}
	})
}

func TestErrorHandler(t *testing.T) {
	requireDocker(t)

	testCases := []struct {
		name     string
		have     []spop.Action
		expected string
		echo     string
	}{
		{"ShouldAddToErrorVariable", []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "echo", "a")}, "355", "a"},
		{"ShouldChangeErrorVariable", []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "error", int64(1000))}, "1000", ""},
		{"ShouldKeepErrorVariableWhenTooBig", []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "echo", strings.Repeat("a", 17000))}, "355", ""},
		{"ShouldKeepErrorVariableWhenScopeIsUnknown", []spop.Action{{Type: spop.ActionSetVar, Scope: 0x7f, Name: "echo"}}, "355", ""},
		{"ShouldKeepErrorVariableWhenUnset", []spop.Action{spop.NewUnsetVar(spop.ScopeTransaction, "error"), spop.NewSetVar(spop.ScopeTransaction, "echo", "a")}, "355", "a"},
		{"ShouldKeepErrorVariableWhenNil", []spop.Action{spop.NewSetVar(spop.ScopeTransaction, "error", spop.Value{}), spop.NewSetVar(spop.ScopeTransaction, "echo", "a")}, "355", "a"},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				s := startAgent(t, func(context.Context, *spop.Request) error { return errors.New("no such user") },
					spop.WithErrorHandler(func(_ context.Context, req *spop.Request, _ error) { frametest.AddActions(&req.Actions, tc.have...) }))
				h := startHAProxy(t, version, s.addr)

				actual := h.get(t, "/", nil)

				assert.Equal(t, http.StatusServiceUnavailable, actual.StatusCode)
				assert.Equal(t, tc.expected, actual.Header.Get("X-Error"))
				assert.Equal(t, tc.echo, actual.Header.Get("X-Echo"))
			})
		}
	})
}

func TestValuesFromAgent(t *testing.T) {
	requireDocker(t)

	testCases := []struct {
		name     string
		have     any
		expected []string
	}{
		{"ShouldSetString", "é", []string{"é"}},
		{"ShouldSetTrue", true, []string{"1"}},
		{"ShouldSetInt32", int32(-1), []string{"-1"}},
		{"ShouldSetUint32", uint32(math.MaxUint32), []string{"4294967295"}},
		{"ShouldSetInt64", int64(math.MinInt64), []string{"-9223372036854775808"}},
		{"ShouldWrapUint64", uint64(math.MaxUint64), []string{"-1"}},
		{"ShouldSetIPv4", netip.MustParseAddr("192.0.2.1"), []string{"192.0.2.1"}},
		{"ShouldSetIPv6", netip.MustParseAddr("2001:db8::1"), []string{"2001:db8::1"}},
		{"ShouldUnsetWithNil", nil, nil},
		{"ShouldEscapeLineBreaks", "a\r\nInjected: 1", []string{"a%0D%0AInjected: 1"}},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		values := make(chan any, 1)

		s := startAgent(t, func(_ context.Context, req *spop.Request) error {
			req.Actions.SetVar(spop.ScopeTransaction, "allow", true)

			if _, ok := req.Messages.Get("check-request"); ok {
				req.Actions.SetVar(spop.ScopeTransaction, "echo", "before")
				req.Actions.SetVar(spop.ScopeTransaction, "echo", frametest.Value(<-values))
			}

			return nil
		})
		h := startHAProxy(t, version, s.addr)

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				values <- tc.have

				resp := h.get(t, "/", nil)

				assert.Equal(t, tc.expected, resp.Header.Values("X-Echo"))
				assert.Empty(t, resp.Header.Values("Injected"))
			})
		}
	})
}

func TestValuesFromHAProxy(t *testing.T) {
	requireDocker(t)

	forEachVersion(t, func(t *testing.T, version string) {
		var actual map[string]any

		s := startAgent(t, func(_ context.Context, req *spop.Request) error {
			m, ok := req.Messages.Get("check-request")
			if !ok {
				return nil
			}

			actual = map[string]any{}
			for name, value := range m.Args.All() {
				actual[name] = value.Any()
			}

			req.Actions.SetVar(spop.ScopeTransaction, "allow", true)

			return nil
		})
		h := startHAProxy(t, version, s.addr)

		require.Equal(t, http.StatusOK, h.get(t, "/a?b=c", nil).StatusCode)

		assert.Equal(t, "GET", actual["method"])
		assert.Equal(t, "/a?b=c", actual["path"])
		assert.Equal(t, false, actual["ssl"])
		assert.Equal(t, netip.MustParseAddr("127.0.0.1"), actual["src"])
		assert.IsType(t, int64(0), actual["port"])
		assert.IsType(t, []byte(nil), actual["headers"])
		assert.Contains(t, actual, "absent")
		assert.Nil(t, actual["absent"])
	})
}

func TestVariableNameLength(t *testing.T) {
	requireDocker(t)

	const prefix = "txn.auth."

	fits := strings.Repeat("n", 63-len(prefix))

	testCases := []struct {
		name     string
		have     string
		expected string
	}{
		{"ShouldSetWith63Characters", fits, "value"},
		{"ShouldIgnoreWith64Characters", fits + "n", ""},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				s := startAgent(t, func(_ context.Context, req *spop.Request) error {
					req.Actions.SetVar(spop.ScopeTransaction, "allow", true)
					req.Actions.SetVar(spop.ScopeTransaction, tc.have, "value")

					return nil
				})
				h := startHAProxy(t, version, s.addr, func(c *haproxyConfig) {
					c.Frontend = "    http-after-response set-header X-Name %[var(" + prefix + tc.have + ")]\n"
				})

				assert.Equal(t, tc.expected, h.get(t, "/", nil).Header.Get("X-Name"))
			})
		}
	})
}

func TestHeadersBinary(t *testing.T) {
	requireDocker(t)

	testCases := []struct {
		name     string
		have     string
		variable string
		status   int
		expected http.Header
	}{
		{"ShouldAddAll", "\x03x-d\x011\x03x-d\x012\x00\x00", "add", http.StatusOK, http.Header{"X-D": {"1", "2"}}},
		{"ShouldKeepLastWithSet", "\x03x-d\x011\x03x-d\x012\x00\x00", "set", http.StatusOK, http.Header{"X-D": {"2"}}},
		{"ShouldInjectLineBreaks", "\x03x-d\x10v\r\nInjected: yes\x00\x00", "add", http.StatusOK, http.Header{"X-D": {"v"}, "Injected": {"yes"}}},
		{"ShouldFailWithoutEnd", "\x03x-d\x011", "add", http.StatusInternalServerError, http.Header{}},
		{"ShouldIgnoreProxyAuthenticate", "\x12Proxy-Authenticate\x05Basic\x00\x00", "set", http.StatusOK, http.Header{}},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		if !atLeast(version, "3.4") {
			t.Skip("set-headers-bin is new in 3.4")
		}

		type variable struct{ name, value string }

		values := make(chan variable, 1)

		s := startAgent(t, func(_ context.Context, req *spop.Request) error {
			if _, ok := req.Messages.Get("check-request"); !ok {
				return nil
			}

			v := <-values

			req.Actions.SetVar(spop.ScopeTransaction, "allow", true)
			req.Actions.SetVar(spop.ScopeTransaction, v.name, []byte(v.value))

			return nil
		})
		h := startHAProxy(t, version, s.addr, func(c *haproxyConfig) {
			c.Frontend = "    http-after-response add-headers-bin var(txn.auth.add)\n    http-after-response set-headers-bin var(txn.auth.set)\n"
		})

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				values <- variable{tc.variable, tc.have}

				resp := h.get(t, "/", nil)
				actual := http.Header{}

				for _, name := range []string{"X-D", "Injected", "Proxy-Authenticate"} {
					if v := resp.Header.Values(name); v != nil {
						actual[name] = v
					}
				}

				assert.Equal(t, tc.status, resp.StatusCode)
				assert.Equal(t, tc.expected, actual)
			})
		}
	})
}

func TestIdentifiers(t *testing.T) {
	requireDocker(t)

	type id struct{ stream, frame uint64 }

	forEachVersion(t, func(t *testing.T, version string) {
		var ids []id

		s := startAgent(t, func(_ context.Context, req *spop.Request) error {
			ids = append(ids, id{req.StreamID, req.FrameID})
			req.Actions.SetVar(spop.ScopeTransaction, "allow", true)

			return nil
		})
		h := startHAProxy(t, version, s.addr)

		require.Equal(t, http.StatusOK, h.get(t, "/", nil).StatusCode)
		require.Len(t, ids, 2)

		// Section 3.2: the FRAME-ID is "the frame identifier inside the stream".
		assert.Equal(t, !atLeast(version, "3.1"), ids[0].stream == ids[1].stream)
		assert.Equal(t, !atLeast(version, "3.1"), ids[1].frame == 2)
	})
}

func TestMaxFrameSize(t *testing.T) {
	requireDocker(t)

	testCases := []struct {
		name     string
		have     uint32
		expected bool
	}{
		{"ShouldUseSizeOfHAProxy", 0, true},
		{"ShouldUseSizeOfAgent", 4096, false},
	}

	forEachVersion(t, func(t *testing.T, version string) {
		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				var actual atomic.Bool

				s := startAgent(t, func(_ context.Context, req *spop.Request) error {
					req.Actions.SetVar(spop.ScopeTransaction, "probe", strings.Repeat("a", 8192))
					actual.Store(req.Actions.Err() == nil)
					req.Actions.Reset()

					req.Actions.SetVar(spop.ScopeTransaction, "allow", true)

					return nil
				}, spop.WithMaxFrameSize(tc.have))
				h := startHAProxy(t, version, s.addr)

				// Section 3.2.5: the size of the agent "must be lower or equal to the
				// value in the HAPROXY-HELLO frame", and is "used for all subsequent
				// frames".
				require.Equal(t, http.StatusOK, h.get(t, "/", nil).StatusCode)

				assert.Equal(t, tc.expected, actual.Load())
				assert.Empty(t, s.log.Lines())
			})
		}
	})
}

func TestHealthCheck(t *testing.T) {
	requireDocker(t)

	forEachVersion(t, func(t *testing.T, version string) {
		s := startAgent(t, answer(t))
		h := startHAProxy(t, version, s.addr, healthCheck)

		require.Eventually(t, func() bool { return strings.Contains(h.logs(t), "Health check for server spoe-auth/agent succeeded") },
			5*time.Second, 50*time.Millisecond)

		assert.Contains(t, h.logs(t), "SPOA server is ok")
		assert.Equal(t, http.StatusOK, h.get(t, "/", nil).StatusCode)
		assert.Empty(t, s.log.Lines())
	})
}

func TestShutdown(t *testing.T) {
	requireDocker(t)

	forEachVersion(t, func(t *testing.T, version string) {
		var waiting atomic.Int32

		s := startAgent(t, answerCounting(t, &waiting))
		h := startHAProxy(t, version, s.addr)
		status := make(chan int, 1)

		go func() {
			req, _ := http.NewRequest(http.MethodGet, h.url, nil)
			req.Header.Set("X-Test", "wait")

			resp, err := h.client.Do(req)
			if !assert.NoError(t, err) {
				status <- 0

				return
			}

			_ = resp.Body.Close()
			status <- resp.StatusCode
		}()

		// Only then is there a request for the shutdown to wait for.
		require.Eventually(t, func() bool { return waiting.Load() > 0 }, 5*time.Second, 10*time.Millisecond)

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		require.NoError(t, s.Shutdown(ctx))
		assert.Equal(t, http.StatusOK, <-status)
		assert.Empty(t, s.log.Lines())
	})
}

func TestHAProxyStop(t *testing.T) {
	requireDocker(t)

	forEachVersion(t, func(t *testing.T, version string) {
		s := startAgent(t, answer(t))
		h := startHAProxy(t, version, s.addr)

		require.Equal(t, http.StatusOK, h.get(t, "/", nil).StatusCode)

		h.signal(t, "USR1")

		require.Eventually(t, func() bool {
			out, err := exec.Command("docker", "inspect", "--format", "{{.State.Running}}", h.name).Output()

			return err == nil && strings.TrimSpace(string(out)) == "false"
		}, 10*time.Second, 50*time.Millisecond)

		// Section 3.2.2: HAPROXY-DISCONNECT is "Sent by HAProxy when it want to close the connection".
		assert.Equal(t, !atLeast(version, "3.1"), last(t, s.conn.received()[0]) == frame.TypeHAProxyDisconnect)
		assert.Empty(t, s.log.Lines())
	})
}

func TestRecordFixtures(t *testing.T) {
	requireDocker(t)

	if os.Getenv("SPOP_INTEROP_RECORD") == "" {
		t.Skip("only generate.sh runs this, which sets SPOP_INTEROP_RECORD")
	}

	forEachVersion(t, func(t *testing.T, version string) {
		dir := filepath.Join("..", "..", "fixtures", "haproxy", version)
		require.NoError(t, os.MkdirAll(dir, 0o755))

		used, err := exec.Command("docker", "run", "--rm", imageOf(version), "haproxy", "-v").Output()
		require.NoError(t, err)

		release, _, _ := strings.Cut(string(used), "\n")
		require.NoError(t, os.WriteFile(filepath.Join(dir, "version.txt"), []byte(release+"\n"), 0o644))

		s := startAgent(t, answer(t))
		h := startHAProxy(t, version, s.addr)
		require.Equal(t, http.StatusOK, h.get(t, "/private?a=b", http.Header{"Cookie": {"session=john"}, "User-Agent": {"interop"}}).StatusCode)

		frames := split(t, s.conn.received()[0])
		for i, frames := range frames[:3] {
			require.NoError(t, os.WriteFile(filepath.Join(dir, []string{"hello.bin", "notify-request.bin", "notify-response.bin"}[i]), frames, 0o644))
		}

		check := startAgent(t, answer(t))
		startHAProxy(t, version, check.addr, healthCheck)

		var hello []byte

		// A connection is there before its HELLO is, so wait for all of the frame.
		require.Eventually(t, func() bool {
			for _, data := range check.conn.received() {
				if r := bytes.NewReader(data); frame.NewFrame().Read(r) == nil {
					hello = data[:len(data)-r.Len()]

					return true
				}
			}

			return false
		}, 5*time.Second, 50*time.Millisecond)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "hello-healthcheck.bin"), hello, 0o644))

		refused := refuse(t, frame.TypeAgentHello, "version", "3.0", "max-frame-size", uint32(16380), "capabilities", "pipelining")
		require.Equal(t, http.StatusServiceUnavailable, startHAProxy(t, version, refused.Addr().String()).get(t, "/", nil).StatusCode)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "disconnect.bin"), split(t, refused.received()[0])[1], 0o644))
	})
}

func answer(t *testing.T) func(context.Context, *spop.Request) error {
	return answerCounting(t, new(atomic.Int32))
}

// answerCounting is answer, and adds one to waiting when a request with "X-Test: wait"
// has got to the handler, so that a test knows that the request is under way.
func answerCounting(t *testing.T, waiting *atomic.Int32) func(context.Context, *spop.Request) error {
	return func(ctx context.Context, req *spop.Request) error {
		m, ok := req.Messages.Get("check-request")
		if !ok {
			return nil
		}

		req.Actions.SetVar(spop.ScopeTransaction, "allow", true)

		switch parseHeaders(t, m.Args).Get("X-Test") {
		case "slow":
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		case "wait":
			waiting.Add(1)
			time.Sleep(500 * time.Millisecond)
		case "unsupported":
			req.Actions.SetVar(spop.Scope(0x7f), "echo", true)
		case "big":
			req.Actions.SetVar(spop.ScopeTransaction, "echo", strings.Repeat("a", 17000))
		case "failed":
			return errors.New("no such user")
		}

		return nil
	}
}

func healthCheck(c *haproxyConfig) {
	c.Backends = "    log global\n    option spop-check\n    option log-health-checks\n    default-server check inter 100ms\n"
}

func refuseHello(t *testing.T) string {
	return refuse(t, frame.TypeAgentDisconnect, "status-code", uint32(8), "message", "unsupported version").Addr().String()
}

func refuse(t *testing.T, typ frame.Type, items ...any) *recordingListener {
	t.Helper()

	inner, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	listener := &recordingListener{Listener: inner}

	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() {
				defer conn.Close()

				hello := frame.NewFrame()
				if hello.Read(conn) != nil {
					return
				}

				f := frame.NewFrame()
				f.Type = typ

				for i := 0; i < len(items); i += 2 {
					frametest.Add(f, items[i].(string), items[i+1])
				}

				if _, err := f.Encode(conn); err == nil {
					_ = conn.SetReadDeadline(time.Now().Add(time.Second))
					_, _ = io.Copy(io.Discard, conn)
				}
			}()
		}
	}()

	return listener
}

func split(t *testing.T, data []byte) (frames [][]byte) {
	t.Helper()

	r := bytes.NewReader(data)

	for r.Len() > 0 {
		start := len(data) - r.Len()
		require.NoError(t, frame.NewFrame().Read(r))
		frames = append(frames, data[start:len(data)-r.Len()])
	}

	return frames
}

func last(t *testing.T, data []byte) frame.Type {
	t.Helper()

	frames := split(t, data)

	return frame.Type(frames[len(frames)-1][4])
}
