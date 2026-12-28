package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// fakeRecycle records recycled paths and deletes them, or with bin set
// moves them there like the recycle bin does; block (if set) holds it until
// the job is cancelled; noBin (if set) is a place without a recycle bin.
type fakeRecycle struct {
	mu    sync.Mutex
	paths []string
	block bool
	noBin bool
	bin   string
}

func (f *fakeRecycle) recycle(ctx context.Context, paths []string, done func(orig, bin string)) error {
	if f.block {
		<-ctx.Done()
		return ctx.Err()
	}
	if f.noBin {
		return job.ErrNoBin
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range paths {
		f.paths = append(f.paths, p)
		if f.bin == "" {
			// Something outside the tests may have the folder open for a
			// moment; after that, the failure is the job's.
			err := os.RemoveAll(p)
			for deadline := time.Now().Add(5 * time.Second); err != nil && time.Now().Before(deadline); err = os.RemoveAll(p) {
				time.Sleep(10 * time.Millisecond)
			}
			if err != nil {
				return err
			}
			done(p, "")
			continue
		}
		name := fmt.Sprintf("%06d%s", len(f.paths), filepath.Ext(p))
		r := filepath.Join(f.bin, "$R"+name)
		if err := os.Rename(p, r); err != nil {
			return err
		}
		os.WriteFile(filepath.Join(f.bin, "$I"+name), []byte(p), 0o644)
		done(p, r)
	}
	return nil
}

func (f *fakeRecycle) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.paths)
}

// useQueue gives the window a queue like queue() does, but with a fake
// recycle bin and without touching the real one.
func (d *uiDriver) useQueue(rec *fakeRecycle) { d.useQueueFS(rec, local.FS{}) }

// useQueueFS is useQueue with the file system fsys.
func (d *uiDriver) useQueueFS(rec *fakeRecycle, fsys job.FS) {
	u := d.u
	u.jobs.follow = map[int]jobFollow{}
	u.jobs.q = job.New(job.Config{
		FS:       fsys,
		Volume:   func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
		Recycle:  rec.recycle,
		Link:     platform.CreateLink,
		Slots:    func(platform.VolumeKind) int { return 1 }, // a fixed order
		OnChange: func() { u.post(u.jobsChanged) },
		OnDone:   func(i job.Info) { u.post(func() { d.ended = append(d.ended, i); u.jobDone(i) }) },
	})
	d.t.Cleanup(func() { u.jobs.q.Close(5 * time.Second) })
}

