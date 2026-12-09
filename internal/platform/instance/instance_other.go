//go:build !windows

package instance

import (
	"fmt"
	"os"
)

// Server is the primary instance. Outside Windows there is no check yet:
// every start is primary.
type Server struct{}

// Start always makes this process the primary instance (not implemented
// outside Windows yet).
func Start(key string, paths []string, handle func(Message)) (*Server, bool, error) {
	return &Server{}, false, nil
}

// Close does nothing.
func (s *Server) Close() {}

// Alert prints text to stderr.
func Alert(text string) { fmt.Fprintln(os.Stderr, text) }
