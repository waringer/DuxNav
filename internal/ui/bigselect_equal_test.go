package ui

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/vfs"
)

// memLister shows es as the entries of dir.
func memLister(t *testing.T, dir string, es []vfs.Entry) *app.Lister {
	t.Helper()
	l := app.NewLister(listFS{es}, func() {})
	t.Cleanup(l.Close)
	l.Navigate(t.TempDir())
	for deadline := time.Now().Add(10 * time.Second); l.Loading || l.Sorting || l.Len() != len(es); l.Update() {
		if time.Now().After(deadline) {
			t.Fatal("not loaded")
		}
		time.Sleep(time.Millisecond)
	}
	l.Path = dir // the names are all the tested code reads
	return l
}

// TestLookupsAsOneByOne: rename, copy and restore find the entries of their
// paths as by looking for each name, also in another case, and leave out
// those that are gone.
func TestLookupsAsOneByOne(t *testing.T) {
	search := app.FormatSearchPath(app.SearchQuery{From: `C:\from`})
	for _, dir := range []string{`C:\list`, app.RecycleBin, search} {
		for seed := range uint64(40) {
			r := rand.New(rand.NewPCG(seed, 3))
			var es []vfs.Entry
			for i := range 1 + r.IntN(30) {
				e := vfs.Entry{Name: fmt.Sprintf("Name%d.txt", i), Size: int64(i)}
				if r.IntN(4) == 0 {
					e.Attr = vfs.AttrDir
				}
				if dir != `C:\list` {
					sub, name := fmt.Sprint("sub", r.IntN(3)), e.Name
					e.Name = filepath.Join(`C:\from`, sub, name)
					switch {
					case dir == search:
						e.Ext = &vfs.EntryExt{Display: name, Origin: sub}
					case r.IntN(4) > 0:
						e.Ext = &vfs.EntryExt{Display: name, Origin: filepath.Dir(e.Name)}
						if r.IntN(3) == 0 {
							e.Ext.Origin = ""
						}
					}
				}
				es = append(es, e)
			}
			l := memLister(t, dir, es)
			var paths []string
			for range r.IntN(20) {
				p := l.Join(es[r.IntN(len(es))].Name)
				switch r.IntN(8) {
				case 0:
					p = strings.ToUpper(p)
				case 1:
					p += "gone"
				}
				paths = append(paths, p)
			}
			at := func(p string) int {
				if dir == `C:\list` {
					p = filepath.Base(p)
				}
				return l.IndexOf(p)
			}

			kinds := clipKinds{folders: len(paths) > 0, files: len(paths) > 0}
			var back, into []job.Item
			for _, p := range paths {
				i := at(p)
				if i < 0 {
					kinds = clipKinds{}
					continue
				}
				e := l.Entry(i)
				if e.IsDir() {
					kinds.files = false
				} else {
					kinds.folders = false
				}
				if e.Ext != nil {
					into = append(into, job.Item{Src: p, Dst: filepath.Join(`D:\to`, e.DisplayName())})
					if e.Ext.Origin != "" {
						back = append(back, job.Item{Src: p, Dst: filepath.Join(e.Ext.Origin, e.DisplayName())})
					}
				}
			}
			if got := knownKinds(l, false, paths); got != kinds {
				t.Fatalf("%s %d: kinds %v, want %v of %q", dir, seed, got, kinds, paths)
			}
			if got := restoreInto(l, paths, `D:\to`); !slices.Equal(got, into) {
				t.Fatalf("%s %d: into %v, want %v", dir, seed, got, into)
			}
			if got := restoreItems(l, paths); !slices.Equal(got, back) {
				t.Fatalf("%s %d: back %v, want %v", dir, seed, got, back)
			}
			for _, b := range []struct {
				ok   func(*vfs.Entry) bool
				want int
			}{{nil, len(paths)}, {isBinItem, len(into)}, {hasOrigin, len(back)}} {
				c := &cmdCtx{cmdTarget: cmdTarget{p: paneParts{l: l}, items: append([]string{}, paths...)}}
				if got := hasBinItems(c, b.ok); got != (b.want > 0) {
					t.Fatalf("%s %d: has items %v, want %d", dir, seed, got, b.want)
				}
			}

			if dir == app.RecycleBin {
				continue
			}
			for pos := range l.Len() {
				if r.IntN(2) == 0 {
					l.Click(pos, true, false)
				}
			}
			var items []rename.Item
			var entries []vfs.Entry
			for _, p := range targets(l) {
				e := l.Entry(at(p))
				it := rename.Item{Name: e.DisplayName(), Dir: e.IsDir(), Size: e.Size, ModTime: time.Unix(e.ModTime, 0), Parent: filepath.Base(filepath.Dir(p))}
				if dir == search {
					it.Folder = app.Origin(e)
				}
				items, entries = append(items, it), append(entries, *e)
			}
			got := renameItems(l)
			if !slices.Equal(got, items) {
				t.Fatalf("%s %d: items %v, want %v", dir, seed, got, items)
			}
			got = append(got, rename.Item{Name: "gone"})
			if es := listerEntries(l, got); !slices.Equal(es, entries) {
				t.Fatalf("%s %d: entries %v, want %v", dir, seed, es, entries)
			}
		}
	}
}

