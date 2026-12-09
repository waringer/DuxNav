package ui

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/vfs"
)

// noIcons fails every icon at once, so tests see no background loading.
type noIcons struct{}

func (noIcons) Thread() (func(), error)                { return func() {}, nil }
func (noIcons) Index(icons.Key) (uint32, error)        { return 0, errors.New("no icons") }
func (noIcons) Overlay(icons.Key) (uint32, error)      { return 0, errors.New("no icons") }
func (noIcons) Image(uint32, int) (image.Image, error) { return nil, errors.New("no icons") }

// recIcons records the keys asked for and draws every icon as a square.
type recIcons struct {
	mu   sync.Mutex
	keys []icons.Key
}

func (r *recIcons) Thread() (func(), error) { return func() {}, nil }

func (r *recIcons) Index(k icons.Key) (uint32, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys = append(r.keys, k)
	return uint32(len(r.keys)), nil
}

func (r *recIcons) Overlay(icons.Key) (uint32, error) { return 0, nil }

func (r *recIcons) Image(_ uint32, px int) (image.Image, error) {
	img := image.NewNRGBA(image.Rect(0, 0, px, px))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	return img, nil
}

func (r *recIcons) asked() []icons.Key {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]icons.Key(nil), r.keys...)
}

// Icons are asked for the rows on screen only, and arrive without input.
func TestListIcons(t *testing.T) {
	root := t.TempDir()
	const n = 300
	for i := range n {
		// Programs have an icon per file: one key per row.
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("p%03d.exe", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	rec := &recIcons{}
	d.u.icons = icons.New(rec, d.u.invalidate)
	d.u.Open(root)
	d.settle()
	waitIcons(t, d)

	l := d.u.lister()
	first, count := d.u.view(l).list.VisibleRows()
	if count <= 0 || count >= n {
		t.Fatalf("visible rows %d", count)
	}
	asked := rec.asked()
	// Both panes show the folder; they share the cache.
	if len(asked) < count || len(asked) > count+2 {
		t.Errorf("%d icons asked for %d visible rows", len(asked), count)
	}
	for _, i := range []int{first, first + count - 1} {
		k := icons.KeyFor(l.Join(l.Entry(i).Name), l.Entry(i))
		if _, ok := d.u.icons.Icon(k, int(d.u.th.IconSize)); !ok {
			t.Errorf("row %d: no icon", i)
		}
	}

	// Scroll to the end: the new rows are asked for, not the ones between.
	d.u.view(l).list.EnsureVisible(n - 1)
	d.settle()
	waitIcons(t, d)
	first, count = d.u.view(l).list.VisibleRows()
	if first+count != n {
		t.Fatalf("visible %d+%d", first, count)
	}
	if got := len(rec.asked()); got > 2*count+4 {
		t.Errorf("%d icons asked after scrolling; at most %d visible", got, 2*count)
	}
}

// waitIcons runs frames until the icon cache has nothing left to do.
func waitIcons(t *testing.T, d *uiDriver) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		d.frame()
		if d.u.icons.Idle() {
			d.frame()
			if d.u.icons.Idle() {
				return
			}
		}
		select {
		case <-d.dirty:
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			t.Fatal("icons did not load")
		}
	}
}

// Tabs and the path bar show the icon of the lister's location; their
// texts move right of it.
func TestLocationIcons(t *testing.T) {
	root := t.TempDir()
	d := newDriver(t)
	rec := &recIcons{}
	d.u.icons = icons.New(rec, d.u.invalidate)
	d.u.Open(root)
	d.settle()
	waitIcons(t, d)

	if !slices.Contains(rec.asked(), icons.LocationKey(root)) {
		t.Errorf("location icon not asked: %v", rec.asked())
	}
	slot := int(d.u.th.Pad + d.u.th.IconSize)
	segs := d.tv().crumb.Segments()
	segX := slot
	if br := d.tv().crumb.BackRect(); !br.Empty() {
		segX = br.Max.X // segments are hidden: ‹ stands between the icon and them
	}
	if len(segs) == 0 || segs[0].Rect.Min.X != segX {
		t.Errorf("first segment %v; want it after the %d px icon slot", segs, segX)
	}
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	label := tabLabel(root, true)
	want := min(d.u.th.TextWidth(gtx, label)+int(d.u.th.Pad)+slot, 220) // no room for the × (tabs.closeButton=hover)
	if w := d.u.panes[0].tabs.TabRect(0).Dx(); w != want {
		t.Errorf("tab width %d; want %d", w, want)
	}

	// This PC has its own icon.
	d.u.lister().Navigate(app.ThisPC)
	d.settle()
	waitIcons(t, d)
	if !slices.Contains(rec.asked(), icons.ThisPC) {
		t.Error("This PC icon not asked")
	}
}

