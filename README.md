<!--
SPDX-FileCopyrightText: 2026 The go-spop Maintainers

SPDX-License-Identifier: MIT
-->

# HAProxy SPOP Library

<p>
  <a href="https://pkg.go.dev/github.com/go-spop/spop"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/badge/go-reference-blue.svg?logo=go&logoColor=%2300add8&mode=dark&size=sm&variant=outline"><img alt="Go Reference" src="https://shieldcn.dev/badge/go-reference-blue.svg?logo=go&logoColor=%2300add8&mode=light&size=sm&variant=outline"></picture></a>
  <a href="docs/interop/README.md"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/badge/haproxy-2.8%20to%203.5-blue.svg?logo=data%3Aimage%2Fsvg%2Bxml%3Bbase64%2CPHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCIgZmlsbC1ydWxlPSJldmVub2RkIj48cGF0aCBkPSJNMTIgMEMxNC41IDEuOCAxOCAyLjIgMjIgMS40QzIzLjUgOCAyMyAxMyAyMSAxNi41QzE5IDIwIDE2IDIyLjMgMTIgMjRDOCAyMi4zIDUgMjAgMyAxNi41QzEgMTMgLjUgOCAyIDEuNEM2IDIuMiA5LjUgMS44IDEyIDBaTTYgMTFMNC4yIDEzTDEwLjIgMTguNUwyMCA4LjVMMTggNi41TDEwLjEgMTQuNVoiLz48L3N2Zz4%3D&logoColor=%237a4fd6&mode=dark&size=sm&variant=outline"><img alt="HAProxy" src="https://shieldcn.dev/badge/haproxy-2.8%20to%203.5-blue.svg?logo=data%3Aimage%2Fsvg%2Bxml%3Bbase64%2CPHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCIgZmlsbC1ydWxlPSJldmVub2RkIj48cGF0aCBkPSJNMTIgMEMxNC41IDEuOCAxOCAyLjIgMjIgMS40QzIzLjUgOCAyMyAxMyAyMSAxNi41QzE5IDIwIDE2IDIyLjMgMTIgMjRDOCAyMi4zIDUgMjAgMyAxNi41QzEgMTMgLjUgOCAyIDEuNEM2IDIuMiA5LjUgMS44IDEyIDBaTTYgMTFMNC4yIDEzTDEwLjIgMTguNUwyMCA4LjVMMTggNi41TDEwLjEgMTQuNVoiLz48L3N2Zz4%3D&logoColor=%237a4fd6&mode=light&size=sm&variant=outline"></picture></a>
  <a href="https://github.com/go-spop/spop/actions/workflows/go.yml"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/badge/dynamic/json.svg?url=https%3A%2F%2Fimg.shields.io%2Fgithub%2Factions%2Fworkflow%2Fstatus%2Fgo-spop%2Fspop%2Fgo.yml.json%3Fbranch%3Dmaster&query=%24.message&label=build&logo=githubactions&logoColor=%232088ff&mode=dark&size=sm&variant=outline"><img alt="Build" src="https://shieldcn.dev/badge/dynamic/json.svg?url=https%3A%2F%2Fimg.shields.io%2Fgithub%2Factions%2Fworkflow%2Fstatus%2Fgo-spop%2Fspop%2Fgo.yml.json%3Fbranch%3Dmaster&query=%24.message&label=build&logo=githubactions&logoColor=%232088ff&mode=light&size=sm&variant=outline"></picture></a>
  <a href="https://github.com/go-spop/spop/tags"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/badge/dynamic/json.svg?url=https%3A%2F%2Fimg.shields.io%2Fgithub%2Fv%2Ftag%2Fgo-spop%2Fspop.json%3Fsort%3Dsemver&query=%24.message&label=tag&logo=github&logoColor=%23ffffff&mode=dark&size=sm&variant=outline"><img alt="GitHub Tag" src="https://shieldcn.dev/badge/dynamic/json.svg?url=https%3A%2F%2Fimg.shields.io%2Fgithub%2Fv%2Ftag%2Fgo-spop%2Fspop.json%3Fsort%3Dsemver&query=%24.message&label=tag&logo=github&logoColor=%23181717&mode=light&size=sm&variant=outline"></picture></a>
  <a href="https://github.com/go-spop/spop/blob/master/go.mod"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/badge/dynamic/json.svg?url=https%3A%2F%2Fimg.shields.io%2Fgithub%2Fgo-mod%2Fgo-version%2Fgo-spop%2Fspop.json&query=%24.message&label=go&logo=go&logoColor=%2300add8&mode=dark&size=sm&variant=outline"><img alt="Go Version" src="https://shieldcn.dev/badge/dynamic/json.svg?url=https%3A%2F%2Fimg.shields.io%2Fgithub%2Fgo-mod%2Fgo-version%2Fgo-spop%2Fspop.json&query=%24.message&label=go&logo=go&logoColor=%2300add8&mode=light&size=sm&variant=outline"></picture></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/go-spop/spop"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/badge/dynamic/json.svg?url=https%3A%2F%2Fimg.shields.io%2Fossf-scorecard%2Fgithub.com%2Fgo-spop%2Fspop.json&query=%24.message&label=openssf%20scorecard&logo=data%3Aimage%2Fsvg%2Bxml%3Bbase64%2CPHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyMzAgMjMwIiBmaWxsLXJ1bGU9ImV2ZW5vZGQiPjxwYXRoIGQ9Ik0xMTgsMiAxMzIsMiAxNDUsNyAxNTYsMTcgMTYzLDM0IDE2MSw1MiAxNDUsNzcgMTM0LDEwNCAxMjksMTIzIDEzNCwxMjUgMTQ2LDEzOSAxNTksMTQxIDE2MywxMzYgMTY2LDEzNiAxODEsMTQ4IDE5NCwxNTMgMjEyLDE1MyAyMTYsMTUxIDIyMSwxNTMgMjI3LDE4NyAyMjUsMjI5IDI3LDIyOSAyNywyMjQgMzUsMjE2IDI0LDE5NCAyNCwxODUgMjcsMTc5IDU0LDE1MCA3MCwxMzkgODMsMTM0IDg2LDEyNSA5OCwxMTggMTAyLDEwNyAxMjAsNzggMTEyLDc1IDg2LDgyIDYxLDgyIDU2LDc4IDU2LDc1IDYzLDY2IDg4LDQ0IDg4LDMxIDk1LDE2IDEwNSw3IDExOCwyWiIvPjwvc3ZnPg%3D%3D&logoColor=%238fb8d8&mode=dark&size=sm&variant=outline"><img alt="OpenSSF Scorecard" src="https://shieldcn.dev/badge/dynamic/json.svg?url=https%3A%2F%2Fimg.shields.io%2Fossf-scorecard%2Fgithub.com%2Fgo-spop%2Fspop.json&query=%24.message&label=openssf%20scorecard&logo=data%3Aimage%2Fsvg%2Bxml%3Bbase64%2CPHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyMzAgMjMwIiBmaWxsLXJ1bGU9ImV2ZW5vZGQiPjxwYXRoIGQ9Ik0xMTgsMiAxMzIsMiAxNDUsNyAxNTYsMTcgMTYzLDM0IDE2MSw1MiAxNDUsNzcgMTM0LDEwNCAxMjksMTIzIDEzNCwxMjUgMTQ2LDEzOSAxNTksMTQxIDE2MywxMzYgMTY2LDEzNiAxODEsMTQ4IDE5NCwxNTMgMjEyLDE1MyAyMTYsMTUxIDIyMSwxNTMgMjI3LDE4NyAyMjUsMjI5IDI3LDIyOSAyNywyMjQgMzUsMjE2IDI0LDE5NCAyNCwxODUgMjcsMTc5IDU0LDE1MCA3MCwxMzkgODMsMTM0IDg2LDEyNSA5OCwxMTggMTAyLDEwNyAxMjAsNzggMTEyLDc1IDg2LDgyIDYxLDgyIDU2LDc4IDU2LDc1IDYzLDY2IDg4LDQ0IDg4LDMxIDk1LDE2IDEwNSw3IDExOCwyWiIvPjwvc3ZnPg%3D%3D&logoColor=%230f3b63&mode=light&size=sm&variant=outline"></picture></a>
  <a href="https://github.com/go-spop/spop/blob/master/LICENSE"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/github/go-spop/spop/license.svg?logo=opensourceinitiative&logoColor=%233da639&mode=dark&size=sm&variant=outline"><img alt="License" src="https://shieldcn.dev/github/go-spop/spop/license.svg?logo=opensourceinitiative&logoColor=%233da639&mode=light&size=sm&variant=outline"></picture></a>
