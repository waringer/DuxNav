package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The resource objects in Git carry the current version information
// without a version: a change to it needs go run ./cmd/genicon.
func TestSysoCurrent(t *testing.T) {
	vi, err := versionInfo("")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range sysoArchs {
		name := filepath.Join("..", "duxnav", "duxnav_windows_"+a.name+".syso")
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(b, vi) {
			t.Errorf("%s lacks the current version information; run go run ./cmd/genicon", name)
		}
	}
}

// A tag that is no release tag is refused.
func TestVersionInfoBadTag(t *testing.T) {
	for _, tag := range []string{"v1.2.3", "Alpha-2026-12-13", "dev"} {
		if _, err := versionInfo(tag); err == nil {
			t.Errorf("%q accepted", tag)
		}
	}
}
