<!--
SPDX-FileCopyrightText: 2026 The go-spop Maintainers

SPDX-License-Identifier: MIT
-->

# Interoperability

These tests use the library with HAProxy, and with agents made with other libraries. Each directory has the tests with
one of them, and a README with what to know when you use it. It marks each **spec violation**, with a link to the
section of the [SPOE specification](https://www.haproxy.org/download/3.4/doc/SPOE.txt). Other versions may differ.

## HAProxy, for the agent

| Directory                    | Tested with                                      | Result                                                                            | Needs  |
| ---------------------------- | ------------------------------------------------ | --------------------------------------------------------------------------------- | ------ |
| [haproxy](haproxy/README.md) | 2.8.34, 3.0.33, 3.2.29, 3.3.20, 3.4.10 and 3.5.1 | Works. The agent can choose the headers to the backend and the client from 3.4 on | Docker |

HAProxy lets requests through when an agent fails, unless its configuration says otherwise. Read the
[settings](haproxy/README.md#settings) which matter for authentication first.

## Agents made with other libraries, for the client of `spoptest`

| Directory                                    | Library                                                                     | Version   | Result                                                            | Needs |
| -------------------------------------------- | --------------------------------------------------------------------------- | --------- | ----------------------------------------------------------------- | ----- |
| [negasus](negasus/README.md)                 | [negasus/haproxy-spoe-go](https://github.com/negasus/haproxy-spoe-go)       | 1.1.0     | Works, but can't answer with IP addresses                         |       |
| [criteo](criteo/README.md)                   | [criteo/haproxy-spoe-go](https://github.com/criteo/haproxy-spoe-go)         | 1.0.8     | Works with three options, but not with negative numbers           |       |
| [dropmorepackets](dropmorepackets/README.md) | [dropmorepackets/haproxy-go](https://github.com/dropmorepackets/haproxy-go) | 0.2.0     | Works, except for several messages in a frame and for disconnects |       |
| [haproxy-spoe-rs](haproxy-spoe-rs/README.md) | [haproxy-spoe-rs](https://github.com/git001/haproxy-spoe-rs)                | `07a7e2f` | Works                                                             | Cargo |

These agents were only tried with the client, not behind HAProxy.

## Running the tests

```shell
test/interop/run.sh                                       # all of them
test/interop/run.sh haproxy negasus                       # those of some directories
test/interop/haproxy/run.sh -run TestAuth                 # those of one, with flags for go test
SPOP_INTEROP_HAPROXY=3.4,3.5 test/interop/haproxy/run.sh  # only these versions of HAProxy
```

They need Go, and what the tables say. Docker has to be on Linux, since the containers use the network of the host.

This directory is a Go module of its own, so `go test ./...` in the root of the repository doesn't run them. Within this
module, they don't run with `go test -short`. Without it, they fail if something they need is missing.

## Not tried yet

- HAProxy 3.1, 2.9 and older than 2.8, HAProxy Enterprise, and TLS between HAProxy and the agent.
- [haproxy-spoa-dotnet](https://github.com/haproxytech/haproxy-spoa-dotnet), and
  [spoa-example](https://github.com/haproxy/spoa-example), which is in C.
- Finished agents such as [coraza-spoa](https://github.com/corazawaf/coraza-spoa) and
  [crowdsec](https://github.com/crowdsecurity/cs-haproxy-spoa-bouncer). The first uses dropmorepackets/haproxy-go 0.2.0,
  and the second 0.1.1.
