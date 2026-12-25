package app

import (
	"context"
	"io/fs"
	"slices"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// statFS lists nothing and finds only the entries in it.
type statFS map[string]vfs.Entry

func (f statFS) List(context.Context, string, func([]vfs.Entry)) error { return nil }

func (f statFS) Stat(_, name string) (vfs.Entry, error) {
	if e, ok := f[name]; ok {
		return e, nil
	}
	return vfs.Entry{}, fs.ErrNotExist
}

// ghostNames lists the names of the placeholder rows.
func ghostNames(l *Lister) []string {
	var out []string
	for i := range l.Len() {
		if l.IsPlaceholder(i) {
			out = append(out, l.Entry(i).Name)
		}
	}
	return out
}

// TestListerPlaceholders: placeholders are sorted in like entries but not
// counted; a shown name (in any case) gets none; the watcher replaces one by
// the entry it finds, keeping selection and cursor, but does not remove one
// still to create; placeholders no longer wanted are looked up on the disk
// and replaced or removed; a new location has none.
func TestListerPlaceholders(t *testing.T) {
	l := newMemLister([]vfs.Entry{{Name: "a.txt", Size: 1}, {Name: "B.txt", Size: 1}, {Name: "c.txt", Size: 1}})
	l.fs = statFS{"e.txt": {Name: "e.txt", Size: 7, ModTime: 9}}
	l.SetPlaceholders(1, []vfs.Entry{{Name: spelled("B.txt", "b.txt")}, {Name: "ab.txt", Size: 5, ModTime: 3}, {Name: "d", Attr: vfs.AttrDir}, {Name: "e.txt"}})
	if got := viewNames(l); !slices.Equal(got, []string{"d", "a.txt", "ab.txt", "B.txt", "c.txt", "e.txt"}) {
		t.Fatalf("view %v", got)
	}
	if got := ghostNames(l); !slices.Equal(got, []string{"d", "ab.txt", "e.txt"}) {
		t.Fatalf("placeholders %v", got)
	}
	if l.Files != 3 || l.Dirs != 0 || l.Bytes != 3 || l.FilteredOut() != 0 || l.PlaceholderKey() != 1 {
		t.Fatalf("files %d dirs %d bytes %d filtered %d key %d", l.Files, l.Dirs, l.Bytes, l.FilteredOut(), l.PlaceholderKey())
	}
	if e := l.Entry(l.IndexOf("ab.txt")); e.ModTime != 0 || e.Size != 5 {
		t.Errorf("placeholder ab.txt: time %d size %d", e.ModTime, e.Size)
	}
	l.SetPlaceholders(1, nil) // the same key: nothing to do
	if len(ghostNames(l)) != 3 {
		t.Fatal("same key changed the placeholders")
	}

	pos := l.IndexOf("ab.txt")
	l.Click(pos, false, false)
	if l.IsSelected(pos) || l.Cursor != pos {
		t.Fatalf("click on a placeholder: selected %v cursor %d (at %d)", l.IsSelected(pos), l.Cursor, pos)
	}
	l.setSelected(l.view[pos], true) // not by the user: the watcher keeps it
	l.applyChanges([]watchItem{{name: "ab.txt", entry: vfs.Entry{Name: "ab.txt", Size: 5, ModTime: 4}, exists: true}, {name: "d"}})
	if pos = l.IndexOf("ab.txt"); l.IsPlaceholder(pos) || !l.IsSelected(pos) || l.Cursor != pos || l.Files != 4 {
		t.Fatalf("after the watcher: placeholder %v selected %v cursor %d (at %d) files %d", l.IsPlaceholder(pos), l.IsSelected(pos), l.Cursor, pos, l.Files)
	}
	if got := ghostNames(l); !slices.Equal(got, []string{"d", "e.txt"}) {
		t.Fatalf("the watcher removed a placeholder still to create: %v", got)
	}

	l.SetPlaceholders(2, nil)
	deadline := time.Now().Add(5 * time.Second)
	for len(ghostNames(l)) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("not resolved: %v", ghostNames(l))
		}
		l.Update()
		time.Sleep(time.Millisecond)
	}
	if l.IndexOf("d") >= 0 || l.IndexOf("e.txt") < 0 || l.Entry(l.IndexOf("e.txt")).ModTime != 9 || l.Files != 5 {
		t.Fatalf("resolved: view %v files %d", viewNames(l), l.Files)
	}

	l.SetPlaceholders(3, []vfs.Entry{{Name: "f.txt"}})
	l.switched, l.target = false, loadTarget{path: "mem2"}
	l.switchToTarget()
	if l.PlaceholderKey() != 0 || len(l.ghosts) != 0 {
		t.Fatalf("new location: key %d, %d placeholders", l.PlaceholderKey(), len(l.ghosts))
	}
}
