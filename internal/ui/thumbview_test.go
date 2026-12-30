package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/op/paint"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/thumbs"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// writePNG writes a w×h red PNG file.
func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0xff
		if i%4 == 1 || i%4 == 2 {
			img.Pix[i] = 0
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// thumbDriver shows a folder with a picture a.png (64×32), a damaged
// bad.png, a text file and a folder d.png.
func thumbDriver(t *testing.T) (*uiDriver, string) {
	t.Helper()
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "a.png"), 64, 32)
	for name, data := range map[string]string{"bad.png": "x", "c.txt": "text"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "d.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := t.TempDir()
	config.SetDir(cfg)
	t.Cleanup(func() { config.SetDir("") })
	d := newDriver(t)
	d.u.Start(nil, root) // settings.json for Setting, the cache in cfg
	d.settle()
	return d, root
}

// asked returns the files the thumbnails were asked for (made or failed).
func (t *thumbView) asked() []string {
	var out []string
	for r := range t.mem.m {
		out = append(out, filepath.Base(r.Path))
	}
	for r := range t.failed {
		out = append(out, filepath.Base(r.Path))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// thumbRow returns the row of name in l.
func thumbRow(t *testing.T, l *app.Lister, name string) int {
	t.Helper()
	for i := range l.Len() {
		if l.Entry(i).Name == name {
			return i
		}
	}
	t.Fatalf("no row %s", name)
	return -1
}

// TestThumbnailsInTiles: the tile views show thumbnails of pictures
// (centred in a square of the icon size), not of folders or other files;
// a damaged picture keeps its icon and is not asked again; Details asks
// for none, nor do tiles with thumbnails off.
func TestThumbnailsInTiles(t *testing.T) {
	d, _ := thumbDriver(t)
	u, tv := d.u, &d.u.thumbView
	l := u.lister()
	for range 3 {
		d.frame()
	}
	if got := tv.asked(); len(got) != 0 || !tv.idle() {
		t.Fatalf("Details asked for %v", got)
	}

	d.runLine("Set VIEW=large")
	d.waitFor("thumbnails", func() bool { return tv.idle() && len(tv.asked()) == 2 })
	if got := tv.asked(); !slices.Equal(got, []string{"a.png", "bad.png"}) {
		t.Fatalf("asked for %v", got)
	}
	px := 96 // Large icons at 1 px per dp
	a := thumbRow(t, l, "a.png")
	ic := u.rowIcon(l, a, px)
	if !ic.Ok || ic.Op.Size() != image.Pt(px, px) {
		t.Fatalf("a.png: ok %v, size %v", ic.Ok, ic.Op.Size())
	}
	// noIcons: without a thumbnail, no icon at all.
	if ic := u.rowIcon(l, thumbRow(t, l, "bad.png"), px); ic.Ok {
		t.Fatal("bad.png has a picture")
	}
	before := len(tv.failed)
	for range 3 {
		d.frame()
	}
	if !tv.idle() || len(tv.failed) != before {
		t.Fatal("bad.png asked again")
	}

	// Off: the icons again, nothing asked.
	d.runLine("Settings thumbnails.show=off")
	tv.mem.reset()
	clear(tv.failed)
	for range 3 {
		d.frame()
	}
	if got := tv.asked(); len(got) != 0 || u.rowIcon(l, a, px).Ok {
		t.Fatalf("off: asked for %v", got)
	}
	d.runLine("Settings thumbnails.show=on")
	d.waitFor("thumbnails again", func() bool { return u.rowIcon(l, a, px).Ok })
}

// TestThumbable: thumbnails in folders and search results, not in the
// recycle bin or This PC, not of files only online or placeholders.
func TestThumbable(t *testing.T) {
	d, root := thumbDriver(t)
	u := d.u
	l := u.lister()
	l.View = app.ViewHugeIcons
	a := thumbRow(t, l, "a.png")
	e := l.Entry(a)
	if !u.thumbable(l, a, e) {
		t.Fatal("a.png in a folder: no thumbnail")
	}
	for _, c := range []struct {
		path string
		want bool
	}{{app.SearchRoot + `\x`, true}, {app.RecycleBin, false}, {app.ThisPC, false}, {root, true}} {
		l.Path = c.path
		if got := u.thumbable(l, a, e); got != c.want {
			t.Errorf("%s: %v, want %v", c.path, got, c.want)
		}
	}
	l.Path = root
	e.Attr |= vfs.AttrOffline
	if u.thumbable(l, a, e) {
		t.Error("a file only online has a thumbnail")
	}
	e.Attr &^= vfs.AttrOffline
	for _, v := range []app.ViewMode{app.ViewDetails, app.ViewList} {
		l.View = v
		if u.thumbable(l, a, e) {
			t.Errorf("view %v has thumbnails", v)
		}
	}
	l.View = app.ViewPower
	if !u.thumbable(l, a, e) {
		t.Error("Power has no thumbnails")
	}
	l.Path = app.RecycleBin
	if u.thumbable(l, a, e) {
		t.Error("Power has thumbnails in the recycle bin")
	}
}

// TestThumbnailsInPower (M10d2): the rows of Power show thumbnails, a wide
// picture raised to the middle of the row; other files keep their icon at
// full size, also with thumbnails off.
func TestThumbnailsInPower(t *testing.T) {
	d, _ := thumbDriver(t)
	u, tv := d.u, &d.u.thumbView
	l := u.lister()
	a := thumbRow(t, l, "a.png")
	d.runLine("Set VIEW=power")
	d.waitFor("thumbnails", func() bool { return tv.idle() && len(tv.asked()) == 2 })
	if got := tv.asked(); !slices.Equal(got, []string{"a.png", "bad.png"}) {
		t.Fatalf("asked for %v", got)
	}
	const px = 48
	// 64×32 is 48×24 in the square: 12 px above and below.
	ic := u.rowIcon(l, a, px)
	if !ic.Ok || ic.Op.Size() != image.Pt(px, px) || ic.Raise != 12 || ic.Size != 0 {
		t.Fatalf("a.png: ok %v, size %v, raised %d, Size %d", ic.Ok, ic.Op.Size(), ic.Raise, ic.Size)
	}
	for _, name := range []string{"bad.png", "c.txt", "d.png"} {
		if ic := u.rowIcon(l, thumbRow(t, l, name), px); ic.Raise != 0 || ic.Size != 0 {
			t.Errorf("%s: raised %d, Size %d", name, ic.Raise, ic.Size)
		}
	}
	// Known size, no thumbnail yet: the icon at full size, in place.
	tv.mem.reset()
	if ic := u.rowIcon(l, a, px); ic.Ok || ic.Raise != 0 || ic.Size != 0 {
		t.Errorf("while made: ok %v, raised %d, Size %d", ic.Ok, ic.Raise, ic.Size)
	}
	d.waitFor("the thumbnail again", func() bool { return u.rowIcon(l, a, px).Ok })

	// The tiles stand at the bottom: not raised.
	d.runLine("Set VIEW=medium")
	d.waitFor("the thumbnail in the tiles", func() bool { return u.rowIcon(l, a, px).Ok })
	if ic := u.rowIcon(l, a, px); ic.Raise != 0 {
		t.Errorf("tiles: raised %d", ic.Raise)
	}

	d.runLine("Set VIEW=power")
	d.runLine("Settings thumbnails.show=off")
	if ic := u.rowIcon(l, a, px); ic.Ok || ic.Raise != 0 {
		t.Errorf("off: ok %v, raised %d", ic.Ok, ic.Raise)
	}
}

// TestThumbCacheSettings: the cache opens in the cache folder of the
// configuration; another size and folder take effect at once; a folder
// that cannot be used shows a dialog and the note in red; Clear cache
// empties the cache on disk and in memory.
func TestThumbCacheSettings(t *testing.T) {
	d, file := setPanelDriver(t, "")
	u, tv := d.u, &d.u.thumbView
	cfg := filepath.Dir(file)
	opened := func() bool { return tv.cache != nil && !tv.opening }
	d.waitFor("cache", opened)
	if s, bad := thumbDirNote(u); bad || s != "In use: "+filepath.Join(cfg, "cache", "thumbs") {
		t.Fatalf("note %q", s)
	}

	d.runLine("Settings thumbnails.cacheSize=1024")
	if s, _ := thumbUsageNote(u); !strings.HasSuffix(s, " of "+app.FormatSize(1024<<20)+" used.") {
		t.Fatalf("usage %q", s)
	}
	d.runLine("Settings thumbnails.cacheSize=77")
	if _, labels := thumbSizeOptions(&u.settings); !slices.Contains(labels, "77 MB (settings.json)") {
		t.Fatalf("options %v", labels)
	}
	if m := savedSettings(t, u, file); m["thumbnails"].(map[string]any)["cacheSize"] != 77.0 {
		t.Fatalf("saved %v", m)
	}

	// A file is no folder: a dialog, the note in red, still thumbnails.
	bad := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(bad, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	u.setSetting(settingDefs[defIndex(t, "thumbnails.cacheDir")], bad)
	d.dialogIs("Thumbnail cache")
	if s, isBad := thumbDirNote(u); !isBad || !strings.Contains(s, bad) {
		t.Fatalf("bad folder: note %q", s)
	}
	d.key(key.NameReturn, 0) // OK
	d.settle()

	// A relative folder is in the configuration folder.
	d.runLine("Settings thumbnails.cacheDir=rel")
	d.waitFor("cache in rel", func() bool { return opened() && tv.err == nil })
	want := filepath.Join(cfg, "rel")
	if s, _ := thumbDirNote(u); s != "In use: "+want {
		t.Fatalf("rel: note %q", s)
	}

	// Clear cache: the disk and the memory.
	pic := filepath.Join(t.TempDir(), "p.png")
	writePNG(t, pic, 8, 8)
	if _, err := tv.cache.Get(pic, 1, time.Unix(1, 0), 256); err != nil {
		t.Fatal(err)
	}
	if tv.cache.Usage() == 0 {
		t.Fatal("nothing in the cache")
	}
	tv.mem.put(thumbs.Req{Path: pic, Px: 4}, paint.NewImageOp(image.NewRGBA(image.Rect(0, 0, 4, 4))))
	tv.failed[thumbs.Req{Path: "x"}] = true
	u.clearThumbs()
	if tv.mem.len() != 0 || len(tv.failed) != 0 {
		t.Fatal("memory not cleared")
	}
	d.waitFor("cleared", func() bool { return !tv.clearing })
	if tv.cache.Usage() != 0 {
		t.Fatalf("usage %d after clearing", tv.cache.Usage())
	}
	if entries, _ := os.ReadDir(tv.cache.Dir()); len(entries) != 0 {
		t.Fatalf("left %v", entries)
	}
}

// TestThumbSection: the page Lister shows its settings first, the section
// Thumbnails below them with its settings and the button, then the section
// Viewer.
func TestThumbSection(t *testing.T) {
	p := &setPanel{}
	p.pages.Value = setPageLister
	p.groups = make([]widget.RadioGroup, len(settingDefs))
	items := p.formItems()
	var paths []string
	for _, i := range items {
		switch {
		case i >= 0:
			paths = append(paths, settingDefs[i].path)
		case isActionItem(i):
			paths = append(paths, english(setActions[actionOf(i)].button))
		}
	}
	want := []string{"thumbnails.show", "thumbnails.cacheDir", "thumbnails.cacheSize", "Clear cache", "viewer.position", "viewer.wrap", "viewer.textLimit"}
	if len(paths) < 8 || paths[0] != "lister.typeAhead" || !slices.Equal(paths[len(paths)-7:], want) {
		t.Fatalf("items %v", paths)
	}
}

// TestThumbCacheDirComplete: the field Folder lists the folders that start
// with its text, files not; Tab takes one and the field keeps the focus
// without applying it; Esc closes the list and keeps the text.
func TestThumbCacheDirComplete(t *testing.T) {
	d, root := thumbDriver(t)
	u, p := d.u, &d.u.setPanel
	d.openSettings()
	if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Settings PAGE=lister", nil); err != nil {
		t.Fatal(err)
	}
	d.settle()
	f := &p.fields[defIndex(t, "thumbnails.cacheDir")]
	f.edit.Show("")
	d.frame()
	d.frame()
	if !d.focusedOn(f.edit.Tag()) {
		t.Fatal("the field has no focus")
	}
	d.typeText(root + `\`)
	want := root + `\d.png\`
	d.waitFor("folders", func() bool {
		items, _ := p.dirComp.Completions()
		return len(items) == 1 && items[0].Text == want
	})
	d.key(key.NameTab, 0)
	d.frame()
	if got := f.edit.Editor().Text(); got != want || !d.focusedOn(f.edit.Tag()) || u.settings.Thumbnails.CacheDir != "" {
		t.Fatalf("after Tab: %q, focus %v, applied %q", got, d.focusedOn(f.edit.Tag()), u.settings.Thumbnails.CacheDir)
	}
	d.typeText("x")
	d.key("Space", key.ModCtrl) // asks again: d.png has no folders
	d.settle()
	if p.dirComp.Open() {
		t.Fatal("a list for a folder without folders")
	}
	d.key(key.NameDeleteBackward, 0)
	d.key(key.NameDeleteBackward, 0)
	d.key(key.NameDeleteBackward, 0) // …\d.pn
	d.waitFor("folders again", func() bool { return p.dirComp.Open() })
	d.key(key.NameEscape, 0)
	d.frame()
	if p.dirComp.Open() || f.edit.Editor().Text() != root+`\d.pn` || !p.show {
		t.Fatalf("after Esc: open %v, text %q, panel %v", p.dirComp.Open(), f.edit.Editor().Text(), p.show)
	}
}

// TestSetFieldLabels: each text field of the panel has a label of its own;
// without one the field would show the label of a filter.
func TestSetFieldLabels(t *testing.T) {
	for _, d := range settingDefs {
		if d.field && d.column == "" {
			t.Errorf("%s: field without a label", d.path)
		}
	}
}

// TestThumbLRU: beyond its pixels the thumbnails drawn least recently go.
func TestThumbLRU(t *testing.T) {
	c := newThumbLRU(3 * 10 * 10)
	op := paint.NewImageOp(image.NewUniform(color.Black))
	for _, p := range []string{"a", "b", "c"} {
		c.put(thumbs.Req{Path: p, Px: 10}, op)
	}
	c.get(thumbs.Req{Path: "a", Px: 10})
	c.put(thumbs.Req{Path: "d", Px: 10}, op)
	if _, ok := c.get(thumbs.Req{Path: "b", Px: 10}); ok || c.len() != 3 {
		t.Fatalf("b kept, %d entries", c.len())
	}
	if _, ok := c.get(thumbs.Req{Path: "a", Px: 10}); !ok {
		t.Fatal("a dropped")
	}
}

// TestThumbRowHeights: in the tiles the height of a picture is known from
// its header and fits the square as the thumbnail does; files without a
// thumbnail are as high as the icon; the version changes with them.
func TestThumbRowHeights(t *testing.T) {
	d, _ := thumbDriver(t)
	u, tv := d.u, &d.u.thumbView
	l := u.lister()
	px := 96
	a := thumbRow(t, l, "a.png")
	if h := u.rowIconHeight(l, a, px); h != px {
		t.Fatalf("Details: a.png %d high", h)
	}
	ver := u.thumbHeightVer()
	d.runLine("Set VIEW=large")
	d.waitFor("sizes", func() bool { return tv.idle() && len(tv.sizes) > 0 })
	if u.thumbHeightVer() == ver {
		t.Fatal("version unchanged")
	}
	if h := u.rowIconHeight(l, a, px); h != 32 {
		t.Fatalf("a.png (64×32) %d high in %d", h, px)
	}
	if h := u.rowIconHeight(l, a, 48); h != 24 {
		t.Fatalf("a.png %d high in 48", h)
	}
	for _, name := range []string{"bad.png", "c.txt", "d.png"} {
		if h := u.rowIconHeight(l, thumbRow(t, l, name), px); h != px {
			t.Fatalf("%s %d high", name, h)
		}
	}
	for _, c := range []struct {
		s      image.Point
		px, to int
	}{{image.Pt(400, 200), 100, 50}, {image.Pt(200, 400), 100, 100}, {image.Pt(80, 40), 100, 40}, {image.Point{}, 100, 100}} {
		if h := fitHeight(c.s, c.px); h != c.to {
			t.Errorf("fitHeight(%v, %d) = %d, want %d", c.s, c.px, h, c.to)
		}
	}
}
