package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/vfs"
)

// listFS lists the same entries in every folder.
type listFS struct{ es []vfs.Entry }

func (f listFS) List(_ context.Context, _ string, out func([]vfs.Entry)) error {
	out(f.es)
	return nil
}

func (f listFS) Stat(string, string) (vfs.Entry, error) { return vfs.Entry{}, nil }

// bigWindow is a window with the default toolbars, whose active lister
// shows n files at dir, all selected; with busy a copy elsewhere waits for
// its first file.
func bigWindow(b *testing.B, n int, dir string, busy bool) (*Window, *app.Lister) {
	es := make([]vfs.Entry, n)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("File%06d.txt", i), Size: 1}
		if dir == app.RecycleBin {
			es[i].Ext = &vfs.EntryExt{Origin: `C:\old`}
		}
	}
	u := New(func() {}, func(string) {})
	u.icons = icons.New(noIcons{}, nil)
	u.setToolbars(defaultToolbars())
	l := app.NewLister(listFS{es}, func() {})
	b.Cleanup(l.Close)
	u.ws.Panes[0].Tabs = []*app.Lister{l}
	u.ws.Panes[1].Tabs = []*app.Lister{app.NewLister(listFS{}, func() {})}
	wait := func(what string, ok func() bool) {
		for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				b.Fatal(what)
			}
		}
	}
	l.Navigate(b.TempDir())
	wait("not loaded", func() bool { l.Update(); return !l.Loading && !l.Sorting && l.Len() == n })
	l.Path = dir // the names are all the measured code reads
	if busy {
		root, fsys := b.TempDir(), &heldFS{open: make(chan struct{})}
		src := filepath.Join(root, "f.txt")
		if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
			b.Fatal(err)
		}
		u.jobs.q = job.New(job.Config{FS: fsys, Volume: func(string) (platform.Volume, error) {
			return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil
		}})
		b.Cleanup(func() { u.jobs.q.Close(5 * time.Second) })
		b.Cleanup(func() { close(fsys.open) })
		u.jobs.q.Add(job.Spec{Kind: job.Copy, Sources: []string{src}, Dest: filepath.Join(root, "b")})
		wait("no marks", u.jobs.q.HasMarks)
		u.jobMarks.sync(u.jobs.q)
	}
	u.syncPlaceholders(l)
	l.SelectAll()
	return u, l
}

// BenchmarkBigSelection measures commands on a large selection in the UI
// goroutine.
func BenchmarkBigSelection(b *testing.B) {
	const dir = `C:\big`
	for _, n := range []int{10_000, 100_000} {
		run := func(name string, f func()) {
			b.Run(fmt.Sprintf("%s/%d", name, n), func(b *testing.B) {
				for b.Loop() {
					f()
				}
			})
		}
		for _, busy := range []bool{false, true} {
			u, l := bigWindow(b, n, dir, busy)
			fresh := func() { u.jobMarks.cache = nil } // as after a change of the marks
			job := map[bool]string{false: "", true: "+job"}[busy]
			run("SelectAll"+job, func() { fresh(); l.SelectAll() })
			run("SelectedNames"+job, func() { fresh(); l.SelectedNames() })
			run("toolbar"+job, func() {
				fresh()
				x := u.toolbarTarget()
				for i := range u.toolbars {
					u.toolbarItems(i, x)
				}
			})
			run("button{sel}"+job, func() {
				fresh()
				u.commandDisabled(u.toolbarTarget(), "Run PATH=notepad.exe {sel}")
			})
			if busy {
				continue
			}
			paths := targets(l)
			run("targets", func() { targets(l) })
			run("knownKinds", func() { knownKinds(l, false, paths) })
			items := renameItems(l)
			run("renameItems", func() { renameItems(l) })
			run("listerEntries", func() { listerEntries(l, items) })
			run("AllNames", func() { l.AllNames() })
			p, _ := patternPipeline("{name}_x{ext}")
			rows := p.Preview(items, l.AllNames())
			run("Preview", func() { p.Preview(items, l.AllNames()) })
			run("Blocking", func() { rename.Blocking(rows) })
			u.queue().Close(time.Second) // no job starts
			run("startBulkRename", func() { u.startBulkRename(l, rows, nil) })
		}
		_, l := bigWindow(b, n, app.RecycleBin, false)
		names := l.SelectedNames()
		run("restoreItems", func() { restoreItems(l, names) })
	}
}
