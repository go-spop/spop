<!--
SPDX-FileCopyrightText: 2026 The go-spop Maintainers

SPDX-License-Identifier: MIT
-->

# haproxy-spoe-rs

[haproxy-spoe-rs](https://github.com/git001/haproxy-spoe-rs) is a library for agents in Rust.

Where it departs from the specification, this page says **spec violation** and links to the section. Everything else is
allowed.

## Commit 07a7e2f

Tested with the client of package `spoptest`, in the role of HAProxy, against an agent that returns each argument as a
variable: [agent](agent). Values of all types come back unchanged, and it refuses other versions with the right status.

### Things to know

#### Spec violations

- **Answers that are too big are sent.** HAProxy has to close the connection, and other requests on it fail. Keep them
  small.

  **Spec violation:** the agreed maximum is for all frames:
  [SPOE Section 3.2.5](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L905).
- **Frames that are too big or malformed close the connection** without a reason.

  **Spec violation:** AGENT-DISCONNECT with the reason comes first:
  [SPOE Section 3.2.9](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L979).

#### Allowed, but good to know

- **`get_message` returns only the first** message with a name.
- **Frames without FIN are accepted** as if they were complete. HAProxy 3.1 and later don't send those, and older
  versions only to an agent that says it supports fragmentation. This library refuses them with status 10.
- **Unknown frames are skipped,** which
  [SPOE Section 3.2.2](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L751) leaves open.
