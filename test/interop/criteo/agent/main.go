// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Command agent runs an agent made with criteo/haproxy-spoe-go, which answers every message by setting a variable in the
// transaction for each of its arguments.
//
//	go run ./criteo/agent 127.0.0.1:9000
package main

import (
	"log"
	"net"
	"os"

	criteo "github.com/criteo/haproxy-spoe-go"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: agent address")
	}

	listener, err := net.Listen("tcp", os.Args[1])
	if err != nil {
		log.Fatal(err)
	}

	log.Fatal(serve(listener))
}

func serve(listener net.Listener) error {
	return criteo.New(func(messages *criteo.MessageIterator) (actions []criteo.Action, err error) {
		for messages.Next() {
			for args := messages.Message.Args; args.Next(); {
				actions = append(actions, criteo.ActionSetVar{Name: args.Arg.Name, Scope: criteo.VarScopeTransaction, Value: args.Arg.Value})
			}
		}

		return actions, messages.Error()
	}).Serve(listener)
}
