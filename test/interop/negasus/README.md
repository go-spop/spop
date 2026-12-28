<!--
SPDX-FileCopyrightText: 2026 The go-spop Maintainers

SPDX-License-Identifier: MIT
-->

# negasus/haproxy-spoe-go

[negasus/haproxy-spoe-go](https://github.com/negasus/haproxy-spoe-go) is a library for agents in Go. This library began
as a fork of it.

Where it departs from the specification, this page says **spec violation** and links to the section. Everything else is
allowed.

## Version 1.1.0

Tested with the client of package `spoptest`, in the role of HAProxy, against an agent that returns each argument as a
variable: [agent](agent). Values of all types arrive, and all but addresses come back unchanged.

### Things to know

#### Spec violations

- **An answer with an address is never sent.** `SetVar` with a `net.IP` only logs an error, and HAProxy waits for the
  timeout. Send the address as a string. The same goes for any other value that isn't supported.

  **Spec violation:** each NOTIFY has to be acknowledged:
  [SPOE Section 3.4](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L1053), or the agent has to disconnect:
  [SPOE Section 3.2.9](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L979).
- **Any version is accepted,** also if only 1.0 is offered. The answer is always 2.0.

  **Spec violation:** the version must not be higher than what is offered:
  [SPOE Section 3.2.5](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L905).
- **Answers that are too big are sent.** HAProxy has to close the connection, and other requests on it fail. Keep them
  small.

  **Spec violation:** the agreed maximum is for all frames:
  [SPOE Section 3.2.5](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L905).
- **Errors close the connection** without a reason.

  **Spec violation:** AGENT-DISCONNECT with the reason comes first:
  [SPOE Section 3.2.9](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L979).

#### Allowed, but good to know

- **Frames without FIN are accepted** as if they were complete. HAProxy 3.1 and later don't send those, and older
  versions only to an agent that says it supports fragmentation. This library refuses them with status 10.
- **The capability `async` is announced,** which HAProxy no longer has. It is ignored.
