package ui

import (
	"os"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/job"
)

func TestUndoKeys(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{})
	l := d.u.lister()
	a, b, c := l.Join("a.txt"), l.Join("b.txt"), l.Join("c.txt")
	rename := func(from, to string, n int) {
		t.Helper()
		d.u.addJob(job.Spec{Kind: job.Rename, Sources: []string{from}, Names: []string{to}}, jobFollow{})
		d.waitFor("renamed to "+to, func() bool { return len(d.u.jobs.undo) == n })
	}
	rename(a, "b.txt", 1)
	rename(b, "c.txt", 2)
	d.settleFocus()

	d.key("Z", key.ModShortcut)
	d.waitFor("b.txt back", func() bool { return exists(b) && !exists(c) && len(d.u.jobs.follow) == 0 })
	if n := len(d.u.jobs.undo); n != 1 {
		t.Fatalf("%d steps left after the first undo", n)
	}
	d.key("Z", key.ModShortcut)
	d.waitFor("a.txt back", func() bool { return exists(a) && !exists(b) && len(d.u.jobs.follow) == 0 })
	// The undo jobs are not undone themselves: nothing is left.
	if n := len(d.u.jobs.undo); n != 0 {
		t.Fatalf("%d steps left", n)
	}
	d.key("Z", key.ModShortcut)
	d.frame()
	if !exists(a) || len(d.u.jobs.follow) != 0 {
		t.Fatal("a third undo did something")
	}
	d.waitFor("a.txt selected", func() bool {
		k := l.IndexOf("a.txt")
		return k >= 0 && l.IsSelected(k)
	})
}

func TestUndoMax(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{})
	for k := range undoMax + 5 {
		d.u.jobDone(job.Info{ID: k + 1, State: job.Done, Undo: []job.UndoStep{{Op: job.UndoRmdir, To: string(rune('a' + k))}}})
	}
	if n := len(d.u.jobs.undo); n != undoMax {
		t.Fatalf("%d entries", n)
	}
	if got := d.u.jobs.undo[undoMax-1][0].To; got != string(rune('a'+undoMax+4)) {
		t.Fatalf("newest %q", got)
	}
}

func TestUndoRecycle(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	bin := t.TempDir()
	d.useQueue(&fakeRecycle{bin: bin})
	l := d.u.lister()
	a := l.Join("a.txt")
	d.settleFocus()

	d.key(key.NameDeleteForward, 0) // cursor on a.txt
	d.waitFor("recycled", func() bool { return !exists(a) && len(d.u.jobs.undo) == 1 })
	d.waitFor("a.txt gone from the list", func() bool { return l.IndexOf("a.txt") < 0 })
	d.key("Z", key.ModShortcut)
	d.waitFor("a.txt back", func() bool { return exists(a) && len(d.u.jobs.follow) == 0 })
	if left, _ := os.ReadDir(bin); len(left) != 0 {
		t.Fatalf("left in the recycle bin: %v", left)
	}
	d.waitFor("a.txt selected", func() bool {
		k := l.IndexOf("a.txt")
		return k >= 0 && l.IsSelected(k)
	})
}
