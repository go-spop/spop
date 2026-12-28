<!--
SPDX-FileCopyrightText: 2026 The go-spop Maintainers

SPDX-License-Identifier: MIT
-->

# criteo/haproxy-spoe-go

[criteo/haproxy-spoe-go](https://github.com/criteo/haproxy-spoe-go) is a library for agents in Go, which is no longer
maintained.

Where it departs from the specification, this page says **spec violation** and links to the section. Everything else is
allowed.

## Version 1.0.8

Tested with the client of package `spoptest`, in the role of HAProxy, against an agent that returns each argument as a
variable: [agent](agent).

### Settings

By default the client does as the specification says. With this library it needs three options, each of which departs
from that, or adds what the specification leaves optional:

| Setting                                   | Without it                                            |
| ----------------------------------------- | ----------------------------------------------------- |
| `spoptest.WithAnyInteger()`               | `Hello` fails, as `max-frame-size` has the wrong type |
| `spoptest.WithCapabilities("pipelining")` | The agent closes the connection                       |
| `spoptest.WithEngineID("…")`              | The agent closes the connection                       |

```go
c := spoptest.NewClient(conn,
	spoptest.WithAnyInteger(),
	spoptest.WithCapabilities("pipelining"),
	spoptest.WithEngineID("example"),
)
```

### Things to know

#### Spec violations

- **`max-frame-size` has the wrong type,** and so has the status code when it disconnects. HAProxy accepts any integer.
  The client only does so for `max-frame-size`, with `WithAnyInteger`.

  **Spec violation:** both are UINT32:
  [SPOE Section 3.2.5](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L905) and
  [SPOE Section 3.2.9](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L979).
- **Negative numbers break the answer.** -1 makes a frame that can't be read, the lowest `int64` becomes 0, and so does
  the lowest `int32`. Large `uint64` values also make a frame that can't be read. Send these as strings.

  **Spec violation:** they have to be encoded as unsigned 64-bit varints:
  [SPOE Section 3.1](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L635).
- **An argument without a value can't be returned.** With nil there is no answer at all, and HAProxy waits for the
  timeout.

  **Spec violation:** each NOTIFY has to be acknowledged:
  [SPOE Section 3.4](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L1053).
- **`engine-id` is required,** or it closes the connection.

  **Spec violation:** it is optional:
  [SPOE Section 3.2.4](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L860).
- **`pipelining` is required** too. HAProxy always offers it, unless `no option pipelining` is set.

  **Spec violation:** `capabilities` can be empty, and an agent that can't go on has to say so with AGENT-DISCONNECT:
  [SPOE Section 3.2.4](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L860).
- **Answers that are too big are sent.**

  **Spec violation:** the agreed maximum is for all frames:
  [SPOE Section 3.2.5](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L905).
- **Errors are reported as 0,** which means normal.

  **Spec violation:** the status code is that of the error:
  [SPOE Section 3.2.9](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L979).

#### Allowed, but good to know

- **Frames without FIN are accepted** as if they were complete. HAProxy 3.1 and later don't send those, and older
  versions only to an agent that says it supports fragmentation. This library refuses them with status 10.
- **Integers become 64 bits wide.**
