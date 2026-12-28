// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Command agent runs an agent made with negasus/haproxy-spoe-go, which answers every message by setting a variable in the
// transaction for each of its arguments.
//
//	go run ./negasus/agent 127.0.0.1:9000
package main

import (
	"log"
	"net"
	"os"

	"github.com/negasus/haproxy-spoe-go/action"
	negasus "github.com/negasus/haproxy-spoe-go/agent"
	"github.com/negasus/haproxy-spoe-go/logger"
	"github.com/negasus/haproxy-spoe-go/request"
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
	return negasus.New(func(req *request.Request) {
		for i := range req.Messages.Len() {
			message, err := req.Messages.GetByIndex(i)
			if err != nil {
				log.Print(err)

				return
			}

			for _, item := range message.KV.Data() {
				req.Actions.SetVar(action.ScopeTransaction, item.Name, item.Value)
			}
		}
	}, logger.NewDefaultLog()).Serve(listener)
}