// allJobs returns the jobs of the queue of useQueueFS, also those that ended:
// without errors they leave the queue at once, maybe before a test looks.
func (d *uiDriver) allJobs() []job.Info {
	all := slices.Clone(d.ended)
	for _, i := range d.u.jobs.q.Snapshot() {
		if !slices.ContainsFunc(all, func(e job.Info) bool { return e.ID == i.ID }) {
			all = append(all, i)
		}
	}
	return all
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestDeleteKeys(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	rec := &fakeRecycle{}
	d.useQueue(rec)
	l := d.u.lister()
	a, b := l.Join("a.txt"), l.Join("b.txt")
	d.settleFocus()

	d.key(key.NameDeleteForward, 0) // cursor on a.txt: recycle bin
	d.waitFor("recycled", func() bool { return !exists(a) })
	if got := rec.got(); !slices.Equal(got, []string{a}) {
		t.Fatalf("recycled %v", got)
	}
	d.waitFor("a.txt gone from the list", func() bool { return l.IndexOf("a.txt") < 0 })

	// Shift+Del asks in the tab, not in the window; Esc keeps the file.
	d.key(key.NameDeleteForward, key.ModShift)
	if !d.tq().IsOpen() || d.tq().Title != "Delete permanently" || d.u.dlg.IsOpen() {
		t.Fatal("no confirmation in the tab")
	}
	d.frame()
	d.key(key.NameEscape, 0)
	if d.tq().IsOpen() {
		t.Fatal("esc did not close the dialog")
	}
	time.Sleep(50 * time.Millisecond)
	if !exists(b) {
		t.Fatal("deleted although cancelled")
	}
	// Enter deletes (the default button), not through the recycle bin.
	d.settleFocus()
	d.key(key.NameDeleteForward, key.ModShift)
	d.frame()
	d.key(key.NameReturn, 0)
	d.waitFor("deleted", func() bool { return !exists(b) })
	if got := rec.got(); len(got) != 1 {
		t.Fatalf("permanent delete went to the recycle bin: %v", got)
	}
	d.settleFocus()
	if !d.tv().listFocused {
		t.Fatal("the list should get the focus back after the dialog")
	}
}

func TestRenameF2(t *testing.T) {
	d := newFileDriver(t, "old.txt", "z.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()
	d.key(key.NameF2, 0)
	d.frame()
	d.frame() // the editor takes the focus
	if !tv.list.Renaming() || tv.renaming != "old.txt" {
		t.Fatal("rename editor not open")
	}
	d.typeText("new") // replaces the selected name, keeps ".txt"
	d.key(key.NameReturn, 0)
	if tv.list.Renaming() {
		t.Fatal("editor still open")
	}
	d.waitFor("renamed and selected", func() bool {
		e, ok := l.CursorEntry()
		return ok && e.Name == "new.txt" && !l.Awaiting()
	})
	if exists(l.Join("old.txt")) {
		t.Fatal("old name still there")
	}

	// Esc cancels.
	d.settleFocus()
	d.key(key.NameF2, 0)
	d.frame()
	d.frame()
	d.typeText("x")
	d.key(key.NameEscape, 0)
	d.frame()
	time.Sleep(50 * time.Millisecond)
	if tv.list.Renaming() || exists(l.Join("x.txt")) {
		t.Fatal("esc did not cancel")
	}
}

// A name starting with a no-break space (U+00A0) keeps it on rename.
func TestRenameNoBreakSpace(t *testing.T) {
	d := newFileDriver(t, "old.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()
	d.key(key.NameF2, 0)
	d.frame()
	d.frame() // the editor takes the focus
	if !tv.list.Renaming() {
		t.Fatal("rename editor not open")
	}
	d.typeText(" x") // replaces the selected name, keeps ".txt"
	d.key(key.NameReturn, 0)
	d.waitFor("renamed", func() bool { return exists(l.Join(" x.txt")) })
}

func TestNewFoldersDialog(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l := d.u.lister()

	// Ctrl+N: several names, one per line, nested ones too.
	d.u.newFoldersMulti = true
	d.key("N", key.ModShortcut)
	d.frame()
	d.frame()
	if !d.u.dlg.IsOpen() || !d.u.dlg.Input {
		t.Fatal("dialog not open")
	}
	d.typeText("one") // replaces the selected default
	d.key(key.NameReturn, 0)
	d.typeText(`two\three`)
	d.key(key.NameReturn, key.ModShift)
	d.waitFor("folders", func() bool { return exists(filepath.Join(l.Path, "two", "three")) && exists(l.Join("one")) })
	d.waitFor("selected", func() bool {
		s := l.SelectedNames()
		slices.Sort(s)
		return slices.Equal(s, []string{"one", "two"})
	})
}

func TestCopyToOtherListerAndConflict(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	d.useQueue(&fakeRecycle{})
	src := d.u.lister().Path
	dst := t.TempDir()
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("new"), 0o644)
	os.WriteFile(filepath.Join(dst, "a.txt"), []byte("old"), 0o644)
	other := d.u.ws.Panes[1].Lister()
	other.Navigate(dst)
	d.settle()
	d.settleFocus()

	l := d.u.lister()
	l.SelectAll()
	d.u.transfer(d.u.pane(0), false)
	d.waitFor("conflict dialog", func() bool { return d.tq().IsOpen() })
	if d.tq().Title != "File already exists" {
		t.Fatalf("dialog %q", d.tq().Title)
	}
	if !d.tq().AllMods {
		t.Fatal("the conflict dialog does not show Shift/Ctrl as \"for all\"")
	}
	d.frame()
	d.key(key.NameReturn, 0) // default: skip
	d.waitFor("b copied, a kept", func() bool {
		data, _ := os.ReadFile(filepath.Join(dst, "a.txt"))
		return exists(filepath.Join(dst, "b.txt")) && string(data) == "old" && d.u.queue().Active() == 0
	})
	d.waitFor("b selected in the other lister", func() bool {
		return slices.Equal(other.SelectedNames(), []string{"b.txt"})
	})

	// Overwrite (three to the left of the default) for all conflicts (Space).
	os.WriteFile(filepath.Join(src, "b.txt"), []byte("new b"), 0o644)
	d.u.transfer(d.u.pane(0), false)
	d.waitFor("conflict dialog", func() bool { return d.tq().IsOpen() })
	if b := d.tq().Buttons; !slices.Equal(b, []string{"Overwrite", "If newer", "If larger", "Skip", "Keep both", "Cancel job"}) {
		t.Fatalf("buttons %v", b)
	}
	d.frame()
	d.key(key.NameSpace, 0)
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.waitFor("both overwritten", func() bool {
		if d.u.queue().Active() != 0 {
			return false // reading a file would keep the job from replacing it
		}
		a, _ := os.ReadFile(filepath.Join(dst, "a.txt"))
		b, _ := os.ReadFile(filepath.Join(dst, "b.txt"))
		return string(a) == "new" && string(b) == "new b"
	})
	if d.tq().IsOpen() {
		t.Fatal("asked again despite \"for all\"")
	}

	// If newer (two to the left of the default), for all: the older a.txt
	// is skipped, the newer b.txt overwrites its target.
	old := time.Now().Add(-time.Hour)
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("older a"), 0o644)
	os.Chtimes(filepath.Join(src, "a.txt"), old, old)
	os.WriteFile(filepath.Join(src, "b.txt"), []byte("newer b"), 0o644)
	future := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(src, "b.txt"), future, future)
	d.u.transfer(d.u.pane(0), false)
	d.waitFor("conflict dialog", func() bool { return d.tq().IsOpen() })
	if !strings.Contains(d.tq().Text, "Existing: ") || !strings.Contains(d.tq().Text, "(newer") {
		t.Fatalf("no hint which side is newer: %q", d.tq().Text)
	}
	d.frame()
	d.key(key.NameSpace, 0)
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.waitFor("only b overwritten", func() bool {
		if d.u.queue().Active() != 0 {
			return false // reading a file would keep the job from replacing it
		}
		a, _ := os.ReadFile(filepath.Join(dst, "a.txt"))
		b, _ := os.ReadFile(filepath.Join(dst, "b.txt"))
		return string(a) == "new" && string(b) == "newer b"
	})
	if d.tq().IsOpen() {
		t.Fatal("asked again despite \"for all\"")
	}
}

