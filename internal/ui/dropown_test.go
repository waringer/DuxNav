package ui

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// TestDropOwn: files dragged from DuxNav itself are not staged, although
// they lie in the temp folder: a move can be undone, and a right drag offers
// the links that need the originals.
func TestDropOwn(t *testing.T) {
	d, root, src := dropDriver(t) // src lies in the temp folder
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	tg.own = func() bool { return true }
	stageFiles = func(paths []string) ([]string, []stage.Marks, string, error) {
		t.Errorf("staged %q", paths)
		return stage.Stage(paths)
	}
	t.Cleanup(func() { stageFiles = stage.Stage })
	x, moved := filepath.Join(src, "x.txt"), filepath.Join(root, "sub", "x.txt")
	sub := pt(d.rowPoint(d.u.lister().IndexOf("sub")))

	tg.Drop([]string{x}, dnd.Shift, sub, dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("moved", func() bool { return exists(moved) && !exists(x) && len(d.u.jobs.follow) == 0 })
	d.settleFocus()
	d.key("Z", key.ModShortcut)
	d.waitFor("move taken back", func() bool { return exists(x) && !exists(moved) && len(d.u.jobs.follow) == 0 })

	tg.Drop([]string{x}, dnd.Right, sub, dnd.Copy, dnd.Copy|dnd.Move|dnd.Link)
	d.frame()
	if !d.u.menu.IsOpen() {
		t.Fatal("no menu")
	}
	if got, want := dropLinkLabels(d), []string{"Shortcuts", "Hard links", "Symbolic links"}; !slices.Equal(got, want) {
		t.Errorf("links %v, want %v", got, want)
	}
}

// TestDropSourceDenied: what the user may not read cannot be staged; the job
// takes the originals (and asks for administrator rights) instead of the
// drop being refused.
func TestDropSourceDenied(t *testing.T) {
	d, root, src := dropDriver(t)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	stageFiles = func([]string) ([]string, []stage.Marks, string, error) {
		return nil, nil, "", fmt.Errorf("stage x: %w: %w", stage.ErrSourceDenied, fs.ErrPermission)
	}
	t.Cleanup(func() { stageFiles = stage.Stage })
	x := filepath.Join(src, "x.txt")

	tg.Drop([]string{x}, dnd.Shift, pt(d.rowPoint(10)), dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("moved", func() bool { return exists(filepath.Join(root, "x.txt")) && !exists(x) })
	jobs := d.allJobs()
	if len(jobs) != 1 {
		t.Fatalf("%d jobs", len(jobs))
	}
	if s := jobs[0].Spec; s.Kind != job.Move || !slices.Equal(s.Sources, []string{x}) || s.Staged != "" || len(s.Origins) != 0 {
		t.Errorf("job %+v, want a move of the original", s)
	}
	if d.u.dlg.IsOpen() {
		t.Errorf("dialog %q", d.u.dlg.Title)
	}
}

// TestDropPlaces: a staged move removes the originals where they lay at the
// drop, not where a junction on the way leads later.
func TestDropPlaces(t *testing.T) {
	d, root, src := dropDriver(t)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	j := src + "-j"
	if err := (local.FS{}).Junction(src, j); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.Remove(j) })
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	x := filepath.Join(j, "x.txt")
	want := elevate.Places([]string{x})
	if filepath.Dir(want[0]) == j {
		t.Fatalf("place %q", want)
	}

	tg.Drop([]string{x}, dnd.Shift, pt(d.rowPoint(10)), dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("moved", func() bool { return exists(filepath.Join(root, "x.txt")) && !exists(x) })
	jobs := d.allJobs()
	if len(jobs) != 1 || jobs[0].Spec.Staged == "" || !slices.Equal(jobs[0].Spec.Origins, want) {
		t.Errorf("jobs %+v, want the originals %q", jobs, want)
	}
}

// TestDropOriginReplaced: a file saved anew after the drop is not removed
// with the original: the job moved what was dropped.
func TestDropOriginReplaced(t *testing.T) {
	d, root, src := dropDriver(t)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	x := filepath.Join(src, "x.txt")
	stageFiles = func(paths []string) ([]string, []stage.Marks, string, error) {
		staged, marks, dir, err := stage.Stage(paths)
		if err := os.WriteFile(x+".new", []byte("new"), 0o644); err != nil {
			t.Error(err)
		}
		if err := testtemp.Rename(x+".new", x); err != nil {
			t.Error(err)
		}
		return staged, marks, dir, err
	}
	t.Cleanup(func() { stageFiles = stage.Stage })

	tg.Drop([]string{x}, dnd.Shift, pt(d.rowPoint(10)), dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("moved", func() bool {
		jobs := d.allJobs()
		return len(jobs) == 1 && jobs[0].State.Finished()
	})
	if got, _ := os.ReadFile(filepath.Join(root, "x.txt")); string(got) != "x" {
		t.Errorf("moved %q", got)
	}
	if got, _ := os.ReadFile(x); string(got) != "new" {
		t.Errorf("original %q, want the new content", got)
	}
	if errs := d.allJobs()[0].Errors; len(errs) != 1 || errs[0].Path != x {
		t.Errorf("errors %v, want one for %s", errs, x)
	}
}
