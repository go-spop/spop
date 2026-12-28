<!--
SPDX-FileCopyrightText: 2026 The go-spop Maintainers

SPDX-License-Identifier: MIT
-->

# dropmorepackets/haproxy-go

[dropmorepackets/haproxy-go](https://github.com/dropmorepackets/haproxy-go) is a library for agents in Go. Among others,
[coraza-spoa](https://github.com/corazawaf/coraza-spoa) and
[crowdsec](https://github.com/crowdsecurity/cs-haproxy-spoa-bouncer) use it.

Where it departs from the specification, this page says **spec violation** and links to the section. Everything else is
allowed.

## Version 0.2.0

Tested with the client of package `spoptest`, in the role of HAProxy, against an agent that returns each argument as a
variable: [agent](agent).

### Before you start

- **Use one message for each event,** or stop after the last argument that you expect. Otherwise `KV.Next` goes on into
  the next message, and returns its name as an argument.

  **Spec violation:** the number of arguments is in front of them, and all messages of an event are in one frame:
  [SPOE Section 3.3](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L1002).

### Things to know

#### Spec violations

- **A disconnect of HAProxy isn't answered,** and the connection stays open until HAProxy closes it. `Client.Disconnect`
  waits until the deadline of its connection, so set one first.

  **Spec violation:** the agent replies with AGENT-DISCONNECT and closes the connection:
  [SPOE Section 3.2.8](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L956).
- **An answer that is too big is dropped,** and HAProxy waits for the timeout.

  **Spec violation:** each NOTIFY has to be acknowledged:
  [SPOE Section 3.4](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L1053), or the agent has to disconnect:
  [SPOE Section 3.2.9](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L979).
- **Any version is accepted,** also if only 1.0 is offered.

  **Spec violation:** the version must not be higher than what is offered:
  [SPOE Section 3.2.5](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L905).

#### Allowed, but good to know

- **Frames without FIN are accepted** as if they were complete. HAProxy 3.1 and later don't send those, and older
  versions only to an agent that says it supports fragmentation. This library refuses them with status 10.
- **All integers are sent as `int64`,** so the largest `uint64` is -1. HAProxy does the same with it.
- **All errors have status 99.**
