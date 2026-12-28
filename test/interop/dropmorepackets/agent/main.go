// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

// Command agent runs an agent made with dropmorepackets/haproxy-go, which answers every message by setting a variable in the
// transaction for each of its arguments.
//
//	go run ./dropmorepackets/agent 127.0.0.1:9000
package main

import (
	"context"
	"log"
	"net"
	"net/netip"
	"os"

	"github.com/dropmorepackets/haproxy-go/pkg/encoding"
	dropmorepackets "github.com/dropmorepackets/haproxy-go/spop"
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
