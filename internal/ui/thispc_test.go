package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// ThisPC has columns of its own, shared by all tabs there and kept in the
// session: sizes, used space with percent, file system; Modified is gone.
// Its sort is shared too, and a sort of the drives is refused in folders.
func TestThisPCColumns(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newDriver(t)
	home := t.TempDir()
	d.u.Start(nil, home)
	d.settle()
	l := d.u.lister()
	own := slices.Clone(d.tv().list.Columns)

	l.Navigate(app.ThisPC)
	d.settle()
	cs := d.tv().list.Columns
	want := []string{idName, idType, idTotal, idFree, idUsed, idFS}
	if got := colIDs(cs); !slices.Equal(got, want) {
		t.Fatalf("columns %v, want %v", got, want)
	}
	// The columns of folders do not exist here.
	for _, id := range []string{idSize, idModified, idAttr, idLinks} {
		if err := d.runOn("Column SHOW=" + id); err == nil {
			t.Errorf("Column SHOW=%s in This PC", id)
		}
	}
	i := -1
	for k := range l.Len() {
		if l.Entry(k).Size > 0 {
			i = k
			break
		}
	}
	if i < 0 {
		t.Skip("no drive ready")
	}
	e := l.Entry(i)
	text := func(id string) string { return d.u.cell(l, cs, i, columnIndex(cs, id)).Text }
	if got := text(idTotal); got != app.FormatSize(e.Size) {
		t.Errorf("total %q", got)
	}
	if got := text(idFree); got != app.FormatSize(app.DriveFree(e)) {
		t.Errorf("free %q", got)
	}
	if got := text(idUsed); !strings.HasPrefix(got, app.FormatSize(e.Size-app.DriveFree(e))+" (") || !strings.HasSuffix(got, " %)") {
		t.Errorf("used %q", got)
	}
	if got := text(idFS); got == "" || got != app.DriveFS(e) {
		t.Errorf("file system %q", got)
	}

	d.runLine("Set SORT=free")
	d.settle()
	if l.Sort.Key != app.ByFree {
		t.Fatalf("sort %+v", l.Sort)
	}
	cs[columnIndex(cs, idFS)].Width = 222
	d.frame()
	s := d.u.Snapshot()
	if v := s.ThisPC; v == nil || v.Sort != "free" || !slices.ContainsFunc(v.Cols, func(c ColState) bool { return c.ID == idFS && c.Width == 222 }) {
		t.Fatalf("view in the session %+v", s.ThisPC)
	}

	l.Navigate(home)
	d.settle()
	if got := d.tv().list.Columns; !slices.Equal(got, own) || l.Sort.Key != app.ByName {
		t.Fatalf("back in a folder: columns %v sort %+v", colIDs(got), l.Sort)
	}
	if err := d.runOn("Set SORT=free"); err == nil {
		t.Error("Set SORT=free in a folder")
	}

	d2 := newDriver(t)
	d2.u.Restore(s)
	d2.settle()
	l2 := d2.u.lister()
	l2.Navigate(app.ThisPC)
	d2.settle()
	cs2 := d2.tv().list.Columns
	if j := columnIndex(cs2, idFS); j < 0 || cs2[j].Width != 222 || l2.Sort.Key != app.ByFree {
		t.Fatalf("restored: columns %v sort %+v", cs2, l2.Sort)
	}
}
