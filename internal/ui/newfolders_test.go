package ui

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// openNewFolders opens the new folders dialog (Ctrl+N) in a fresh folder,
// multi selecting the mode, and returns the folder.
func openNewFolders(t *testing.T, multi bool) (*uiDriver, string) {
	d := newFileDriver(t)
	d.useQueue(&fakeRecycle{})
	d.u.newFoldersMulti = multi
	root := d.u.lister().Path
	d.settleFocus()
	d.key("N", key.ModShortcut)
	d.frame()
	d.frame()
	if !d.u.dlg.IsOpen() || d.u.dlg.Title != "New folders" {
		t.Fatalf("dialog %q open %v", d.u.dlg.Title, d.u.dlg.IsOpen())
	}
	if d.u.dlg.Multiline() != multi {
		t.Fatalf("multiline %v, want %v", d.u.dlg.Multiline(), multi)
	}
	return d, root
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// TestNewFoldersSingleKeepsSemicolon: one line is one name, ";" included.
func TestNewFoldersSingleKeepsSemicolon(t *testing.T) {
	d, root := openNewFolders(t, false)
	d.typeText("x;y") // replaces the selected "New folder"
	d.key(key.NameReturn, 0)
	d.waitFor("folder", func() bool { return isDir(filepath.Join(root, "x;y")) })
	if isDir(filepath.Join(root, "x")) {
		t.Fatal(`";" split the name`)
	}
}

// TestNewFoldersNoBreakSpace: a no-break space (U+00A0) is part of a name,
// no blank line, in the dialog and in the job.
func TestNewFoldersNoBreakSpace(t *testing.T) {
	d, root := openNewFolders(t, true)
	d.typeText(" ")
	d.key(key.NameReturn, 0)
	d.typeText("a\\ b")
	d.key(key.NameReturn, key.ModShift)
	d.waitFor("folders", func() bool {
		return isDir(filepath.Join(root, " ")) && isDir(filepath.Join(root, "a", " b"))
	})
}

// validateFolders checks the name with its no-break space: "CON" followed
// by U+00A0 is no device name.
func TestValidateFoldersNoBreakSpace(t *testing.T) {
	for _, multi := range []bool{false, true} {
		if msg := validateFolders(&widget.Dialog{}, widget.DialogResult{Text: "CON ", Checked: multi}); msg != "" {
			t.Errorf("multi %v: %q", multi, msg)
		}
	}
}

// TestNewFoldersMultiLines: Enter breaks the line, Shift+Enter creates one
// folder per line.
func TestNewFoldersMultiLines(t *testing.T) {
	d, root := openNewFolders(t, true)
	d.typeText("a")
	d.key(key.NameReturn, 0)
	if !d.u.dlg.IsOpen() {
		t.Fatal("Enter closed the dialog")
	}
	d.typeText("b\\c")
	if got := d.u.dlg.InputText(); got != "a\nb\\c" {
		t.Fatalf("text %q", got)
	}
	d.key(key.NameReturn, key.ModShift)
	d.waitFor("folders", func() bool {
		return isDir(filepath.Join(root, "a")) && isDir(filepath.Join(root, "b", "c"))
	})
	if app.SamePath(d.u.lister().Path, root) == false {
		t.Fatalf("went to %q without Ctrl", d.u.lister().Path)
	}
}

// TestNewFoldersCtrlEnterOpens: Ctrl+Enter creates and opens the first name,
// all the way down, in both modes.
func TestNewFoldersCtrlEnterOpens(t *testing.T) {
	t.Run("single", func(t *testing.T) {
		d, root := openNewFolders(t, false)
		d.typeText("a\\b")
		d.key(key.NameReturn, key.ModShortcut)
		want := filepath.Join(root, "a", "b")
		d.waitFor("opened", func() bool { return app.SamePath(d.u.lister().Path, want) })
	})
	t.Run("multi", func(t *testing.T) {
		d, root := openNewFolders(t, true)
		d.typeText("c")
		d.key(key.NameReturn, 0)
		d.typeText("d")
		d.key(key.NameReturn, key.ModShortcut)
		want := filepath.Join(root, "c")
		d.waitFor("opened", func() bool { return app.SamePath(d.u.lister().Path, want) })
		if !isDir(filepath.Join(root, "d")) {
			t.Fatal("second folder missing")
		}
	})
}

// typeLines types the names into the multiline field, one per line.
func (d *uiDriver) typeLines(names ...string) {
	for k, n := range names {
		if k > 0 {
			d.key(key.NameReturn, 0)
		}
		d.typeText(n)
	}
}

// watchJobWindows records the jobs whose window would open.
func watchJobWindows(u *Window) *[]int {
	var opened []int
	u.onShowJob = func(id int, auto bool) { opened = append(opened, id) }
	return &opened
}

// TestNewFoldersExisting: a folder that exists already is no error: no job
// window, no dialog, and Ctrl+Enter opens it like a new one.
func TestNewFoldersExisting(t *testing.T) {
	for _, tc := range []struct {
		name  string
		there []string // folders before
		mods  key.Modifiers
	}{
		{"a there, Ctrl+Enter", []string{"a"}, key.ModShortcut},
		{`a and a\b there, Ctrl+Enter`, []string{"a", `a\b`}, key.ModShortcut},
		{"a there, Shift+Enter", []string{"a"}, key.ModShift},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, root := openNewFolders(t, true)
			opened := watchJobWindows(d.u)
			for _, p := range tc.there {
				os.MkdirAll(filepath.Join(root, p), 0o755)
			}
			d.typeLines("a", `a\b`, "a", "n")
			d.key(key.NameReturn, tc.mods)
			d.waitFor("created", func() bool {
				return isDir(filepath.Join(root, "a", "b")) && isDir(filepath.Join(root, "n"))
			})
			want := root
			if tc.mods == key.ModShortcut {
				want = filepath.Join(root, "a")
			}
			d.waitFor("list", func() bool { return app.SamePath(d.u.lister().Path, want) })
			d.waitFor("job done", func() bool { return d.u.jobs.q.Active() == 0 })
			time.Sleep(autoShowAfter + 100*time.Millisecond)
			d.frame()
			d.frame()
			if len(*opened) != 0 || d.u.dlg.IsOpen() {
				t.Fatalf("job window %v, dialog %v %q", *opened, d.u.dlg.IsOpen(), d.u.dlg.Text)
			}
		})
	}
}