// Tree nodes have icons by kind; group headers none.
func TestTreeIcons(t *testing.T) {
	d := newDriver(t)
	rec := &recIcons{}
	d.u.icons = icons.New(rec, d.u.invalidate)
	for _, c := range []struct {
		n    app.Node
		want icons.Key
	}{
		{app.Node{Kind: app.NodeDir, Path: `C:\a`}, icons.Key{Dir: true}},
		{app.Node{Kind: app.NodeDir, Path: `C:\b`, Attr: vfs.AttrReadOnly, Mod: 3}, icons.Key{Dir: true, Path: `C:\b`, Mod: 3}},
		{app.Node{Kind: app.NodeKnown, Path: `C:\Users\x\Desktop`}, icons.ItemKey(`C:\Users\x\Desktop`, true)},
		{app.Node{Kind: app.NodeFavorite, Path: `C:\fav`}, icons.ItemKey(`C:\fav`, true)},
		{app.Node{Kind: app.NodeDrive, Path: `C:\`}, icons.ItemKey(`C:\`, true)},
		{app.Node{Kind: app.NodeServer, Path: `\srv`}, icons.ItemKey(`\srv`, true)},
		{app.Node{Kind: app.NodeShare, Path: `\srv\s`}, icons.ItemKey(`\srv\s`, true)},
	} {
		f := d.u.nodeIcon(&c.n)
		if f == nil {
			t.Errorf("%v: no icon", c.n.Path)
			continue
		}
		// The key is asked at once (the cache is fresh for each key).
		d.u.icons = icons.New(rec, nil)
		before := len(rec.asked())
		f(16)
		for range 500 {
			if len(rec.asked()) > before {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if got := rec.asked(); len(got) != before+1 || got[before] != c.want {
			t.Errorf("%v: asked %+v; want %+v", c.n.Path, got[before:], c.want)
		}
	}
	// Group headers have the theme's icons, unknown groups none.
	for g := range groupIcons {
		f := d.u.nodeIcon(&app.Node{Kind: app.NodeGroup, Group: g})
		if f == nil || !f(16).Ok {
			t.Errorf("group %s: no icon", g)
		}
	}
	if d.u.nodeIcon(&app.Node{Kind: app.NodeGroup, Group: "other"}) != nil {
		t.Error("icon for an unknown group")
	}
	missing := d.u.nodeIcon(&app.Node{Kind: app.NodeFavorite, Path: `C:\gone`, Err: "missing"})
	if missing(16).Faded != true {
		t.Error("missing favorite not faded")
	}
}

// A locked tab shows the theme's lock icon instead of 🔒 in its text.
func TestLockedTabIcon(t *testing.T) {
	root := t.TempDir()
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	d.u.lister().SetLock(app.LockHard)
	d.frame()
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	th := d.u.th
	slots := int(th.Pad+th.IconSize) + int(th.Pad+th.UIIcon)
	want := min(th.TextWidth(gtx, tabLabel(root, true))+int(th.Pad)+slots, 220)
	if w := d.u.panes[0].tabs.TabRect(0).Dx(); w != want {
		t.Errorf("locked tab width %d; want %d (no 🔒 in the text)", w, want)
	}
}

// The favorites dropdown shows the OS icon of each favorite.
func TestFavoritesMenuIcons(t *testing.T) {
	root := t.TempDir()
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	d.u.favorites.Add(root)
	d.u.favoritesMenu(d.u.pane(0), image.Pt(50, 50))
	m := d.u.menu.Menu(0)
	if m == nil {
		t.Fatal("no menu")
	}
	n := 0
	for _, it := range m.Items {
		if it.Image != nil {
			n++
		}
	}
	if n != len(d.u.favorites.Items) || n == 0 {
		t.Errorf("%d of %d favorites have an icon", n, len(d.u.favorites.Items))
	}
}

// Own context menu entries carry the theme's icons; checked ones keep the
// check (the widget prefers it).
func TestMenuIcons(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	d.u.entryMenu(d.u.pane(0), 0, image.Pt(50, 50), false)
	m := d.u.menu.Menu(0)
	if m == nil {
		t.Fatal("no menu")
	}
	want := map[string]string{"Cut": uiicons.MenuCut, "Copy": uiicons.MenuCopy, "Delete": uiicons.MenuDelete,
		"Rename": uiicons.MenuRename, "Copy path": uiicons.MenuCopyPath}
	for _, it := range m.Items {
		if id, ok := want[it.Label]; ok {
			if it.Icon != id {
				t.Errorf("%s: icon %q; want %q", it.Label, it.Icon, id)
			}
			delete(want, it.Label)
		}
	}
	for l := range want {
		t.Errorf("%s: not in the menu", l)
	}
}

// A drive found disconnected shows the shell's disconnected drive icon in
// the tab and path bar, and its own icon again once connected.
func TestDisconnectedDriveIcon(t *testing.T) {
	vol := filepath.VolumeName(t.TempDir())
	if len(vol) != 2 {
		t.Skip("needs a drive letter")
	}
	root := vol + `\`
	t.Cleanup(func() { platform.SetDriveOffline(root, false) })
	d := newDriver(t)
	rec := &recIcons{}
	d.u.icons = icons.New(rec, d.u.invalidate)
	d.u.Open(root)
	d.settle()
	waitIcons(t, d)
	last := func(k icons.Key) int {
		a := rec.asked()
		for i := len(a) - 1; i >= 0; i-- {
			if a[i] == k {
				return i
			}
		}
		return -1
	}
	if last(icons.ItemKey(root, true)) < 0 || last(icons.DisconnectedDrive) >= 0 {
		t.Fatalf("connected: asked %v", rec.asked())
	}

	platform.SetDriveOffline(root, true)
	d.u.drivesChanged()
	d.settle()
	waitIcons(t, d)
	if last(icons.DisconnectedDrive) < 0 {
		t.Fatalf("disconnected: asked %v", rec.asked())
	}

	platform.SetDriveOffline(root, false)
	d.u.drivesChanged()
	d.settle()
	waitIcons(t, d)
	if last(icons.ItemKey(root, true)) < last(icons.DisconnectedDrive) {
		t.Errorf("connected again: asked %v", rec.asked())
	}
}

// A server or share marked disconnected keeps its icon in the tree, faded;
// its children are not affected.
func TestDisconnectedRemoteFaded(t *testing.T) {
	const server, share = `\\offsrv`, `\\offsrv\pub`
	t.Cleanup(func() { platform.SetDriveOffline(share, false) })
	d := newDriver(t)
	d.u.icons = icons.New(&recIcons{}, nil)
	faded := func(kind app.NodeKind, path string) bool {
		return d.u.nodeIcon(&app.Node{Kind: kind, Path: path})(16).Faded
	}
	if faded(app.NodeServer, server) || faded(app.NodeShare, share) {
		t.Fatal("faded without a mark")
	}
	platform.SetDriveOffline(server, true)
	platform.SetDriveOffline(share, true)
	if !faded(app.NodeServer, server) || !faded(app.NodeShare, share) {
		t.Error("marked server or share not faded")
	}
	if faded(app.NodeDir, share+`\sub`) {
		t.Error("folder below a marked share faded")
	}
	platform.SetDriveOffline(share, false) // also clears the server
	if faded(app.NodeServer, server) || faded(app.NodeShare, share) {
		t.Error("faded after the share connected again")
	}
}

// A change of the marks loads the icons of servers and shares again: they
// fail while the server is off, and the cache keeps failures.
func TestDrivesChangedReloadsRemoteIcons(t *testing.T) {
	const server, share = `\\offsrv`, `\\offsrv\pub`
	d := newDriver(t)
	d.u.Open(t.TempDir())
	d.settle()
	rec := &recIcons{}
	d.u.icons = icons.New(rec, d.u.invalidate)
	load := func() {
		for _, n := range []app.Node{{Kind: app.NodeServer, Path: server}, {Kind: app.NodeShare, Path: share}, {Kind: app.NodeDir, Path: share + `\sub`, Attr: vfs.AttrReadOnly}} {
			d.u.nodeIcon(&n)(16)
		}
		waitIcons(t, d)
	}
	count := func(path string) int {
		n := 0
		for _, k := range rec.asked() {
			if k.Path == path {
				n++
			}
		}
		return n
	}
	load()
	d.u.drivesChanged()
	load()
	if count(server) != 2 || count(share) != 2 || count(share+`\sub`) != 1 {
		t.Errorf("asked server %d, share %d, folder %d times; want 2, 2, 1", count(server), count(share), count(share+`\sub`))
	}
}