func TestConfirmQuit(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	rec := &fakeRecycle{block: true}
	d.useQueue(rec)
	d.settleFocus()
	l := d.u.lister()
	d.u.remove(l, []string{l.Join("a.txt")}, false)
	d.waitFor("job running", func() bool { return d.u.queue().Active() == 1 })

	closed := make(chan struct{})
	quit := func() { close(closed) }
	d.u.confirmQuit(quit)
	d.frame()
	if !d.u.dlg.IsOpen() {
		t.Fatal("no question")
	}
	d.key(key.NameReturn, 0) // default: keep running
	time.Sleep(50 * time.Millisecond)
	select {
	case <-closed:
		t.Fatal("closed although kept running")
	default:
	}
	if d.u.queue().Active() != 1 || d.u.jobs.quitOK {
		t.Fatal("job should keep running")
	}

	d.u.confirmQuit(quit)
	d.frame()
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("window not closed")
	}
	if d.u.queue().Active() != 0 || !d.u.jobs.quitOK {
		t.Fatal("job not cancelled")
	}
}

// badFS fails copying the names in bad.
type badFS struct {
	local.FS
	mu  sync.Mutex
	bad map[string]bool
}

func (f *badFS) fix(name string) {
	f.mu.Lock()
	delete(f.bad, name)
	f.mu.Unlock()
}

