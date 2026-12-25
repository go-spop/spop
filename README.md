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

Supports HAProxy 3.2 and newer, which covers every branch carrying the SPOE
filter rewritten in 3.1: 3.2 LTS, 3.3 and 3.4 LTS.

Those branches negotiate one capability, `pipelining`, which is the one this
library advertises. HAProxy removed `async` and payload fragmentation in the
rewrite: it now sets the FIN bit on every frame it sends and closes the
connection on any frame received without it, so neither is implemented here.

Older branches speak the same protocol version and interoperate on the healthy
path, but 3.0 LTS and 2.x fragment payloads larger than `max-frame-size` by
default, which this library does not reassemble.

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

### KV (key-value)

Contains message key-value data sent by HAProxy

#### Get(key string) (any, bool)

Returns value by name. If key doesn't exist, last returned value will be set to False

```
ipValue, ok := message.KV.Get("ip")
```

[HAProxy SPOE specification]: https://www.haproxy.org/download/3.4/doc/SPOE.txt