// waitAgain waits for the new folders dialog to come back with text and
// for it to take the keyboard.
func (d *uiDriver) waitAgain(text string) {
	d.t.Helper()
	d.waitFor("dialog again", func() bool {
		return d.u.dlg.IsOpen() && d.u.dlg.Title == "New folders" && d.u.dlg.InputText() == text
	})
	d.frame()
	d.frame()
}

// TestNewFoldersInvalidName: the dialog checks the names before any is
// made: an invalid one keeps it open with the reason below the field and
// its line selected; typing clears the reason.
func TestNewFoldersInvalidName(t *testing.T) {
	t.Run("multi", func(t *testing.T) {
		d, root := openNewFolders(t, true)
		u := d.u
		d.typeLines("a", "b?c", "con")
		d.key(key.NameReturn, key.ModShift)
		if !u.dlg.IsOpen() || u.dlg.Error() != `"b?c": '?' is not allowed (+1 more)` {
			t.Fatalf("open %v, error %q", u.dlg.IsOpen(), u.dlg.Error())
		}
		d.frame()
		if isDir(filepath.Join(root, "a")) {
			t.Fatal("a made despite the invalid names")
		}
		d.typeText("x") // replaces the selected line
		if got := u.dlg.InputText(); got != "a\nx\ncon" || u.dlg.Error() != "" {
			t.Fatalf("text %q, error %q", got, u.dlg.Error())
		}
		d.key(key.NameReturn, key.ModShift)
		if u.dlg.Error() != `"con": con is reserved by Windows` {
			t.Fatalf("error %q", u.dlg.Error())
		}
		d.typeText("d")
		d.key(key.NameReturn, key.ModShift)
		d.waitFor("folders", func() bool {
			return isDir(filepath.Join(root, "a")) && isDir(filepath.Join(root, "x")) && isDir(filepath.Join(root, "d"))
		})
	})
	t.Run("single, Ctrl+Enter", func(t *testing.T) {
		d, root := openNewFolders(t, false)
		d.typeText(`a\b:`)
		d.key(key.NameReturn, key.ModShortcut)
		if !d.u.dlg.IsOpen() || d.u.dlg.Error() != `"a\b:": ':' is not allowed` {
			t.Fatalf("open %v, error %q", d.u.dlg.IsOpen(), d.u.dlg.Error())
		}
		d.key(key.NameEscape, 0) // Cancel needs no valid name
		d.frame()
		if d.u.dlg.IsOpen() || isDir(filepath.Join(root, "a")) || !app.SamePath(d.u.lister().Path, root) {
			t.Fatalf("open %v, a %v, list %q", d.u.dlg.IsOpen(), isDir(filepath.Join(root, "a")), d.u.lister().Path)
		}
	})
}

