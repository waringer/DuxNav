// Package instance keeps DuxNav to one process per configuration
// directory. The first process becomes the primary instance and listens
// for messages; later starts hand their paths to it and exit.
package instance

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// Message is what a later start sends to the primary instance.
type Message struct {
	Paths []string `json:"paths"` // absolute; empty: just bring the window to the front
	PID   int      `json:"pid"`   // of the sender (diagnostics)
	// Quiet: a start by Windows at sign-in found DuxNav running; nothing
	// to open, the window stays where it is (W1c).
	Quiet bool `json:"quiet,omitempty"`
}

// ErrUnreachable is returned when another instance exists but did not
// accept the message in time.
var ErrUnreachable = errors.New("running instance does not answer")

// Timeout is how long Start tries to reach a running instance.
var Timeout = 5 * time.Second

// pipeName derives the endpoint name from key (the configuration
// directory), so that a portable copy runs side by side.
func pipeName(key string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(key)))
	return `\\.\pipe\DuxNav-` + hex.EncodeToString(sum[:8])
}
