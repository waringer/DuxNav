// Package pprofsrv serves the pprof handlers on a loopback address, for
// finding where DuxNav hangs: the server runs on its own goroutines and
// still answers when the UI does not.
package pprofsrv

import (
	"fmt"
	"net"
	"net/http"
	"net/http/pprof"
	"strconv"
	"strings"
	"sync"
)

// Env names the environment variable that starts the server at a fixed
// address, e.g. DUXNAV_PPROF=127.0.0.1:6060; it takes precedence over the
// settings. http://127.0.0.1:6060/debug/pprof/goroutine?debug=2 shows
// where every goroutine stands.
const Env = "DUXNAV_PPROF" //i18n:skip a name

// Host is the address the settings let the server listen on.
const Host = "127.0.0.1"

// Addr returns the address of the server at port on Host.
func Addr(port int) string { return net.JoinHostPort(Host, strconv.Itoa(port)) }

// URL returns the address of the pprof index of a server at addr.
func URL(addr string) string { return "http://" + addr + "/debug/pprof/" }

// CheckLoopback accepts only addresses on the loopback interface: the
// profiles show paths and memory contents and must not reach the network.
func CheckLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if !isLoopback(host) {
		return fmt.Errorf("%s: only loopback addresses (127.0.0.1, [::1], localhost) are allowed", addr)
	}
	return nil
}

// isLoopback reports whether host, without a port, names the loopback
// interface.
func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// loopbackOnly refuses requests for another host than the loopback
// interface: a web page can make its own name lead to it (DNS rebinding) and
// would read the profiles in the browser of the user.
func loopbackOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil { // no port
			host = strings.TrimSuffix(strings.TrimPrefix(r.Host, "["), "]")
		}
		if !isLoopback(host) {
			http.Error(w, "only for this computer", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// Mux serves the pprof handlers under /debug/pprof/.
func Mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return mux
}

// Server is a pprof server that can be started, moved and stopped while
// the program runs. Its methods may be called from any goroutine; they
// block for the network, so not from the UI goroutine.
type Server struct {
	mu   sync.Mutex
	srv  *http.Server
	addr string // where srv listens; "" if it does not run
	seq  uint64 // of the last Set that was carried out
}

// Set makes the server listen on addr, or stops it for "": a server at
// another address stops first. seq orders calls made one after another
// from goroutines that may run in any order: a call with a seq below that
// of one already carried out changes nothing. Set returns the address the
// server listens on afterwards ("" if none) and why it could not start.
func (s *Server) Set(seq uint64, addr string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq < s.seq {
		return s.addr, nil
	}
	s.seq = seq
	if addr == s.addr {
		return s.addr, nil
	}
	s.stop()
	if addr == "" {
		return "", nil
	}
	if err := s.start(addr); err != nil {
		return "", err
	}
	return s.addr, nil
}

// Start makes the server listen on addr, as Set with the next seq.
func (s *Server) Start(addr string) error {
	s.mu.Lock()
	seq := s.seq + 1
	s.mu.Unlock()
	_, err := s.Set(seq, addr)
	return err
}

// Stop stops the server, as Set with the next seq and "".
func (s *Server) Stop() {
	s.mu.Lock()
	seq := s.seq + 1
	s.mu.Unlock()
	s.Set(seq, "")
}

// Addr returns the address the server listens on, "" if it does not run.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addr
}

// start listens on addr (loopback only) and serves in the background;
// s.mu is held and the server does not run.
func (s *Server) start(addr string) error {
	if err := CheckLoopback(addr); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: loopbackOnly(Mux())}
	go srv.Serve(ln)
	s.srv, s.addr = srv, ln.Addr().String()
	return nil
}

// stop closes the listener and the open connections, also a profile
// being recorded; s.mu is held.
func (s *Server) stop() {
	if s.srv != nil {
		s.srv.Close()
	}
	s.srv, s.addr = nil, ""
}