// TestNewFoldersFileInTheWay: a file of the name (at the end or on the
// way) fails in the job: the dialog comes back with the failed names and
// the reason, the others are made, no job window opens.
func TestNewFoldersFileInTheWay(t *testing.T) {
	t.Run("Shift+Enter", func(t *testing.T) {
		d, root := openNewFolders(t, true)
		opened := watchJobWindows(d.u)
		os.WriteFile(filepath.Join(root, "f"), nil, 0o644)
		d.typeLines(`f\a`, "g", "f")
		d.key(key.NameReturn, key.ModShift)
		d.waitAgain("f\\a\nf")
		if want := `"f\a": the file "f" is in the way (+1 more)`; d.u.dlg.Error() != want {
			t.Fatalf("error %q, want %q", d.u.dlg.Error(), want)
		}
		if !isDir(filepath.Join(root, "g")) || len(*opened) != 0 || !d.u.dlg.Multiline() {
			t.Fatalf("g %v, job window %v, multi %v", isDir(filepath.Join(root, "g")), *opened, d.u.dlg.Multiline())
		}
		d.typeText("h") // all selected: replaced
		d.key(key.NameReturn, key.ModShift)
		d.waitFor("h", func() bool { return isDir(filepath.Join(root, "h")) })
	})
	t.Run("Ctrl+Enter", func(t *testing.T) {
		d, root := openNewFolders(t, true)
		os.WriteFile(filepath.Join(root, "f"), nil, 0o644)
		d.typeLines("g", "f")
		d.key(key.NameReturn, key.ModShortcut)
		d.waitAgain("f")
		d.waitFor("opened", func() bool { return app.SamePath(d.u.lister().Path, filepath.Join(root, "g")) })
		if want := `"f": a file of this name exists (in ` + root + ")"; d.u.dlg.Error() != want {
			t.Fatalf("error %q, want %q", d.u.dlg.Error(), want)
		}
	})
	t.Run("first fails", func(t *testing.T) {
		d, root := openNewFolders(t, true)
		os.WriteFile(filepath.Join(root, "f"), nil, 0o644)
		d.typeLines("f", "g")
		d.key(key.NameReturn, key.ModShortcut)
		d.waitAgain("f")
		if !app.SamePath(d.u.lister().Path, root) || d.u.dlg.Error() != `"f": a file of this name exists` {
			t.Fatalf("list %q, error %q", d.u.lister().Path, d.u.dlg.Error())
		}
	})
}

// mkdirDeniedFS denies making folders named "deny".
type mkdirDeniedFS struct{ local.FS }

func (f mkdirDeniedFS) Mkdir(p string) error {
	if filepath.Base(p) == "deny" {
		return &fs.PathError{Op: "mkdir", Path: p, Err: fs.ErrPermission}
	}
	return f.FS.Mkdir(p)
}