func (f *badFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	f.mu.Lock()
	bad := f.bad[filepath.Base(src)]
	f.mu.Unlock()
	if bad {
		return os.ErrPermission
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// dialogIs waits until the dialog with title is open.
func (d *uiDriver) dialogIs(title string) {
	d.t.Helper()
	d.waitFor("dialog "+title, func() bool { return d.u.dlg.IsOpen() && d.u.dlg.Title == title })
	d.frame() // the dialog takes the focus
}

// tq is the question dialog of the current tab of the active lister.
func (d *uiDriver) tq() *widget.Dialog { return &d.tv().ask.dlg }

// tabDialogIs waits until the current tab asks the question title (U3b).
func (d *uiDriver) tabDialogIs(title string) {
	d.t.Helper()
	d.waitFor("question "+title+" in the tab", func() bool { return d.tq().IsOpen() && d.tq().Title == title })
	d.frame() // the question takes the focus
}

func TestCopyErrorAsked(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt", "c.txt")
	fsys := &badFS{bad: map[string]bool{"a.txt": true, "b.txt": true, "c.txt": true}}
	d.useQueueFS(&fakeRecycle{}, fsys)
	dst := t.TempDir()
	d.u.ws.Panes[1].Lister().Navigate(dst)
	d.settle()
	d.settleFocus()
	d.u.lister().SelectAll()
	d.u.transfer(d.u.pane(0), false)

	// a.txt: Retry (the default) after the cause is gone.
	d.tabDialogIs("Cannot copy")
	if b := d.tq().Buttons; !slices.Equal(b, []string{"Retry", "Skip", "Skip all", "Cancel job"}) {
		t.Fatalf("buttons %v", b)
	}
	fsys.fix("a.txt")
	d.key(key.NameReturn, 0)
	d.waitFor("a copied", func() bool { return exists(filepath.Join(dst, "a.txt")) })

	// b.txt: Skip all; c.txt fails without a question. At the end no dialog
	// comes: the job stays with both errors and its window opens.
	var opened []int
	d.u.onShowJob = func(id int, auto bool) { opened = append(opened, id) }
	d.tabDialogIs("Cannot copy")
	d.key(key.NameRightArrow, 0)
	d.key(key.NameRightArrow, 0)
	d.key(key.NameReturn, 0)
	d.waitFor("job done", func() bool { return d.u.queue().Active() == 0 })
	d.waitFor("window opened", func() bool { return len(opened) > 0 })
	d.frame()
	if d.tq().IsOpen() {
		t.Fatalf("dialog %q at the end", d.tq().Title)
	}
	snap := d.u.queue().Snapshot()
	if len(snap) != 1 || len(snap[0].Errors) != 2 || !snap[0].Errors[0].Asked || snap[0].Errors[1].Asked ||
		!strings.Contains(snap[0].Errors[1].Path, "c.txt") {
		t.Fatalf("kept jobs %+v", snap)
	}
	if opened[0] != snap[0].ID {
		t.Fatalf("opened %v", opened)
	}
	if d.u.jobs.summary != "1 failed" {
		t.Fatalf("summary %q", d.u.jobs.summary)
	}

	// Closing its window forgets it.
	d.u.forgetJob(snap[0].ID)
	if n := len(d.u.queue().Snapshot()); n != 0 || d.u.jobs.summary != "" {
		t.Fatalf("%d jobs left, summary %q", n, d.u.jobs.summary)
	}
}

func TestMessagesAsDialogs(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.settleFocus()
	l := d.u.lister()
	d.u.showError("first", "1")
	d.u.showError("second", "2") // waits for the first
	// An invalid name (ERROR_INVALID_NAME): neither not found nor a network
	// error, so no notice in the lister but a dialog.
	l.Navigate(filepath.Join(l.Path, "bad<name"))
	d.dialogIs("first")
	d.key(key.NameReturn, 0)
	d.dialogIs("second")
	d.key(key.NameReturn, 0)
	d.tabDialogIs("Error") // the failed navigation, in its tab (U3c)
	if l.Message != "" || l.Missing || !strings.Contains(d.tq().Text, "bad<name") || d.u.dlg.IsOpen() {
		t.Fatalf("message %q, missing %v, dialog %q", l.Message, l.Missing, d.tq().Text)
	}
	if s := d.u.status(l); strings.Contains(s.Left, "bad<name") {
		t.Fatalf("error in the status bar: %q", s.Left)
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if d.tq().IsOpen() {
		t.Fatal("not closed")
	}
}

// renameText is the text of the open rename editor and its selection.
func renameText(tv *tabView) (string, string) {
	return tv.list.RenameText()
}

func TestRenameCycleAndTab(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt", "c.txt", "d.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()

	d.key(key.NameF2, 0)
	d.frame()
	d.frame()
	for _, want := range []string{"txt", "a.txt", "a"} { // F2 cycles
		d.key(key.NameF2, 0)
		if _, sel := renameText(tv); sel != want {
			t.Fatalf("selection %q, want %q", sel, want)
		}
	}

	// Several selected: Tab goes to the next selected one only.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	l.ClearSelection()
	l.SelectNames(map[string]bool{"a.txt": true, "c.txt": true, "d.txt": true})
	d.u.startRename(d.u.pane(0), l.IndexOf("a.txt"))
	d.frame()
	d.frame()
	d.typeText("x")
	d.key(key.NameTab, 0)
	d.frame()
	d.frame()
	if tv.renaming != "c.txt" {
		t.Fatalf("tab went to %q", tv.renaming)
	}
	// The arrows do the same, without the editor moving its caret first.
	d.key(key.NameDownArrow, 0)
	d.frame()
	d.frame()
	if tv.renaming != "d.txt" {
		t.Fatalf("↓ went to %q", tv.renaming)
	}
	// d.txt is the last selected one: ↓ stays there and keeps the text.
	d.typeText("y")
	d.key(key.NameDownArrow, 0)
	d.frame()
	d.frame()
	if txt, _ := renameText(tv); !tv.list.Renaming() || tv.renaming != "d.txt" || txt != "y.txt" {
		t.Fatalf("↓ at the end: renaming %v %q, text %q", tv.list.Renaming(), tv.renaming, txt)
	}
	if !d.tv().list.Renaming() || exists(l.Join("y.txt")) {
		t.Fatal("renamed although staying")
	}
	d.key(key.NameUpArrow, 0) // renames d.txt to y.txt, goes to c.txt
	d.frame()
	d.frame()
	if tv.renaming != "c.txt" {
		t.Fatalf("↑ went to %q", tv.renaming)
	}
	d.waitFor("y.txt", func() bool { return exists(l.Join("y.txt")) })
	// Both renames end in the view and stay selected, however fast they
	// came after each other.
	d.waitFor("selection kept", func() bool {
		s := l.SelectedNames()
		slices.Sort(s)
		return slices.Equal(s, []string{"c.txt", "x.txt", "y.txt"})
	})
	// Sorted: b c x y, selected c x y. c.txt is the first selected one:
	// Shift+Tab and ↑ stay; ↓ goes on to x.txt.
	for _, k := range []key.Name{key.NameTab, key.NameUpArrow} {
		mods := key.Modifiers(0)
		if k == key.NameTab {
			mods = key.ModShift
		}
		d.key(k, mods)
		d.frame()
		d.frame()
		if !tv.list.Renaming() || tv.renaming != "c.txt" {
			t.Fatalf("%s at the start: %v %q", k, tv.list.Renaming(), tv.renaming)
		}
	}
	d.key(key.NameDownArrow, 0)
	d.frame()
	d.frame()
	if tv.renaming != "x.txt" {
		t.Fatalf("↓ went to %q", tv.renaming)
	}
}

// TestRenameEmpty: an empty name (or only spaces) is no silent cancel: the
// editor stays on the entry with the old name and a hint, with Enter as with
// Tab; no job starts.
func TestRenameEmpty(t *testing.T) {
	for _, tc := range []struct {
		name string
		typ  string
		key  key.Name
	}{
		{"empty, Enter", "", key.NameReturn},
		{"spaces, Enter", "   ", key.NameReturn},
		{"empty, Tab", "", key.NameTab},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newFileDriver(t, "a.txt", "b.txt")
			d.useQueue(&fakeRecycle{})
			d.settleFocus()
			tv := d.tv()
			d.key(key.NameF2, 0)
			d.frame()
			d.frame()
			d.key("A", key.ModShortcut)
			d.key(key.NameDeleteBackward, 0)
			if tc.typ != "" {
				d.typeText(tc.typ)
			}
			d.key(tc.key, 0)
			d.frame()
			if !tv.list.Renaming() || tv.renaming != "a.txt" || tv.list.RenameError() != "The name must not be empty" {
				t.Fatalf("editing %v on %q, hint %q", tv.list.Renaming(), tv.renaming, tv.list.RenameError())
			}
			if txt, sel := renameText(tv); txt != "a.txt" || sel != "a" {
				t.Fatalf("text %q, selected %q", txt, sel)
			}
			if n := len(d.u.jobs.q.Snapshot()); n != 0 {
				t.Fatalf("%d jobs started", n)
			}
			d.typeText("c") // replaces the selected "a": the hint goes
			if tv.list.RenameError() != "" {
				t.Fatal("hint still shown after editing")
			}
		})
	}
}

func TestRenameErrors(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	tv := d.tv()

	// An invalid name keeps the editor open with the error below it.
	d.key(key.NameF2, 0)
	d.frame()
	d.frame()
	d.typeText("x?y")
	d.key(key.NameReturn, 0)
	d.frame()
	if !tv.list.Renaming() || tv.list.RenameError() == "" {
		t.Fatal("editor closed or no error")
	}
	if txt, _ := renameText(tv); txt != "x?y.txt" {
		t.Fatalf("text %q", txt)
	}
	d.frame()
	d.frame()
	if tv.list.RenameError() == "" {
		t.Fatal("error gone without editing")
	}
	d.key(key.NameEnd, 0)
	d.typeText("z")
	if tv.list.RenameError() != "" {
		t.Fatal("error still shown after editing")
	}

	// A failing rename (b.txt exists) opens the editor again.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.key(key.NameF2, 0)
	d.frame()
	d.frame()
	d.typeText("b")
	d.key(key.NameReturn, 0)
	d.waitFor("editor again", func() bool { return tv.list.Renaming() && tv.list.RenameError() != "" })
	if txt, _ := renameText(tv); txt != "b.txt" || tv.renaming != "a.txt" {
		t.Fatalf("text %q on %q", txt, tv.renaming)
	}
	if d.u.dlg.IsOpen() {
		t.Fatal("dialog instead of the editor")
	}
}

func TestRenameEndsOnClick(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt", "c.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()
	open := func() {
		d.settleFocus()
		d.u.startRename(d.u.pane(0), l.IndexOf("a.txt"))
		d.frame()
		d.frame()
	}

	// A click into the editor keeps it open; right of the text it ends
	// the selection, the caret goes to the end.
	open()
	d.click(f32.Pt(200, d.rowPoint(l.IndexOf("a.txt")).Y))
	d.frame()
	if !tv.list.Renaming() {
		t.Fatal("click into the editor ended renaming")
	}
	if txt, sel := tv.list.RenameText(); txt != "a.txt" || sel != "" {
		t.Fatalf("click behind the text: %q selected %q", txt, sel)
	}

	// A click on another row renames (like Enter).
	d.key("A", key.ModCtrl)
	d.typeText("x.txt")
	d.click(d.rowPoint(l.IndexOf("c.txt")))
	d.frame()
	if tv.list.Renaming() {
		t.Fatal("still renaming after a click elsewhere")
	}
	d.waitFor("x.txt", func() bool { return exists(l.Join("x.txt")) })
	d.settleFocus()
	if d.u.ws.Active != 0 || !tv.listFocused {
		t.Fatalf("click on another row: active %d, list focused %v", d.u.ws.Active, tv.listFocused)
	}

	// A right click into the free area of the other pane too.
	d.settleFocus()
	d.u.startRename(d.u.pane(0), l.IndexOf("b.txt"))
	d.frame()
	d.frame()
	d.typeText("y")
	d.clickMods(f32.Pt(d.paneX(1), 500), 0, true)
	d.frame()
	d.waitFor("y.txt", func() bool { return exists(l.Join("y.txt")) })

	// One left click into the other pane renames and makes it active: the
	// list here does not take the focus back (F9k).
	if d.u.menu.IsOpen() {
		d.key(key.NameEscape, 0) // the menu of the right click above
	}
	d.u.activate(0)
	d.settleFocus()
	d.u.startRename(d.u.pane(0), l.IndexOf("c.txt"))
	d.frame()
	d.frame()
	d.typeText("z")
	d.click(f32.Pt(d.paneX(1), d.rowPoint(0).Y)) // a row there, not the free area
	for range 4 {
		d.frame() // the rows here would take the focus back in a later frame
	}
	d.waitFor("z.txt", func() bool { return exists(l.Join("z.txt")) })
	d.settleFocus()
	if d.u.ws.Active != 1 || !d.u.pane(1).tv.listFocused || tv.listFocused {
		t.Fatalf("click into the other pane: active %d, focused 1 %v / 0 %v", d.u.ws.Active, d.u.pane(1).tv.listFocused, tv.listFocused)
	}
}

func TestRenameArrowsCollapseSelection(t *testing.T) {
	d := newFileDriver(t, "name.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	tv := d.tv()
	d.key(key.NameF2, 0) // "name" selected
	d.frame()
	d.frame()
	d.key(key.NameRightArrow, 0) // to the end of the selection, not one further
	d.typeText("X")
	if txt, _ := renameText(tv); txt != "nameX.txt" {
		t.Fatalf("→: %q", txt)
	}
	d.key(key.NameF2, 0) // "nameX" (no selection: the cycle starts with the name)
	d.key(key.NameF2, 0) // "txt"
	d.key(key.NameF2, 0) // all
	d.frame()
	d.key(key.NameLeftArrow, 0)
	d.frame()
	d.typeText("Y")
	if txt, _ := renameText(tv); txt != "YnameX.txt" {
		t.Fatalf("←: %q", txt)
	}
	d.key(key.NameRightArrow, 0) // without selection: one character
	d.key(key.NameRightArrow, 0)
	d.typeText("Z")
	if txt, _ := renameText(tv); txt != "YnaZmeX.txt" {
		t.Fatalf("→ without selection: %q", txt)
	}
	d.key(key.NameLeftArrow, key.ModShift) // Shift stays with the editor: selects "a"
	if _, sel := renameText(tv); sel != "Z" {
		t.Fatalf("shift+←: %q", sel)
	}
}

// A click on the editor's text keeps renaming: the editor's own handler
// must not hide the press from the list.
func TestRenameClickOnText(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()
	d.u.startRename(d.u.pane(0), l.IndexOf("a.txt"))
	d.frame()
	d.frame()
	// Icon slot, padding, then the text.
	x := float32(d.u.th.Pad+d.u.th.IconSize+d.u.th.Pad) + 8
	d.click(f32.Pt(x, d.rowPoint(0).Y))
	d.frame()
	if !tv.list.Renaming() {
		t.Fatal("click on the text ended renaming")
	}
}

// A double click in the rename editor selects one part of the name (between
// dots, dashes, underscores …; U2f), not the whole word Gio would select.
func TestRenameDoubleClickStopsAtDot(t *testing.T) {
	d := newFileDriver(t, "archive.tar.gz", "my-file_v2.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()
	i := l.IndexOf("archive.tar.gz")
	d.u.startRename(d.u.pane(0), i)
	d.frame()
	d.frame()

	th := d.u.th
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	pad := int(th.Pad)
	// Window x of the text after prefix: icon slot, inset, text.
	at := func(prefix string) float32 {
		return float32(int(th.Pad+th.IconSize) + th.TextWidth(gtx, prefix) - pad)
	}
	dbl := func(x float32) {
		p := f32.Pt(x, d.rowPoint(i).Y)
		d.now += time.Second
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now})
		for k := range 2 {
			d.now += time.Duration(k) * 80 * time.Millisecond
			d.router.Queue(
				pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: d.now},
				pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now},
			)
		}
		d.frame()
		d.frame()
	}
	for _, c := range []struct{ pre, word, want string }{
		{"archive.", "tar", "tar"},
		{"", "archive", "archive"},
		{"archive.tar.", "gz", "gz"},
	} {
		dbl((at(c.pre) + at(c.pre+c.word)) / 2)
		if _, sel := renameText(tv); sel != c.want {
			t.Fatalf("double click on %q selected %q", c.word, sel)
		}
	}

	d.key(key.NameEscape, 0)
	d.settleFocus()
	i = l.IndexOf("my-file_v2.txt")
	d.u.startRename(d.u.pane(0), i)
	d.frame()
	d.frame()
	for _, c := range []struct{ pre, word, want string }{
		{"my-", "file", "file"},
		{"my-file_", "v2", "v2"},
		{"my", "-", "-"},
		{"", "my", "my"},
	} {
		dbl((at(c.pre) + at(c.pre+c.word)) / 2)
		if _, sel := renameText(tv); sel != c.want {
			t.Fatalf("double click on %q selected %q", c.word, sel)
		}
	}
}

