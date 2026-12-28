package main

import (
	"flag"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestUpdateCommand: the command that starts the release just installed
// passes the version replaced in the environment, not as a flag: a release
// without the flag (as Alpha-2026-12-10.01) would end at flag.Parse. Its
// arguments are only the paths, as an older main parses them.
func TestUpdateCommand(t *testing.T) {
	const path = `C:\some dir\-file.txt`
	cmd := updateCommand(`C:\x\duxnav.exe`, "Alpha-2026-12-09.01", "", []string{path})
	old := flag.NewFlagSet("duxnav", flag.ContinueOnError) // a main without flags
	old.SetOutput(io.Discard)
	if err := old.Parse(cmd.Args[1:]); err != nil || old.Arg(0) != path {
		t.Fatalf("an older release parses %q: %v, first path %q", cmd.Args[1:], err, old.Arg(0))
	}
	two := updateCommand(`C:\x\duxnav.exe`, "", "", []string{path, `C:\b`})
	if !slices.Equal(two.Args[1:], []string{"--", path, `C:\b`}) {
		t.Fatalf("two paths: %q", two.Args[1:])
	}
	if !slices.Contains(cmd.Env, updatedFromEnv+"=Alpha-2026-12-09.01") {
		t.Fatalf("the version replaced is not in the environment")
	}
	if cmd := updateCommand(`C:\x\duxnav.exe`, "", "", nil); len(cmd.Args) != 1 || slices.ContainsFunc(cmd.Env, func(e string) bool {
		return len(e) > len(updatedFromEnv) && e[:len(updatedFromEnv)+1] == updatedFromEnv+"="
	}) {
		t.Fatalf("without an update: args %q", cmd.Args)
	}
}

// TestRestoredCommand: what came of a restore goes to the next start in the
// environment, and only then.
func TestRestoredCommand(t *testing.T) {
	if cmd := updateCommand("x.exe", "", `{"from":"a"}`, nil); !slices.Contains(cmd.Env, restoredEnv+`={"from":"a"}`) {
		t.Error("not in the environment")
	}
	if cmd := updateCommand("x.exe", "", "", nil); slices.ContainsFunc(cmd.Env, func(e string) bool { return strings.HasPrefix(e, restoredEnv+"=") }) {
		t.Error("in the environment without a restore")
	}
}

// TestTakeEnv: the version replaced is read once and removed, so
// programs DuxNav starts do not get it.
func TestTakeEnv(t *testing.T) {
	t.Setenv(updatedFromEnv, "Alpha-2026-12-09.01")
	if v := takeEnv(updatedFromEnv); v != "Alpha-2026-12-09.01" {
		t.Fatalf("got %q", v)
	}
	if _, ok := os.LookupEnv(updatedFromEnv); ok {
		t.Fatal("still in the environment")
	}
	if v := takeEnv(updatedFromEnv); v != "" {
		t.Fatalf("again: %q", v)
	}
}
