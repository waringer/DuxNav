package main

import (
	"net"
	"testing"
)

// TestStartPprof: DUXNAV_PPROF starts the server at its address.
func TestStartPprof(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	startPprof(addr)
	defer envPprof.Stop()
	if got := envPprof.Addr(); got != addr {
		t.Fatalf("server at %q, want %q", got, addr)
	}
}
