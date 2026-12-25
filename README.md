<!--
SPDX-FileCopyrightText: 2019 Andrew Privalov
SPDX-FileCopyrightText: 2026 The go-spop Authors

SPDX-License-Identifier: MIT
-->

# HAProxy SPOP Library [![Go Report Card](https://goreportcard.com/badge/github.com/go-spop/spop)](https://goreportcard.com/report/github.com/go-spop/spop) ![](https://github.com/go-spop/spop/workflows/Test/badge.svg)

Terms from the [HAProxy SPOE specification]:

```
* SPOE : Stream Processing Offload Engine.

    A SPOE is a filter talking to servers managed by a SPOA to offload the
    stream processing. An engine is attached to a proxy. A proxy can have
    several engines. Each engine is linked to an agent and only one.

* SPOA : Stream Processing Offload Agent.

    A SPOA is a service that will receive info from a SPOE to offload the
    stream processing. An agent manages several servers. It uses a backend to
    reference all of them. By extension, these servers can also be called
    agents.

* SPOP : Stream Processing Offload Protocol, used by SPOEs to talk to SPOA
         servers.

    This protocol is used by engines to talk to agents. It is an in-house
    binary protocol described in this documentation.
```

This library implements SPOP to implement a SPOA in go.

## Compatibility

Tested with HAProxy 2.8, 3.0, 3.2, 3.3, 3.4 and 3.5. [docs/interop](docs/interop/README.md) has the results,
what to know about each version, and how other SPOP libraries compare.

The library supports the capability `pipelining`. HAProxy removed `async` and payload fragmentation in 3.1,
and neither is implemented here. HAProxy 3.0 and older only split a frame for an agent that supports it, so
set `no option send-frag-payload` there to get an error at once for what doesn't fit in one.

## Install

```
go get -u github.com/go-spop/spop
```

## Example

Section 2.5 of the [HAProxy SPOE specification] describes a simple IP reputation service:

> Here is a simple but complete example that sends client-ip address to a ip
  reputation service. This service can set the variable "ip_score" which is an
  integer between 0 and 100, indicating its reputation (100 means totally safe
  and 0 a blacklisted IP with no doubt).

Example implementation in go:

```go
package main

import (
	"context"
	"errors"
	"log"
	"math/rand"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

    "github.com/go-spop/spop/action"
    "github.com/go-spop/spop/agent"
    "github.com/go-spop/spop/logger"
    "github.com/go-spop/spop/request"
)

func main() {

	log.Print("listen 3000")

	listener, err := net.Listen("tcp4", "127.0.0.1:3000")
	if err != nil {
		log.Printf("error create listener, %v", err)
		os.Exit(1)
	}
	defer listener.Close()

	a := agent.New(handler, logger.NewDefaultLog())

	// Drain on SIGINT/SIGTERM: stop accepting, let in-flight handlers finish
	// and their ACKs go out, say goodbye on every connection, then close.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Serve returns as soon as the listener closes, before the drain finishes.
	// main waits on drained so the process does not exit; and kill the
	// Shutdown goroutine; mid-drain.
	drained := make(chan struct{})

	go func() {
		defer close(drained)
		<-ctx.Done()

		grace, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := a.Shutdown(grace); err != nil {
			log.Printf("shutdown did not finish in time: %v\n", err)
		}
	}()

	if err := a.Serve(listener); err != nil && !errors.Is(err, agent.ErrShutdown) {
		log.Printf("error agent serve: %+v\n", err)
		return
	}

	// Serve only returns ErrShutdown once Shutdown has been called, so this is
	// reached only when something is actually draining.
	<-drained
}

func handler(ctx context.Context, req *request.Request) {

	// ctx is cancelled when the connection goes away or the agent shuts down.
	// A handler doing slow work should select on ctx.Done() and give up.

	log.Printf("handle request EngineID: '%s', StreamID: '%d', FrameID: '%d' with %d messages\n", req.EngineID, req.StreamID, req.FrameID, req.Messages.Len())

	messageName := "get-ip-reputation"

	mes, err := req.Messages.GetByName(messageName)
	if err != nil {
		log.Printf("message %s not found: %v", messageName, err)
		return
	}

	ipValue, ok := mes.KV.Get("ip")
	if !ok {
		log.Printf("var 'ip' not found in message")
		return
	}

	ip, ok := ipValue.(net.IP)
	if !ok {
		log.Printf("var 'ip' has wrong type. expect IP addr")
		return
	}

	ipScore := rand.Intn(100)

	log.Printf("IP: %s, send score '%d'", ip.String(), ipScore)

	req.Actions.SetVar(action.ScopeSession, "ip_score", ipScore)
}
```

## Authentication and headers

[examples/auth](examples/auth) is an authentication service, with the configuration of HAProxy for it. It
allows, redirects or denies a request, reads all headers of the client and the backend, and changes what
each of them gets.

SPOP has no headers of its own. HAProxy sends them as an argument, and a rule applies the variable that the
agent sets. The package `headers` reads and writes the binary form of both:

| Headers                 | In the configuration of HAProxy                            | Needs HAProxy |
| ----------------------- | ---------------------------------------------------------- | ------------- |
| From the client         | `args headers=req.hdrs_bin`, `on-frontend-http-request`    | Any           |
| From the backend        | `args headers=res.hdrs_bin`, `on-http-response`            | Any           |
| To the backend          | `http-request set-headers-bin var(txn.auth.headers)`       | 3.4           |
| To the client           | `http-response add-headers-bin var(txn.auth.headers)`      | 3.4           |
| Either, one at a time   | `http-request set-header Remote-User %[var(txn.auth.user)]` | Any          |

**HAProxy lets requests through when an agent is down, slow or fails,** unless its configuration denies what
the agent hasn't allowed. [Read this first](docs/interop/haproxy.md#before-you-start).

## API

### Messages

Getting request data is possible through `Request.Messages`

#### Len() int

Returns count of messages in request

```
count := request.Messages.Len()
```

#### GetByName(name string) (*Message, error)

Returns message by name and error if not exists

```
mes, err := request.Messages.GetByName("get-ip-reputation")
```

#### GetByIndex(idx int) (*Message, error)

Returns message by index and error if not exists

```
mes, err := request.Messages.GetByIndex(0)
```

### Message

Represents one message, sent by HAProxy

Message has two fields
- Name string
- KV   *kv.KV

KV contains key-value data of message

### Actions

Actions is used for sending a response to HAProxy

#### SetVar(scope Scope, name string, value any)

Set variable with `name` to `value` in specific `scope` (see bellow)

```
request.Actions.SetVar(action.ScopeSession, "ip_score", 10)
```

#### UnsetVar(scope Scope, name string)

Unset variable with `name` in specific `scope`

```
request.Actions.UnsetVar(action.ScopeSession, "ip_score")
```

#### Actions Scopes
- ScopeProcess
- ScopeSession
- ScopeTransaction
- ScopeRequest
- ScopeResponse

#### Request.Check() error

Returns an error if the actions can't be sent, because they are larger than `max-frame-size` or have a value
of a type that isn't supported. Without it, such an answer ends the connection, and other requests on it fail.

```
if err := request.Check(); err != nil {
	request.Actions.Reset()
}
```

### KV (key-value)

Contains message key-value data sent by HAProxy

#### Get(key string) (any, bool)

Returns value by name. If key doesn't exist, last returned value will be set to False

```
ipValue, ok := message.KV.Get("ip")
```

[HAProxy SPOE specification]: https://www.haproxy.org/download/3.4/doc/SPOE.txt