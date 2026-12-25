// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Command peers runs an agent made with another library, which answers every
// message by setting a variable in the transaction for each of its arguments.
//
//	go run . negasus 127.0.0.1:9000
package main

import (
	"context"
	"log"
	"net"
	"net/netip"
	"os"

	criteo "github.com/criteo/haproxy-spoe-go"
	"github.com/dropmorepackets/haproxy-go/pkg/encoding"
	dropmorepackets "github.com/dropmorepackets/haproxy-go/spop"
	"github.com/negasus/haproxy-spoe-go/action"
	negasus "github.com/negasus/haproxy-spoe-go/agent"
	"github.com/negasus/haproxy-spoe-go/logger"
	"github.com/negasus/haproxy-spoe-go/request"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: peers negasus|criteo|dropmorepackets address")
	}

	listener, err := net.Listen("tcp", os.Args[2])
	if err != nil {
		log.Fatal(err)
	}

	switch os.Args[1] {
	case "negasus":
		err = serveNegasus(listener)
	case "criteo":
		err = serveCriteo(listener)
	case "dropmorepackets":
		err = serveDropMorePackets(listener)
	default:
		log.Fatalf("unknown library %q", os.Args[1])
	}

	log.Fatal(err)
}

func serveNegasus(listener net.Listener) error {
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

func serveCriteo(listener net.Listener) error {
	return criteo.New(func(messages *criteo.MessageIterator) (actions []criteo.Action, err error) {
		for messages.Next() {
			for args := messages.Message.Args; args.Next(); {
				actions = append(actions, criteo.ActionSetVar{Name: args.Arg.Name, Scope: criteo.VarScopeTransaction, Value: args.Arg.Value})
			}
		}

		return actions, messages.Error()
	}).Serve(listener)
}

func serveDropMorePackets(listener net.Listener) error {
	handler := func(_ context.Context, w *encoding.ActionWriter, m *encoding.Message) {
		entry := encoding.AcquireKVEntry()
		defer encoding.ReleaseKVEntry(entry)

		for m.KV.Next(entry) {
			var err error

			switch name := string(entry.NameBytes()); v := entry.Value().(type) {
			case nil:
				err = w.SetNull(encoding.VarScopeTransaction, name)
			case bool:
				err = w.SetBool(encoding.VarScopeTransaction, name, v)
			case int32:
				err = w.SetInt32(encoding.VarScopeTransaction, name, v)
			case uint32:
				err = w.SetUInt32(encoding.VarScopeTransaction, name, v)
			case int64:
				err = w.SetInt64(encoding.VarScopeTransaction, name, v)
			case uint64:
				err = w.SetUInt64(encoding.VarScopeTransaction, name, v)
			case string:
				err = w.SetString(encoding.VarScopeTransaction, name, v)
			case []byte:
				err = w.SetBinary(encoding.VarScopeTransaction, name, v)
			case netip.Addr:
				err = w.SetAddr(encoding.VarScopeTransaction, name, v)
			default:
				log.Printf("%s is %T", name, v)
			}

			if err != nil {
				log.Print(err)
			}
		}
	}

	agent := dropmorepackets.Agent{Handler: dropmorepackets.HandlerFunc(handler)}

	return agent.Serve(listener)
}
