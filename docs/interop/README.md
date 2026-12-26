<!--
SPDX-FileCopyrightText: 2026 The go-spop Maintainers

SPDX-License-Identifier: MIT
-->

# Interoperability

What this library has been tried with, and what to know when you use it with each. The pages mark each **spec violation**, with a link to
the section of the [SPOE specification](https://www.haproxy.org/download/3.4/doc/SPOE.txt). Other versions may differ.

## HAProxy, for `agent`

| [HAProxy](haproxy.md) | Authentication | Headers to the backend and client | Reads all headers |
| --------------------- | -------------- | --------------------------------- | ----------------- |
| 3.5.1                 | Yes            | Most, chosen by the agent         | Yes               |
| 3.4.10                | Yes            | Most, chosen by the agent         | Yes               |
| 3.3.20                | Yes            | Those named in the configuration  | Yes               |
| 3.2.29                | Yes            | Those named in the configuration  | Yes               |
| 3.0.33                | Yes            | Those named in the configuration  | Yes               |
| 2.8.34                | Yes            | Those named in the configuration  | Yes               |

HAProxy leaves a few of the headers that the agent chooses out, such as `Connection`: see [versions 3.4.10 and 3.5.1](haproxy.md#versions-3410-and-351).

With each of them, the agent allowed, redirected and denied requests, told the backend who the user is, removed what the client claimed
about that, and read and changed the response. Requests were denied when the agent was down, too slow, or gave an answer that can't be
used. Values of all types, limits, health checks and shutdown were tried too.

### Settings

HAProxy lets requests through when an agent fails, unless its configuration says otherwise. These matter for authentication:

| Setting                                                                | Without it                                                         |
| ---------------------------------------------------------------------- | ------------------------------------------------------------------ |
| `http-request deny unless { var(txn.auth.allow) -m bool }`             | **Requests get through** when the agent is down or slow            |
| `http-request del-header` for each header the backend trusts           | **Anyone can say who they are**                                    |
| `http-response deny unless { var(txn.auth.checked) -m bool }`          | Responses get through unchanged when the agent fails at that point |
| `option set-on-error error`, the name that the agent uses too          | Rules for errors only see those of handlers, and no timeouts       |
| `no option send-frag-payload`, for 3.0 and older                       | A question that is too big waits for the timeout                   |

The [example](../../examples/auth) has the first four.

## Agents made with other libraries, for `client`

| Library                                               | Version   | Result                                                             |
| ----------------------------------------------------- | --------- | ------------------------------------------------------------------ |
| [negasus/haproxy-spoe-go](negasus.md)                 | 1.1.0     | Works, but can't answer with IP addresses                          |
| [criteo/haproxy-spoe-go](criteo.md)                   | 1.0.8     | Works with three options, but not with negative numbers            |
| [dropmorepackets/haproxy-go](dropmorepackets.md)      | 0.2.0     | Works, except for several messages in a frame and for disconnects  |
| [haproxy-spoe-rs](haproxy-spoe-rs.md)                 | `07a7e2f` | Works                                                              |

By default the client does as the specification says. Only the agent of criteo needs something else:

| Setting                                 | Without it                                                     |
| --------------------------------------- | -------------------------------------------------------------- |
| `spoptest.WithAnyInteger()`               | `Hello` fails, as `max-frame-size` has the wrong type          |
| `spoptest.WithCapabilities("pipelining")` | The agent closes the connection                                |
| `spoptest.WithEngineID("…")`              | The agent closes the connection                                |

These agents were only tried with `client`, not behind HAProxy.

## Run the tests

They need Docker on Linux, since the containers use the network of the host, and Go. Cargo is needed for haproxy-spoe-rs, which is skipped
without it.

```shell
make interop                                        # everything
SPOP_INTEROP_HAPROXY=3.4,3.5 make interop           # only these versions of HAProxy
go test -tags=interop -run=TestPeers ./interop      # only the other libraries
make interop-record                                 # replace the fixtures in frame/testdata/haproxy
```

The tests without Docker replay these fixtures, which are frames that each version of HAProxy has sent.

## Try it by hand

Run these in the root of the repository, each in its own terminal. The first is the agent, the second a backend that shows what it gets,
and the third HAProxy.

```shell
go run ./examples/auth
docker run --rm --network=host traefik/whoami --port 3000
docker run --rm --network=host --volume "$PWD/examples/auth:/cfg:ro" --workdir /cfg haproxy:3.4 haproxy -db -f haproxy.cfg
```

For HAProxy 3.1 to 3.3 use `haproxy-3.3.cfg`. For older ones also change `mode spop` in it to `mode tcp`.

```shell
curl -i http://127.0.0.1:8080/                                                      # 302 to the login page
curl -i -H 'Cookie: session=wrong' http://127.0.0.1:8080/                           # 401
curl -i -H 'Cookie: session=john-secret' -H 'Remote-User: admin' http://127.0.0.1:8080/   # 200, and the backend sees john
```

Stop the agent and repeat the last one: it has to be a 503.

## Not tried yet

- HAProxy 3.1, 2.9 and older than 2.8, HAProxy Enterprise, and TLS between HAProxy and the agent.
- [haproxy-spoa-dotnet](https://github.com/haproxytech/haproxy-spoa-dotnet), and [spoa-example](https://github.com/haproxy/spoa-example), which is in C.
- Finished agents such as [coraza-spoa](https://github.com/corazawaf/coraza-spoa) and
  [crowdsec](https://github.com/crowdsecurity/cs-haproxy-spoa-bouncer). The first uses dropmorepackets/haproxy-go 0.2.0, and the second 0.1.1.