// TestJobMarksTogether: many entries asked at once are dimmed like each of
// them, in a folder and among search hits of several folders.
func TestJobMarksTogether(t *testing.T) {
	d, other, fsys := markDriver(t, "a.txt")
	defer close(fsys.open)
	u, l := d.u, d.u.lister()
	var srcs, names []string
	for i := range 40 {
		n := fmt.Sprintf("m%02d.txt", i)
		writeFile(t, filepath.Join(other, n), "x")
		srcs, names = append(srcs, filepath.Join(other, n)), append(names, n)
	}
	names = append(names, "a.txt")
	u.jobs.q.Add(job.Spec{Kind: job.Move, Sources: srcs, Dest: l.Path})
	shown := func(n string) bool { return u.jobMarks.dimmed(l.Join(n)) && l.IndexOf(n) >= 0 } // the rows come later than the marks
	d.waitFor("planned", func() bool { return shown("m39.txt") && shown("m00.txt") })
	check := func(l *app.Lister, names []string) {
		t.Helper()
		got := u.jobMarks.dimmedIn(l, len(names), func(i int) string { return names[i] })
		n := 0
		for i, name := range names {
			want := u.jobMarks.dimmed(l.Join(name))
			if want {
				n++
			}
			if got == nil || got[i] != want {
				t.Fatalf("%s: %v, want %v", name, got, want)
			}
		}
		if n == 0 || n == len(names) {
			t.Fatalf("%d of %d dimmed", n, len(names))
		}
	}
	check(l, names)
	hits := &app.Lister{Path: app.FormatSearchPath(app.SearchQuery{From: other})}
	var paths []string
	for i, n := range names {
		paths = append(paths, l.Join(n), filepath.Join(other, n), filepath.Join(other, fmt.Sprint(i), n))
	}
	check(hits, paths)
	if u.jobMarks.dimmedIn(l, 1, func(int) string { return "a.txt" }) != nil {
		t.Error("none dimmed: want nil")
	}

	// Select all leaves them out, and with all selected ones in use there
	// is nothing to cut.
	l.SelectAll()
	if got := l.SelectedNames(); !slices.Equal(got, []string{"a.txt"}) {
		t.Fatalf("selected %q", got)
	}
	if u.commandDisabled(u.toolbarTarget(), "Clipboard CUT") {
		t.Error("Cut is grey with a.txt selected")
	}
	l.MoveCursor(l.IndexOf("m00.txt"), false, false)
	if !u.commandDisabled(u.toolbarTarget(), "Clipboard CUT") || !u.commandDisabled(u.toolbarTarget(), "Rename PANEL") {
		t.Error("not grey on an entry in use")
	}
}

// TestRenamePatternListLeft: the names are computed in the background; if
// the lister shows another folder by then, nothing is renamed.
func TestRenamePatternListLeft(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{})
	l := d.u.lister()
	dir := l.Path
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	l.SelectNames(map[string]bool{"a.txt": true})
	outcome := make(chan error, 1)
	err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), `Rename PATTERN="x{ext}"`, func(err error) { outcome <- err })
	if err != errPending {
		t.Fatalf("not in the background: %v", err)
	}
	l.Navigate(sub)
	for deadline := time.Now().Add(5 * time.Second); l.Path != sub; l.Update() { // no frame yet: it would take the names
		if time.Now().After(deadline) {
			t.Fatal("not there")
		}
		time.Sleep(time.Millisecond)
	}
	d.waitFor("outcome", func() bool { return len(outcome) > 0 })
	if err := <-outcome; err == nil || !strings.Contains(err.Error(), "list changed") {
		t.Fatalf("outcome %v", err)
	}
	if !exists(filepath.Join(dir, "a.txt")) || len(d.u.queue().Snapshot()) != 0 {
		t.Fatal("renamed")
	}
}