// Clicking the name of the already selected entry starts renaming once the
// double click time has passed (Explorer's slow double click).
func TestSlowClickRename(t *testing.T) {
	old := widget.DoubleClickTime
	widget.DoubleClickTime = 40 * time.Millisecond
	t.Cleanup(func() { widget.DoubleClickTime = old })

	d := newFileDriver(t, "a.txt", "b.txt")
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()
	wait := func() {
		time.Sleep(80 * time.Millisecond)
		d.frame()
		d.frame()
	}

	d.click(d.rowPoint(1))
	wait()
	if tv.list.Renaming() {
		t.Fatal("the first click on an unselected entry must not rename")
	}
	d.click(d.rowPoint(1)) // now selected: a slow click
	d.frame()
	if tv.list.Renaming() {
		t.Fatal("renaming started before the double click time passed")
	}
	wait()
	if !tv.list.Renaming() || tv.renaming != l.Entry(1).Name {
		t.Fatalf("no rename after a slow click (renaming %q)", tv.renaming)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	// A click elsewhere before the time is up cancels it.
	d.click(d.rowPoint(1))
	d.click(d.rowPoint(0))
	wait()
	if tv.list.Renaming() {
		t.Fatal("a click on another entry did not cancel the slow click")
	}

	// Not on the name: the Size column.
	d.click(d.rowPoint(0))
	p := d.rowPoint(0)
	p.X = float32(tv.list.Columns[colName].Width) + 10
	d.click(p)
	wait()
	if tv.list.Renaming() {
		t.Fatal("a click outside the name column started renaming")
	}
}

// "Paste as shortcut" is in the folder menu, and Ctrl+Shift+V creates a
// shortcut to the file on the clipboard (this writes the real clipboard).
func TestPasteAsShortcut(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.settleFocus()
	l := d.u.lister()

	var b menuBuilder
	d.u.folderMenu(&b, d.u.pane(0))
	found := false
	for _, it := range b.items {
		if it.Label == "Paste as shortcut" {
			found = it.Shortcut == "Ctrl+Shift+V"
		}
	}
	if !found {
		t.Fatal("folder menu has no \"Paste as shortcut\" with Ctrl+Shift+V")
	}

	if err := osClip.WriteFiles([]string{l.Join("a.txt")}, false); err != nil {
		t.Fatal(err)
	}
	d.key("V", key.ModShortcut|key.ModShift)
	d.waitFor("the shortcut", func() bool {
		m, _ := filepath.Glob(filepath.Join(l.Path, "*.lnk"))
		return len(m) == 1
	})
}

// Ctrl+Enter on a button of the conflict dialog applies it to all further
// conflicts of the job, as the check box does; Enter alone asks again.
func TestConflictAllByCtrlEnter(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	d.useQueue(&fakeRecycle{})
	src := d.u.lister().Path
	dst := t.TempDir()
	for _, n := range []string{"a.txt", "b.txt"} {
		os.WriteFile(filepath.Join(src, n), []byte("new "+n), 0o644)
		os.WriteFile(filepath.Join(dst, n), []byte("old"), 0o644)
	}
	d.u.ws.Panes[1].Lister().Navigate(dst)
	d.settle()
	d.settleFocus()
	d.u.lister().SelectAll()

	// Enter alone: Skip is answered for the first file only, the second asks.
	d.u.transfer(d.u.pane(0), false)
	d.waitFor("first conflict", func() bool { return d.tq().IsOpen() })
	d.frame()
	d.key(key.NameReturn, 0) // the default, Skip
	d.waitFor("second conflict", func() bool { return d.tq().IsOpen() && d.tq().Title == "File already exists" })
	d.frame()
	d.key(key.NameReturn, 0)
	d.waitFor("job ends", func() bool { return d.u.queue().Active() == 0 })

	// Ctrl+Enter on Overwrite: both files, one question.
	d.u.transfer(d.u.pane(0), false)
	d.waitFor("conflict dialog", func() bool { return d.tq().IsOpen() })
	d.frame()
	for range 3 {
		d.key(key.NameLeftArrow, 0)
	}
	d.key(key.NameReturn, key.ModShortcut)
	d.waitFor("both overwritten", func() bool {
		if d.u.queue().Active() != 0 {
			return false // reading a file would keep the job from replacing it
		}
		a, _ := os.ReadFile(filepath.Join(dst, "a.txt"))
		b, _ := os.ReadFile(filepath.Join(dst, "b.txt"))
		return string(a) == "new a.txt" && string(b) == "new b.txt"
	})
	if d.tq().IsOpen() {
		t.Fatal("asked again after Ctrl+Enter")
	}
}

// Without a recycle bin Delete and Undo of a copy ask before they delete
// for good (Skip keeps the file), or do not if lister.confirmNoBin is off;
// Shift+Delete asks either way.
func TestDeleteConfirmNoBin(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{noBin: true})
	l := d.u.lister()
	a, x := l.Join("a.txt"), l.Join("x.txt")
	src := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	idle := func() bool { // jobDone ran for all; a skipped one is kept for a retry
		for _, f := range d.u.jobs.follow {
			if !f.ended {
				return false
			}
		}
		return true
	}
	undoCopy := func() {
		t.Helper()
		d.u.addJob(job.Spec{Kind: job.Copy, Sources: []string{src}, Dest: l.Path}, jobFollow{l: l, dir: l.Path})
		d.waitFor("copied", func() bool { return exists(x) && idle() })
		d.settleFocus()
		d.key("Z", key.ModShortcut)
	}
	skip := func(what, path string) {
		t.Helper()
		d.waitFor(what+": the question", func() bool { return d.tq().IsOpen() })
		d.frame()
		if !strings.Contains(d.tq().Text, "deleted permanently") {
			t.Fatalf("%s: question %q", what, d.tq().Text)
		}
		d.key(key.NameReturn, 0) // Skip is the default
		d.waitFor(what+": skipped", idle)
		if !exists(path) {
			t.Fatalf("%s: deleted although skipped", what)
		}
		d.settleFocus()
	}
	gone := func(what, path string) {
		t.Helper()
		d.waitFor(what+": deleted", func() bool {
			if d.tq().IsOpen() {
				t.Fatalf("%s: asked although the setting is off", what)
			}
			return !exists(path) && idle()
		})
		d.settleFocus()
	}
	d.settleFocus()

	d.key(key.NameDeleteForward, 0) // cursor on a.txt
	skip("Delete", a)
	undoCopy()
	skip("Undo", x)
	if err := os.Remove(x); err != nil {
		t.Fatal(err)
	}

	off := false
	d.u.settings.Lister.ConfirmNoBin = &off
	undoCopy()
	gone("Undo", x)
	d.waitFor("only a.txt listed", func() bool { return l.IndexOf("x.txt") < 0 && l.IndexOf("a.txt") >= 0 })
	l.MoveCursor(l.IndexOf("a.txt"), false, false)
	d.key(key.NameDeleteForward, key.ModShift)
	d.tabDialogIs("Delete permanently")
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.key(key.NameDeleteForward, 0)
	gone("Delete", a)
}

