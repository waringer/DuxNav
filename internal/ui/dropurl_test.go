package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform/dnd"
)

// A link from a browser becomes "Title.url" in the folder it is dropped
// on, selected in the list; a second one is numbered.
func TestDropURL(t *testing.T) {
	d, root, _ := dropDriver(t)
	d.useQueue(&fakeRecycle{})
	tg := newDropTarget(d.u)
	l := d.u.lister()
	free, sub := pt(d.rowPoint(10)), pt(d.rowPoint(l.IndexOf("sub")))
	link := dnd.URL{URL: "https://example.com/a", Title: "Example: Domain"}
	const content = "[InternetShortcut]\r\nURL=https://example.com/a\r\n"

	if e, label := tg.OverURL(link, 0, sub); e != dnd.Link || label.Name != "sub" {
		t.Fatalf("over the folder: %v %+v", e, label)
	}
	tg.DropURL(link, 0, free, dnd.Link)
	first := filepath.Join(root, "Example_ Domain.url")
	d.waitFor("created", func() bool { return exists(first) && len(d.u.jobs.follow) == 0 })
	if b, err := os.ReadFile(first); err != nil || string(b) != content {
		t.Fatalf("content %q (%v)", b, err)
	}
	d.waitFor("selected", func() bool {
		k := l.IndexOf("Example_ Domain.url")
		return k >= 0 && l.IsSelected(k)
	})

	tg.DropURL(link, dnd.Right, free, dnd.Copy) // the right button makes it at once
	d.waitFor("numbered", func() bool { return exists(filepath.Join(root, "Example_ Domain (2).url")) })
	tg.DropURL(dnd.URL{URL: "https://example.com/"}, 0, sub, dnd.Link)
	d.waitFor("in sub, named after the host", func() bool { return exists(filepath.Join(root, "sub", "example.com.url")) })

	// No shortcut to a script; the dialog says why.
	tg.DropURL(dnd.URL{URL: "javascript:alert(1)", Title: "evil"}, 0, free, dnd.Link)
	d.settle()
	d.tabDialogIs("Cannot drop")
	if exists(filepath.Join(root, "evil.url")) {
		t.Fatal("shortcut to a script")
	}
}

// Links go into real folders only: not into This PC or a search, not onto
// the icon panel or the toolbars.
func TestURLZone(t *testing.T) {
	for _, c := range []struct {
		z    dropZone
		want bool
	}{
		{dropZone{dir: `C:\Temp`}, true},
		{dropZone{dir: `C:\Temp`, program: &dropProgram{}}, true},
		{dropZone{dir: app.ThisPC}, false},
		{dropZone{dir: app.RecycleBin}, false},
		{dropZone{dir: app.SearchRoot}, false},
		{dropZone{}, false},
		{dropZone{dir: `C:\Temp`, accept: func([]string, image.Point) {}}, false},
	} {
		if got := urlZone(c.z); got != c.want {
			t.Errorf("urlZone(%q, accept %v): %v", c.z.dir, c.z.accept != nil, got)
		}
	}
}