// TestNewFoldersDenied: without elevation a denied folder is not asked
// about: the dialog comes back with it.
func TestNewFoldersDenied(t *testing.T) {
	d, root := openNewFolders(t, true)
	d.useQueueFS(&fakeRecycle{}, mkdirDeniedFS{})
	d.typeLines("deny", "g")
	d.key(key.NameReturn, key.ModShift)
	d.waitAgain("deny")
	if d.u.dlg.Error() != `"deny": Access denied` || !isDir(filepath.Join(root, "g")) {
		t.Fatalf("error %q, g %v", d.u.dlg.Error(), isDir(filepath.Join(root, "g")))
	}
}

// TestNewFoldersSkippedNoWindow: a denied folder skipped in the question was
// seen: it opens neither the dialog nor a job window; the others are made.
func TestNewFoldersSkippedNoWindow(t *testing.T) {
	d, root := openNewFolders(t, true)
	u := d.u
	u.jobs.q = job.New(job.Config{ // asks about missing rights: it can elevate
		FS:       mkdirDeniedFS{},
		Volume:   func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
		Elevate:  func(context.Context, elevate.Roots) (job.FS, func(), error) { return local.FS{}, func() {}, nil },
		OnChange: func() { u.post(u.jobsChanged) },
		OnDone:   func(i job.Info) { u.post(func() { u.jobDone(i) }) },
	})
	t.Cleanup(func() { u.jobs.q.Close(5 * time.Second) })
	opened := watchJobWindows(u)
	d.typeLines("deny", "g")
	d.key(key.NameReturn, key.ModShift)
	d.waitFor("question", func() bool { return d.tq().IsOpen() && d.tq().Title != "New folders" })
	d.frame()
	d.frame()
	for d.tq().Buttons[d.tq().Selected()] != "Skip" {
		d.key(key.NameRightArrow, 0)
		if d.tq().Selected() == 0 {
			t.Fatalf("no Skip in %v", d.tq().Buttons)
		}
	}
	d.key(key.NameReturn, 0)
	d.waitFor("g", func() bool { return isDir(filepath.Join(root, "g")) })
	d.waitFor("job done", func() bool { return u.jobs.q.Active() == 0 })
	time.Sleep(autoShowAfter + 100*time.Millisecond)
	d.frame()
	d.frame()
	if len(*opened) != 0 || d.tq().IsOpen() {
		t.Fatalf("job window %v, dialog %v %q", *opened, d.tq().IsOpen(), d.tq().Title)
	}
}

// TestNewFoldersToggle: Alt+M switches the mode at once and remembers it in
// the session; back to one line keeps the first name only.
func TestNewFoldersToggle(t *testing.T) {
	d, _ := openNewFolders(t, false)
	u := d.u
	d.key("M", key.ModAlt)
	if !u.dlg.Multiline() || !u.newFoldersMulti || !u.Snapshot().NewFoldersMulti {
		t.Fatalf("multiline %v, remembered %v", u.dlg.Multiline(), u.newFoldersMulti)
	}
	if u.dlg.Text != newFoldersText(true) {
		t.Fatalf("hint %q", u.dlg.Text)
	}
	d.typeText("a") // the default stays selected: replaces it
	d.key(key.NameReturn, 0)
	d.typeText("b")
	if got := u.dlg.InputText(); got != "a\nb" {
		t.Fatalf("text %q", got)
	}
	d.key("M", key.ModAlt)
	if u.dlg.Multiline() || u.newFoldersMulti {
		t.Fatal("not back to one line")
	}
	if got := u.dlg.InputText(); got != "a" {
		t.Fatalf("text %q, want the first name", got)
	}
	d.typeText("x")
	if got := u.dlg.InputText(); got != "ax" {
		t.Fatalf("text %q: the caret is not at the end", got)
	}
	d.key(key.NameEscape, 0)

	// The session brings the mode back.
	s := u.Snapshot()
	s.NewFoldersMulti = true
	u.Restore(s)
	if !u.newFoldersMulti {
		t.Fatal("not restored")
	}
}