</p>

<p align="center">
  <img src=".github/assets/gopher.svg" alt="A Go gopher in a doorman's cap in front of a shield, holding a green sign with a tick and raising a hand to stop" width="280">
</p>

This library is for agents that HAProxy asks about its traffic. HAProxy sends what it knows about a request or a
connection, and the agent answers with variables that the rules of HAProxy can use: to allow or deny, to redirect, or to
change headers. The protocol is SPOP, the Stream Processing Offload Protocol, and is part of the
[SPOE specification](https://www.haproxy.org/download/3.4/doc/SPOE.txt).

It is made with authentication in mind, and tested as an authentication service with
[six versions of HAProxy](docs/interop/README.md).

```shell
go get github.com/go-spop/spop
```

## Go Version Support

This library needs **go 1.27** or newer, as the `go.mod` says.

## Usage

The agent calls a function for each question of HAProxy, which sets variables. It only has to say what is allowed:

```go
listener, err := net.Listen("tcp", "127.0.0.1:9000")
if err != nil {
	return err
}

a := spop.NewAgent(func(ctx context.Context, req *spop.Request) error {
	m, ok := req.Messages.Get("check-request")
	if !ok {
		return errors.New("no check-request message")
	}

	ip, err := m.Args.GetAs[netip.Addr]("ip")
	if err != nil {
		return err
	}

	req.Actions.SetVar(spop.ScopeTransaction, "allow", allowed(ip))

	return nil
})

return a.Serve(listener)
```

HAProxy denies everything else, also if the agent is down or too slow. With a message that has `args ip=src`:

```haproxy
http-request send-spoe-group auth check-request
http-request deny deny_status 403 unless { var(txn.auth.allow) -m bool }
```

An error only affects the request it is for. The agent logs it, and sets the variable `error` instead of those of the
function, as `option set-on-error error` of HAProxy does. A function that panics is such an error too.

With more than one message, a `Mux` calls a function for each by its name:

```go
mux := spop.NewMux()

mux.Message("check-request", checkRequest)
mux.Message("check-response", checkResponse)

a := spop.NewAgent(mux.Handle)
```

`Shutdown` stops it without losing the questions that wait for an answer. See the
[package documentation](https://pkg.go.dev/github.com/go-spop/spop) for that, and for the limits and timeouts.

## Authentication

[examples/auth](examples/auth) is a complete service with its configuration for HAProxy, and the
[instructions](docs/interop/README.md#try-it-by-hand) to try it. The package documentation has an example for each
direction, with a configuration to go with it:

| Direction                             | Example                                                                                                         | In HAProxy                            | Needs HAProxy |
| ------------------------------------- | --------------------------------------------------------------------------------------------------------------- | ------------------------------------- | ------------- |
| Headers that the client sent          | [ClientRequestHeaders](https://pkg.go.dev/github.com/go-spop/spop#example-package-ClientRequestHeaders)   | `headers=req.hdrs_bin`                | 2.8           |
| Headers of the response to the client | [ClientResponseHeaders](https://pkg.go.dev/github.com/go-spop/spop#example-package-ClientResponseHeaders) | `http-after-response add-headers-bin` | 3.4           |
| Headers of the request to the backend | [ServerRequestHeaders](https://pkg.go.dev/github.com/go-spop/spop#example-package-ServerRequestHeaders)   | `http-request set-headers-bin`        | 3.4           |

> [!WARNING]
> HAProxy lets requests through when an agent is down, slow, or fails, unless its configuration denies what the agent
> hasn't allowed. [Read this first](docs/interop/haproxy.md#before-you-start).

### Requests That Can Be Read in Two Ways

If the agent and the backend don't read a request in the same way, a client can have one checked and another one served.
The configurations of the examples don't let these through, and tests with HAProxy make sure of it:

| Request                                                                     | Result                         | By      |
| --------------------------------------------------------------------------- | ------------------------------ | ------- |
| `Host` that is missing, unknown or has another port                         | 400 or 421                     | Rule    |
| `Host` of another site than the TLS connection is for                       | 421                            | Rule    |
| Two that differ, a user, a list, or a path in `Host`                        | 400                            | HAProxy |
| HTTP/1 target with another host than `Host`                                 | 400                            | HAProxy |
| `:authority` that differs from `Host`                                       | `:authority` is used for both  | HAProxy |
| `X-Forwarded-*`, `Forwarded`, `X-Real-IP`, `X-Original-URL` from the client | Removed, some set by HAProxy   | Rule    |
| `Remote-*` from the client                                                  | Removed, then set by the agent | Rule    |
| `Remote_User`, which some backends read as `Remote-User`                    | 400                            | Rule    |
| `Connection: Remote-User`, which makes some backends remove it              | 400                            | Rule    |
| `/../`, `//`, `\` and their encoded forms in the path                       | 400                            | Rule    |

They ask the agent with `send-spoe-group`, after these rules. A message with `event on-frontend-http-request` would be
sent before them.

## Feature Support

Legend: ✅ supported, ❌ not supported.

| Feature                                                                                               | Status | Notes                                                                            |
| ----------------------------------------------------------------------------------------------------- | :----: | -------------------------------------------------------------------------------- |
| [Section 3.1: Data types](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L635)           |   ✅   | All types, as a `spop.Value`, with `netip.Addr` for addresses                    |
| [Section 3.2: Frames](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L673)               |   ✅   | Up to the agreed `max-frame-size`. Frames without FIN are refused with status 10 |
| [Section 3.2.1: Pipelining](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L736)         |   ✅   | `spop.WithMaxInFlight` limits the requests at once on a connection              |
| [Section 3.2.4: Handshake](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L860)          |   ✅   | SPOP 2.0, health checks, and `spop.WithMaxFrameSize` for the size of a frame     |
| [Section 3.2.8: Disconnects](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L956)        |   ✅   | In both directions, with the reason in the log                                   |
| [Section 3.3: Events and messages](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L1002) |   ✅   | Also with `send-spoe-group`                                                      |
| [Section 3.4: Actions](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L1053)             |   ✅   | `SetVar` and `UnsetVar` in all scopes                                            |
| [Section 3.5: Errors](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L1102)              |   ✅   |                                                                                  |
| Headers of the client and the backend                                                                 |   ✅   | Package `headers`. To set those that HAProxy has no rule for needs HAProxy 3.4   |
| Fragmentation and `async`                                                                             |   ❌   | HAProxy 3.1 removed both                                                         |

## Interoperability

[docs/interop](docs/interop/README.md) has the results for each version of HAProxy, from 2.8 to 3.5, what to know about
them, and how other SPOP libraries compare. It also says how to run the tests.

## Thanks

This library began as a fork of [negasus/haproxy-spoe-go](https://github.com/negasus/haproxy-spoe-go) by Andrew Privalov.

The mascot is based on the Go gopher, designed by [Renée French](https://reneefrench.blogspot.com/) and licensed under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
