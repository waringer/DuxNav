package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// TestRenamePattern: Rename PATTERN= renames the selection as one job, in
// the order of the list; the new names are selected and Ctrl+Z takes all
// of them back at once.
func TestRenamePattern(t *testing.T) {
	d := newFileDriver(t, "1.txt", "2.txt", "x.log", "keep.md")
	d.useQueue(&fakeRecycle{})
	l := d.u.lister()
	l.SelectNames(map[string]bool{"1.txt": true, "2.txt": true, "x.log": true})
	d.runOK(`Rename PATTERN="{counter:2}_{name}{ext}"`)
	want := []string{"01_1.txt", "02_2.txt", "03_x.log"}
	d.waitFor("renamed", func() bool {
		for _, n := range want {
			if !exists(l.Join(n)) {
				return false
			}
		}
		return len(d.u.jobs.undo) == 1 && len(d.u.jobs.follow) == 0
	})
	d.waitFor("new names selected", func() bool { return slices.Equal(l.SelectedNames(), want) })
	if !exists(l.Join("keep.md")) || exists(l.Join("1.txt")) {
		t.Fatal("wrong entries renamed")
	}
	d.settleFocus()
	d.key("Z", key.ModShortcut)
	d.waitFor("old names back", func() bool {
		return exists(l.Join("1.txt")) && exists(l.Join("2.txt")) && exists(l.Join("x.log")) &&
			!exists(l.Join("01_1.txt")) && len(d.u.jobs.follow) == 0
	})
}

// TestRenamePatternRefused: a conflict, a syntax error or a pattern that
// changes nothing is reported in a dialog; nothing is renamed.
func TestRenamePatternRefused(t *testing.T) {
	for _, tc := range []struct {
		sel           []string
		pattern, want string
	}{
		{[]string{"a.txt", "b.txt"}, "fixed{ext}", "2 names conflict"}, // the same new name
		{[]string{"a.txt"}, "keep{ext}", "1 name conflicts"},           // keep.txt exists
		{[]string{"a.txt"}, "{bogus}", "column 1"},                     // unknown placeholder
		{[]string{"a.txt"}, "{name}{ext}", "nothing to rename"},        // every name stays
	} {
		d := newFileDriver(t, "a.txt", "b.txt", "keep.txt")
		d.useQueue(&fakeRecycle{})
		l := d.u.lister()
		sel := map[string]bool{}
		for _, n := range tc.sel {
			sel[n] = true
		}
		l.SelectNames(sel)
		d.runReported(`Rename PATTERN="` + tc.pattern + `"`)
		d.waitFor("dialog", d.tq().IsOpen)
		if !strings.Contains(d.tq().Text, tc.want) {
			t.Fatalf("%s: dialog %v %q, want %q", tc.pattern, d.tq().IsOpen(), d.tq().Text, tc.want)
		}
		if len(d.u.jobs.follow) != 0 || len(d.u.queue().Snapshot()) != 0 {
			t.Fatalf("%s: a job started", tc.pattern)
		}
		names, _ := os.ReadDir(l.Path)
		if len(names) != 3 || !exists(filepath.Join(l.Path, "a.txt")) {
			t.Fatalf("%s: folder changed: %v", tc.pattern, names)
		}
	}
}

// TestRenamePatternAsks: an error of a bulk rename is asked about at once;
// Roll back restores the names renamed before it.
func TestRenamePatternAsks(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	d.useQueue(&fakeRecycle{})
	l := d.u.lister()
	a, b := l.Join("a.txt"), l.Join("b.txt")
	// b.txt is gone since the preview: its rename fails after a.txt's.
	if err := testtemp.Remove(b); err != nil {
		t.Fatal(err)
	}
	d.u.addJob(job.Spec{Kind: job.BulkRename, Sources: []string{a, b}, Names: []string{"x.txt", "y.txt"}, Dest: l.Path},
		jobFollow{l: l, dir: l.Path})
	d.waitFor("question", func() bool { return d.tq().IsOpen() && d.tq().Title == "Cannot rename" })
	if got, want := d.tq().Buttons, []string{"Retry", "Roll back"}; !slices.Equal(got, want) {
		t.Fatalf("buttons %v, want %v", got, want)
	}
	if !exists(l.Join("x.txt")) {
		t.Fatal("a.txt not renamed before the question")
	}
	d.key(key.NameEscape, 0) // Roll back
	d.waitFor("rolled back", func() bool { return exists(a) && !exists(l.Join("x.txt")) && len(d.u.jobs.follow) == 0 })
	if len(d.u.jobs.undo) != 0 {
		t.Fatalf("undo %v after a rollback", d.u.jobs.undo)
	}
}

// TestRenamePatternCompletion: the command bar suggests the placeholders
// of a rename pattern in PATTERN, not those of the line.
func TestRenamePatternCompletion(t *testing.T) {
	line := `Rename PATTERN="{`
	var got []string
	for _, c := range commands.Complete(line, len(line)).Items {
		got = append(got, c.Text)
	}
	if !slices.Contains(got, "{counter:") || !slices.Contains(got, "{parent}") || slices.Contains(got, "{source}") {
		t.Fatalf("candidates %v", got)
	}
}

// TestRenameFailureQuestion: a bulk rename offers no Skip: retrying or
// rolling everything back (also Esc) are the answers.
func TestRenameFailureQuestion(t *testing.T) {
	f := &job.Failure{Error: job.Error{Path: "a", Err: os.ErrPermission}, CanRetry: true, NoSkip: true}
	q := failureQuestion(1, job.BulkRename, f)
	if got, want := q.dlg.Buttons, []string{"Retry", "Roll back"}; !slices.Equal(got, want) {
		t.Fatalf("buttons %v, want %v", got, want)
	}
	if q.dlg.Cancel != 1 || q.dlg.Title != "Cannot rename" {
		t.Fatalf("cancel %d, title %q", q.dlg.Cancel, q.dlg.Title)
	}
}