// With lister.confirmRecycle Delete asks before it moves to the recycle bin
// (Cancel keeps the file, Enter moves it); without it nothing is asked.
func TestDeleteConfirmRecycle(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	rec := &fakeRecycle{}
	d.useQueue(rec)
	l := d.u.lister()
	a, b := l.Join("a.txt"), l.Join("b.txt")
	d.settleFocus()

	d.u.settings.Lister.ConfirmRecycle = true
	d.key(key.NameDeleteForward, 0) // cursor on a.txt
	d.tabDialogIs("Move to recycle bin")
	d.frame()
	d.key(key.NameEscape, 0)
	time.Sleep(50 * time.Millisecond)
	if !exists(a) || len(rec.got()) != 0 || d.tq().IsOpen() {
		t.Fatalf("Cancel: a exists %v, recycled %v", exists(a), rec.got())
	}
	d.settleFocus()
	d.key(key.NameDeleteForward, 0)
	d.tabDialogIs("Move to recycle bin")
	d.frame()
	// Cancel is the default: Enter keeps the file, ← and Enter move it.
	if d.tq().Selected() != 1 {
		t.Fatalf("default button %d, want Cancel", d.tq().Selected())
	}
	d.key(key.NameReturn, 0)
	time.Sleep(50 * time.Millisecond)
	if !exists(a) || len(rec.got()) != 0 {
		t.Fatalf("Enter on the default: a exists %v, recycled %v", exists(a), rec.got())
	}
	d.settleFocus()
	d.key(key.NameDeleteForward, 0)
	d.tabDialogIs("Move to recycle bin")
	d.frame()
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.waitFor("recycled after the question", func() bool { return !exists(a) })
	if got := rec.got(); !slices.Equal(got, []string{a}) {
		t.Fatalf("recycled %v", got)
	}

	d.waitFor("a.txt gone from the list", func() bool { return l.IndexOf("a.txt") < 0 })
	d.u.settings.Lister.ConfirmRecycle = false
	d.settleFocus()
	d.key(key.NameDeleteForward, 0) // cursor on b.txt now
	d.waitFor("recycled without asking", func() bool { return !exists(b) })
	if d.tq().IsOpen() {
		t.Fatal("asked although the setting is off")
	}
}
