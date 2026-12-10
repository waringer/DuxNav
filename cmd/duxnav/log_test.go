package main

import (
	"bytes"
	"log"
	"os"
	"regexp"
	"testing"
)

// TestLogTo: every line starts with date and time, also after the flags
// were cleared (as Gio does without a console).
func TestLogTo(t *testing.T) {
	flags := log.Flags()
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
		log.SetFlags(flags)
	})
	log.SetFlags(0)
	var buf bytes.Buffer
	logTo(&buf)
	log.Print("line")
	stamp := regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}\.\d{6} line\n$`)
	if !stamp.Match(buf.Bytes()) {
		t.Fatalf("log line %q has no date and time", buf.String())
	}
}
