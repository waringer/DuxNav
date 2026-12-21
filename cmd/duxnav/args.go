package main

import (
	"path/filepath"
	"strings"

	"github.com/waringer/DuxNav/internal/platform/autostart"
	"github.com/waringer/DuxNav/internal/platform/instance"
)

// startArg returns the path of the command line argument s as an
// absolute path. The shell runs `"duxnav.exe" "%V"`; for a drive root %V
// is `B:\`, and the backslash before the closing quote escapes it, so the
// argument arrives as `B:"`. The stray quote is dropped and a bare drive
// gets its root back (W1b).
func startArg(s string) string {
	if s == "" {
		return ""
	}
	s = strings.TrimRight(s, `"`)
	if len(s) == 2 && s[1] == ':' {
		s += `\`
	}
	if abs, err := filepath.Abs(s); err == nil {
		s = abs
	}
	return s
}

// startArgs is startArg for all arguments; empty ones are left out.
func startArgs(args []string) []string {
	var out []string
	for _, a := range args {
		if p := startArg(a); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// takeAutostart removes the switch autostart.Flag from args (before the
// flags are parsed, so the usage does not list it) and reports whether it
// was there: Windows started DuxNav at sign-in (W1c).
func takeAutostart(args []string) ([]string, bool) {
	out := args[:0:0]
	found := false
	for i, a := range args {
		if a == "--" {
			out = append(out, args[i:]...)
			break
		}
		if a == autostart.Flag {
			found = true
			continue
		}
		out = append(out, a)
	}
	return out, found
}

// remotePaths is what a message of a later start does here: the paths to
// open (empty: bring the window to the front), or nothing for a quiet one
// (another start by Windows at sign-in).
func remotePaths(m instance.Message) ([]string, bool) {
	if m.Quiet {
		return nil, false
	}
	return m.Paths, true
}
