package ui

import (
	"context"
	"os"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// renameDeniedFS denies renaming, like a folder only administrators may
// change.
type renameDeniedFS struct{ local.FS }

func (renameDeniedFS) Rename(string, string) error { return os.ErrPermission }

// TestRenameQuestionTakesKeys: the "Retry as admin" question after a denied
// rename gets the keyboard, not the list behind it (where Enter would open
// the file).
func TestRenameQuestionTakesKeys(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u := d.u
	u.jobs.follow = map[int]jobFollow{}
	u.jobs.q = job.New(job.Config{
		FS:       renameDeniedFS{},
		Volume:   func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
		Elevate:  func(context.Context, elevate.Roots) (job.FS, func(), error) { return local.FS{}, func() {}, nil },
		OnChange: func() { u.post(u.jobsChanged) },
		OnDone:   func(i job.Info) { u.post(func() { u.jobDone(i) }) },
	})
	t.Cleanup(func() { u.jobs.q.Close(5 * time.Second) })
	d.settleFocus()
	d.key(key.NameF2, 0)
	d.frame()
	d.frame()
	d.typeText("b")
	d.key(key.NameReturn, 0)
	d.waitFor("question", func() bool { return d.tq().IsOpen() })
	d.frame()
	d.frame()
	sel := d.tq().Selected()
	d.key(key.NameRightArrow, 0)
	if d.tq().Selected() == sel {
		t.Fatalf("→ did not move the selection in the dialog (still %d)", sel)
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if d.tq().IsOpen() {
		t.Fatal("Esc did not answer the question: the keys went elsewhere")
	}
}

// TestRenameMoveQuestionTakesKeys: renaming with ↓ opens the editor on the
// next entry at once; the question of the denied rename gets the keyboard
// all the same, and the editor gets it back once the question is answered.
func TestRenameMoveQuestionTakesKeys(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	u := d.u
	u.jobs.follow = map[int]jobFollow{}
	u.jobs.q = job.New(job.Config{
		FS:       renameDeniedFS{},
		Volume:   func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
		Elevate:  func(context.Context, elevate.Roots) (job.FS, func(), error) { return local.FS{}, func() {}, nil },
		OnChange: func() { u.post(u.jobsChanged) },
		OnDone:   func(i job.Info) { u.post(func() { u.jobDone(i) }) },
	})
	t.Cleanup(func() { u.jobs.q.Close(5 * time.Second) })
	tv := d.tv()
	d.settleFocus()
	d.key(key.NameF2, 0)
	d.frame()
	d.frame()
	d.typeText("x")
	d.key(key.NameDownArrow, 0) // renames a.txt, the editor goes on to b.txt
	d.waitFor("question", func() bool { return d.tq().IsOpen() })
	d.frame()
	d.frame()
	sel := d.tq().Selected()
	d.key(key.NameRightArrow, 0)
	if d.tq().Selected() == sel {
		t.Fatalf("→ did not move the selection in the dialog (still %d)", sel)
	}
	d.key(key.NameLeftArrow, 0)
	if d.tq().Selected() != sel {
		t.Fatalf("← went elsewhere (selection %d, want %d)", d.tq().Selected(), sel)
	}
	d.key(key.NameReturn, 0) // Retry as admin: a.txt becomes x.txt
	d.waitFor("renamed", func() bool { return exists(u.lister().Join("x.txt")) })
	d.frame()
	d.frame()
	if !tv.list.Renaming() || tv.renaming != "b.txt" {
		t.Fatalf("editor on %q (open %v), want b.txt", tv.renaming, tv.list.Renaming())
	}
	d.typeText("y")
	if txt, _ := renameText(tv); txt != "y.txt" {
		t.Fatalf("editor text %q after typing: it lost the keyboard", txt)
	}
}

// TestRenameMoveSkipKeepsKeys: Skip on the question of a rename that went on
// to the next entry leaves the editor there with the keyboard; the skipped
// error was seen in the question and opens no job window.
func TestRenameMoveSkipKeepsKeys(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	u := d.u
	var opened []int
	u.onShowJob = func(id int, auto bool) { opened = append(opened, id) }
	u.jobs.follow = map[int]jobFollow{}
	u.jobs.q = job.New(job.Config{
		FS:       renameDeniedFS{},
		Volume:   func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
		Elevate:  func(context.Context, elevate.Roots) (job.FS, func(), error) { return local.FS{}, func() {}, nil },
		OnChange: func() { u.post(u.jobsChanged) },
		OnDone:   func(i job.Info) { u.post(func() { u.jobDone(i) }) },
	})
	t.Cleanup(func() { u.jobs.q.Close(5 * time.Second) })
	tv := d.tv()
	d.settleFocus()
	d.key(key.NameF2, 0)
	d.frame()
	d.frame()
	d.typeText("x")
	d.key(key.NameDownArrow, 0)
	d.waitFor("question", func() bool { return d.tq().IsOpen() })
	d.frame()
	d.frame()
	d.key(key.NameRightArrow, 0) // Retry as admin → Skip
	d.key(key.NameReturn, 0)
	d.waitFor("job done", func() bool { return u.jobs.q.Active() == 0 })
	time.Sleep(autoShowAfter + 100*time.Millisecond)
	d.frame()
	d.frame()
	if len(opened) != 0 || d.tq().IsOpen() {
		t.Fatalf("job window %v / dialog %v after Skip", opened, d.tq().IsOpen())
	}
	if !tv.list.Renaming() || tv.renaming != "b.txt" {
		t.Fatalf("editor on %q (open %v), want b.txt", tv.renaming, tv.list.Renaming())
	}
	d.typeText("y")
	if txt, _ := renameText(tv); txt != "y.txt" {
		t.Fatalf("editor text %q after typing: it lost the keyboard", txt)
	}
}
