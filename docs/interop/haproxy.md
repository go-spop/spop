<!--
SPDX-FileCopyrightText: 2026 The go-spop Maintainers

SPDX-License-Identifier: MIT
-->

# HAProxy

[HAProxy](https://www.haproxy.org) is what sends the questions that an agent answers, and is where the specification comes from. Its side
of the protocol was written anew in 3.1.

Where HAProxy departs from the specification, this page says **spec violation** and links to the section. Everything else is allowed.

## All versions

Tested with `agent` and `headers`, as an authentication service, with the images `haproxy:2.8` to `haproxy:3.5` of Docker. All of this
applies to 2.8.34, 3.0.33, 3.2.29, 3.3.20, 3.4.10 and 3.5.1.

### Before you start

- **Deny by default.** If the agent is down, too slow, or gives an answer that can't be used, HAProxy goes on as if there were no agent. So
  deny everything that the agent hasn't allowed, as [the example](../../examples/auth/haproxy.cfg) does:

  ```haproxy
  http-request deny deny_status 401 unless { var(txn.auth.allow) -m bool }
  ```
- **Ask the agent after your other rules,** with `http-request send-spoe-group`. A message with `event on-frontend-http-request` is sent
  before all `http-request` rules, so the agent sees `Host` and `X-Forwarded-For` as the client wrote them, also if a rule changes or
  rejects them afterwards. The [examples](https://pkg.go.dev/github.com/go-spop/spop#pkg-examples) have rules for these.
- **Remove headers that the backend trusts** before you set those of the agent, or a client can send its own `Remote-User`.
- **Deny the response by default too** if the agent has to see it. An error at that point lets it through as it is:

  ```haproxy
  http-response deny deny_status 502 unless { var(txn.auth.checked) -m bool }
  ```

  The handler has to set `checked` to true for the transaction once it has seen the response, or every response is denied.
- **Don't rely on `option set-on-error` alone.** A rule that denies when there is an error lets an answer without `allow` through. Use it
  to give errors another status, before the rule that denies the rest.
- **Use `ScopeTransaction`** for the result. A variable in `ScopeSession` is there for later requests on the same connection too, which
  can be those of someone else if there is a proxy in front.

### Error codes

`option set-on-error` sets a variable when there is no usable answer. These were seen:

| Code | Reason                                                                       |
| ---- | ---------------------------------------------------------------------------- |
| 1    | Timeout, also if the agent refused the handshake                             |
| 3    | The question is larger than `max-frame-size`                                 |
| 259  | The answer is larger than `max-frame-size`                                   |
| 355  | The handler failed, or the answer has a value of a type that isn't supported |

From 256, it is 256 plus a status code of [SPOE Section 3.5](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L1102).

### Answers that fail

If the handler returns an error, or an answer can't be sent, **only that request fails**. The limit for an answer is 16380 bytes by default,
for all actions together and the few bytes of the frame in front of them: its type, flags and identifiers. SPOP can't refuse a single
request, so HAProxy gets an answer without the actions of the handler:

- **The agent sets the variable for errors itself,** to 259 or 355. That only works if it has the same name as in the configuration, which
  is `error` unless you use `spop.WithErrorVariable("other")`. `spop.WithErrorHandler` can add to it.
- **HAProxy doesn't count it as an error.** It isn't in its log or its statistics, but in the log of the agent.

Without this, the agent would have to disconnect, and all other requests that wait on that connection would fail too.

### Things to know

#### Spec violations

- **The reason for refusing a handshake is not read.** HAProxy waits until `timeout processing` instead, and reports 1. Look in the log of
  the agent for the reason.

  **Spec violation:** the agent ends a failed handshake with AGENT-DISCONNECT: [SPOE Section 3.2.3](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L781).

#### Allowed, but good to know

- **Names of variables have a limit.** With scope and prefix, as in `txn.auth.user`, one of 64 characters or more is ignored without an error.
- **`uint64` becomes signed,** so the largest one is -1.
- **An argument without a value,** such as a header that isn't there, arrives as nil. Setting a variable to nil unsets it.
- **Integers arrive as `int64`,** addresses as `netip.Addr`.
- **`:authority` replaces `Host`** in HTTP/2 if they differ, without an error, so no rule can see that they did. In HTTP/1, a target with
  another host than `Host` is a 400, unless `option accept-unsafe-violations-in-http-request` is set.
- **Line breaks in a variable** are encoded as `%0D%0A` by `set-header` with `%[var(…)]`.
- **`spop.WithIdleTimeout` can fail requests,** when HAProxy sends one just as the agent closes the connection. It is off by default. With a
  short one, 2 of 30 requests failed.

## Versions 3.4.10 and 3.5.1

`set-headers-bin`, `add-headers-bin` and `del-headers-bin` are new in 3.4. With them the agent chooses the headers, and none have to be in
the configuration:

```haproxy
http-request deny deny_status 401 unless { var(txn.auth.allow) -m bool }
http-request del-headers-bin var(txn.auth.request_remove)
http-request set-headers-bin var(txn.auth.request_headers)
```

```go
set, err := headers.Headers{{Name: "Remote-User", Value: "john"}}.MarshalBinary()
remove, err := headers.Names{"X-Secret"}.MarshalBinary()
```

### Things to know

#### Allowed, but good to know

- **Always use `Headers.MarshalBinary`.** Line breaks are not encoded here, so a value that has them **adds headers of its own**. `MarshalBinary` returns an
  error for those. A list without an end is a 500.
- **`set-headers-bin` keeps only the last** of several headers with one name. Use `add-headers-bin` for `Set-Cookie`.
- **Some headers are left out** without an error, such as `Connection`, `Content-Length` and `Proxy-Authenticate`. See `Headers.MarshalBinary`.
- The differences since 3.1, below, apply too.

## Versions 3.2.29 and 3.3.20

Each header needs a variable and a rule. The agent can still read all of them with `req.hdrs_bin` and `res.hdrs_bin`.

```haproxy
http-request deny deny_status 401 unless { var(txn.auth.allow) -m bool }
http-request set-header Remote-User %[var(txn.auth.user)]
```

### Things to know

#### Spec violations

- **It stops without saying so.** HAProxy closes the connections when it stops. The agent treats that as normal.

  **Spec violation:** HAPROXY-DISCONNECT comes first: [SPOE Section 3.2.3](https://github.com/haproxy/haproxy/blob/v3.4.0/doc/SPOE.txt#L781).

#### Allowed, but good to know

- **The request and the response have different stream ids,** and the frame id is always 1. So `Request.StreamID` can't connect the two. Send
  something of your own in both messages, such as `unique-id`, or a variable that the agent set for the request.

## Versions 2.8.34 and 3.0.33

The backend of the agent needs `mode tcp`, and the `spoe-agent` needs `timeout hello` and `timeout idle`. Headers are as for 3.2.

### Things to know

#### Allowed, but good to know

- **Set `no option send-frag-payload`.** HAProxy only splits a large question for an agent that supports it, and this library doesn't. With
  the default it waits for the timeout and reports 1. With this option it reports 3 at once.
- **The request and the response have the same stream id,** with the frame ids 1 and 2. Don't depend on it, since that changed in 3.1.
- **They say when they stop,** with HAPROXY-DISCONNECT.
