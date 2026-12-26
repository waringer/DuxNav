package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/vfs"
)

// listPlace is what the list shows at its top: the first row and how far
// it is above the edge.
type listPlace struct{ first, top int }

func (d *uiDriver) place() listPlace {
	list := d.tv().list
	first, _ := list.VisibleRows()
	top, _ := list.ItemTop(first)
	return listPlace{first, top}
}

// scrollDown turns the wheel until the first rows are out of view; the
// cursor stays where it is.
func (d *uiDriver) scrollDown(dy float32) listPlace {
	d.t.Helper()
	cursor := d.u.lister().Cursor
	first, _ := d.tv().list.VisibleRows()
	d.wheel(d.itemPoint(first+1), dy, 0)
	p := d.place()
	if p.first <= first || d.u.lister().Cursor != cursor {
		d.t.Fatalf("wheel: %+v, cursor %d (was %d)", p, d.u.lister().Cursor, cursor)
	}
	return p
}

func setBinItems(items []string) {
	fakeBinItems.Lock()
	fakeBinItems.items = items
	fakeBinItems.Unlock()
}

// TestRecycleBinKeepsPlace (F27a): a notification of the recycle bin reads
// it anew; the list stays where the wheel left it, wherever the cursor is.
func TestRecycleBinKeepsPlace(t *testing.T) {
	var names []string
	for i := range 201 {
		names = append(names, fmt.Sprintf(`C:\f%03d.txt`, i))
	}
	d, items := binDriver(t, names...)
	l := d.u.lister()
	l.SetSortSpec(app.SortSpec{Key: app.ByName})
	for _, set := range []string{"VIEW=details GROUP=none", "VIEW=large", "VIEW=list", "VIEW=details GROUP=type", "VIEW=large GROUP=type"} {
		for _, cursor := range []int{-1, 2} {
			t.Run(fmt.Sprintf("%s cursor %d", set, cursor), func(t *testing.T) {
				old := d.t
				d.t = t
				defer func() { d.t = old }()
				read := func(items []string) {
					t.Helper()
					setBinItems(items)
					d.u.binChanged()
					if !l.Loading {
						t.Fatal("not read anew")
					}
					d.settle()
					if l.Len() != len(items) {
						t.Fatalf("%d entries, want %d", l.Len(), len(items))
					}
				}
				// Opened anew: the cursor was never moved.
				setBinItems(items[1:])
				d.runLine("Go " + `"` + t.TempDir() + `"`)
				d.settle()
				d.runLine("Go RECYCLEBIN")
				d.settle()
				d.run("Set " + set)
				d.settle()
				if cursor >= 0 {
					l.Click(cursor, false, false)
					d.settle()
				}
				at := d.scrollDown(777)
				read(items[1:])
				if got := d.place(); got != at {
					t.Errorf("nothing changed: at %+v, was %+v", got, at)
				}
				read(items) // one more at the top
				if got := d.place(); got != at {
					t.Errorf("one more: at %+v, was %+v", got, at)
				}
				if cursor >= 0 {
					if e, _ := l.CursorEntry(); e.Name != items[1+cursor] || !l.IsSelected(l.Cursor) {
						t.Errorf("cursor on %s", e.Name)
					}
				}
				read(items[:5]) // less than what is above
				if got := d.place(); got.first != 0 {
					t.Errorf("few left: at %+v", got)
				}
			})
		}
	}
}

// The wheel turned while the bin is still being read counts, too.
func TestRefreshScrolledMeanwhile(t *testing.T) {
	var names []string
	for i := range 100 {
		names = append(names, fmt.Sprintf(`C:\f%03d.txt`, i))
	}
	d, _ := binDriver(t, names...)
	d.scrollDown(300)
	fakeBinItems.Lock() // reading waits
	d.u.binChanged()
	d.frame()
	at := d.scrollDown(400)
	fakeBinItems.Unlock()
	d.settle()
	if got := d.place(); got != at {
		t.Errorf("at %+v, was %+v", got, at)
	}
}

// slowFS lists in batches of 20 entries, each once step gets a value (nil:
// at once).
type slowFS struct {
	vfs.Provider
	step *chan struct{}
}

func (f slowFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	step := *f.step
	return f.Provider.List(ctx, dir, func(b []vfs.Entry) {
		for len(b) > 0 {
			if step != nil {
				select {
				case <-step:
				case <-ctx.Done():
					return
				}
			}
			n := min(20, len(b))
			out(b[:n:n])
			b = b[n:]
		}
	})
}

// F5, another tab and back, and a listing that comes in batches with frames
// between them keep the place in a folder; an entry awaited is still
// scrolled to.
func TestRefreshKeepsPlace(t *testing.T) {
	old := localFS
	step := new(chan struct{})
	localFS = func() vfs.Provider { return slowFS{old(), step} }
	t.Cleanup(func() { localFS = old })
	d := newFileDriver(t, numbered(200)...)
	l := d.u.lister()
	l.Click(1, false, false)
	d.settle()
	at := d.scrollDown(1500)
	check := func(what string) {
		t.Helper()
		if got := d.place(); got != at {
			t.Fatalf("%s: at %+v, was %+v", what, got, at)
		}
		if l.Cursor != 1 || !l.IsSelected(1) {
			t.Fatalf("%s: cursor %d", what, l.Cursor)
		}
	}
	l.Reload()
	d.settle()
	check("reload")

	d.u.ws.AddTab(d.u.ws.Active, t.TempDir(), 0, true)
	d.settle()
	if d.u.lister() == l {
		t.Fatal("no new tab")
	}
	d.u.ws.SelectTab(d.u.ws.Active, 0)
	d.settle()
	if d.u.lister() != l {
		t.Fatal("not back")
	}
	check("tab")

	*step = make(chan struct{})
	l.Reload()
	short := false
	for l.Loading {
		select {
		case *step <- struct{}{}:
		default:
		}
		<-d.dirty
		d.frame()
		short = short || l.Len() > 0 && l.Len() < at.first
	}
	*step = nil
	d.settle()
	if !short {
		t.Fatal("the list was never shorter")
	}
	check("batches")

	// Refreshed again after the first batch.
	*step = make(chan struct{}, 1)
	*step <- struct{}{}
	l.Reload()
	until(t, d, "first batch", func() bool { return l.Len() == 20 })
	*step = nil
	l.Reload()
	d.settle()
	if got := d.place(); got != at {
		t.Fatalf("interrupted: at %+v, was %+v", got, at)
	}

	// A file that comes with the refresh and is awaited.
	l.Suspend()
	if err := os.WriteFile(filepath.Join(l.Path, "f0005"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	l.SelectWhenAppears([]string{"f0005"})
	l.Resume()
	d.settle()
	i := l.IndexOf("f0005")
	if first, n := d.tv().list.VisibleRows(); l.Cursor != i || i < first || i >= first+n {
		t.Fatalf("awaited row %d, cursor %d, shown %d+%d", i, l.Cursor, first, n)
	}
	if top, _ := d.tv().list.ItemTop(i); top != 0 {
		t.Errorf("awaited row at %d, want the top edge", top)
	}
}
