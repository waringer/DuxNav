package main

import (
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/instance"
)

// TestTakeAutostart: --autostart is taken out before the flags are
// parsed; after -- it is a path.
func TestTakeAutostart(t *testing.T) {
	for _, c := range []struct {
		in    []string
		want  []string
		found bool
	}{
		{[]string{"duxnav", "--autostart"}, []string{"duxnav"}, true},
		{[]string{"duxnav", `C:\x`}, []string{"duxnav", `C:\x`}, false},
		{[]string{"duxnav", "--", "--autostart"}, []string{"duxnav", "--", "--autostart"}, false},
	} {
		got, found := takeAutostart(c.in)
		if !slices.Equal(got, c.want) || found != c.found {
			t.Errorf("takeAutostart(%q) = %q %v, want %q %v", c.in, got, found, c.want, c.found)
		}
	}
}

// TestRemotePaths: a quiet message (Windows at sign-in) does nothing; a
// message without paths still brings the window to the front.
func TestRemotePaths(t *testing.T) {
	if _, ok := remotePaths(instance.Message{Quiet: true}); ok {
		t.Error("a quiet start acts")
	}
	if p, ok := remotePaths(instance.Message{}); !ok || p != nil {
		t.Errorf("an empty start: %q %v", p, ok)
	}
	if p, ok := remotePaths(instance.Message{Paths: []string{`C:\x`}}); !ok || len(p) != 1 {
		t.Errorf("a start with a path: %q %v", p, ok)
	}
}
