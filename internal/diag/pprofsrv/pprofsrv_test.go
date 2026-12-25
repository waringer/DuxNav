package pprofsrv

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCheckLoopback(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:6060": true,
		"[::1]:6060":     true,
		"localhost:6060": true,
		"0.0.0.0:6060":   false,
		":6060":          false,
		"192.168.1.5:80": false,
		"example.com:80": false,
		"127.0.0.1":      false, // no port
	} {
		if err := CheckLoopback(addr); (err == nil) != ok {
			t.Errorf("CheckLoopback(%q) = %v, want ok %v", addr, err, ok)
		}
	}
}

func TestPprofGoroutines(t *testing.T) {
	srv := httptest.NewServer(Mux())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/debug/pprof/goroutine?debug=2")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "goroutine ") {
		t.Fatalf("status %d, body %.200q", resp.StatusCode, body)
	}
}

// goroutines fetches the goroutine dump of the server at addr; an error if
// none answers.
func goroutines(addr string) error {
	c := http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(URL(addr) + "goroutine?debug=2")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "goroutine ") {
		return fmt.Errorf("unexpected answer: %s", resp.Status)
	}
	return nil
}

// freeAddr returns a loopback address with a port nothing listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

func TestServerStartStop(t *testing.T) {
	var s Server
	defer s.Stop()
	addr := freeAddr(t)
	if err := s.Start(addr); err != nil {
		t.Fatal(err)
	}
	if s.Addr() != addr {
		t.Fatalf("Addr = %q, want %q", s.Addr(), addr)
	}
	if err := goroutines(addr); err != nil {
		t.Fatalf("running: %v", err)
	}
	// Another address: the old one is free again.
	addr2 := freeAddr(t)
	if err := s.Start(addr2); err != nil {
		t.Fatal(err)
	}
	if err := goroutines(addr2); err != nil {
		t.Fatalf("moved: %v", err)
	}
	if err := goroutines(addr); err == nil {
		t.Fatalf("the old address %s still answers", addr)
	}
	s.Stop()
	if s.Addr() != "" {
		t.Fatalf("Addr after Stop = %q", s.Addr())
	}
	if err := goroutines(addr2); err == nil {
		t.Fatalf("%s still answers after Stop", addr2)
	}
}

func TestServerErrors(t *testing.T) {
	var s Server
	defer s.Stop()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := s.Start(ln.Addr().String()); err == nil {
		t.Fatal("a port in use: no error")
	}
	if s.Addr() != "" {
		t.Fatalf("Addr after a failed start = %q", s.Addr())
	}
	if err := s.Start("0.0.0.0:0"); err == nil || !strings.Contains(err.Error(), "loopback") {
		t.Fatalf("not loopback: err = %v", err)
	}
}

// TestServerSeq: a Set that comes late, with an older seq, changes nothing.
func TestServerSeq(t *testing.T) {
	var s Server
	defer s.Stop()
	addr := freeAddr(t)
	if got, err := s.Set(2, ""); got != "" || err != nil {
		t.Fatalf("Set(2, off) = %q, %v", got, err)
	}
	if got, err := s.Set(1, addr); got != "" || err != nil {
		t.Fatalf("late Set(1, on) = %q, %v; want it ignored", got, err)
	}
	if err := goroutines(addr); err == nil {
		t.Fatal("a late Set started the server")
	}
	if got, err := s.Set(3, addr); got != addr || err != nil {
		t.Fatalf("Set(3, on) = %q, %v", got, err)
	}
}

// TestServerHost: a page whose name was made to lead to this computer (DNS
// rebinding) sends its own name as host and gets nothing.
func TestServerHost(t *testing.T) {
	var s Server
	defer s.Stop()
	addr := freeAddr(t)
	if err := s.Start(addr); err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]int{
		addr:               http.StatusOK,
		"localhost:6060":   http.StatusOK,
		"LOCALHOST":        http.StatusOK, // port 80 is left out
		"127.0.0.1":        http.StatusOK,
		"[::1]":            http.StatusOK,
		"[::1]:6060":       http.StatusOK,
		"example.com:6060": http.StatusForbidden,
		"example.com":      http.StatusForbidden,
		"192.168.1.5:6060": http.StatusForbidden,
	} {
		req, err := http.NewRequest(http.MethodGet, URL(addr)+"cmdline", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		c := http.Client{Timeout: 5 * time.Second}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("host %q: status %d, want %d", host, resp.StatusCode, want)
		}
	}
}
