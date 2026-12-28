package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// gatedFS is the local file system, but listing the folder blocked waits
// until gate is closed.
type gatedFS struct {
	local.FS
	blocked string
	gate    chan struct{}
}

func (f gatedFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if app.SamePath(dir, f.blocked) {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.FS.List(ctx, dir, out)
}

// useSizes gives all listers a folder size cache computing through p.
func (d *uiDriver) useSizes(p vfs.Provider) {
	d.u.sizes = app.NewDirSizes(p, func() {
		select {
		case d.dirty <- struct{}{}:
		default:
		}
	})
	for _, pn := range d.u.ws.Panes {
		for _, l := range pn.Tabs {
			l.Sizes = d.u.sizes
		}
	}
}

func TestFolderSizesUI(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{"big", filepath.Join("big", "sub"), "slow", filepath.Join("slow", "deep")} {
		os.MkdirAll(filepath.Join(root, p), 0o755)
	}
	os.WriteFile(filepath.Join(root, "big", "a"), make([]byte, 2048), 0o644)
	os.WriteFile(filepath.Join(root, "big", "sub", "b"), make([]byte, 1024), 0o644)
	os.WriteFile(filepath.Join(root, "f.txt"), make([]byte, 5), 0o644)
	// Pass the times of the folders on to the listing of root now: NTFS does
	// it late, and the watcher would report that as a change, dropping the
	// sizes (see TestListerDirSizes).
	past := time.Now().Add(-time.Minute)
	for _, p := range []string{"big", "slow"} {
		if err := os.Chtimes(filepath.Join(root, p), past, past); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	gate := make(chan struct{})
	defer close(gate)
	d.useSizes(gatedFS{blocked: filepath.Join(root, "slow", "deep"), gate: gate})
	l := d.u.lister()
	list := d.tv().list
	sizeCell := func(name string) widget.Cell {
		return d.u.cell(l, list.Columns, l.IndexOf(name), columnIndex(list.Columns, idSize))
	}
	if c := sizeCell("big"); c.Text != "" {
		t.Fatalf("size before: %q", c.Text)
	}

	// Ctrl+Alt+S on the selected folder; the status bar shows a lower
	// bound until then.
	d.click(d.rowPoint(l.IndexOf("big")))
	if s := d.u.status(l).Left; !strings.Contains(s, "≥ 0 B") {
		t.Fatalf("status before: %q", s)
	}
	d.key("S", key.ModShortcut|key.ModAlt)
	d.waitFor("big computed", func() bool { ds, ok := l.DirSize(l.IndexOf("big")); return ok && ds.Done })
	if c := sizeCell("big"); c.Text != "3.0 KB" || c.Color != d.u.th.Fg {
		t.Fatalf("size cell %+v", c)
	}
	if s := d.u.status(l).Left; strings.Contains(s, "≥") || !strings.Contains(s, "3.0 KB / 3.0 KB") {
		t.Fatalf("status after: %q", s)
	}

	// The context menu computes too; while running the cell is dim.
	i := l.IndexOf("slow")
	d.click(d.rowPoint(i))
	d.u.entryMenu(d.u.pane(0), i, image.Pt(50, 50), false)
	clickMenuItem(d, "Calculate size")
	d.frame()
	if !d.u.sizes.Running(filepath.Join(root, "slow")) {
		t.Fatal("not running")
	}
	if c := sizeCell("slow"); c.Text != "0 B" || c.Color != d.u.th.FgDim {
		t.Fatalf("running cell %+v", c)
	}

	// Esc cancels it and keeps the selection; a second Esc clears that.
	d.key(key.NameEscape, 0)
	if d.u.sizes.Running(filepath.Join(root, "slow")) || len(l.SelectedNames()) != 1 {
		t.Fatalf("after Esc: running %v selected %v", d.u.sizes.Running(filepath.Join(root, "slow")), l.SelectedNames())
	}
	if c := sizeCell("slow"); c.Text != "" {
		t.Fatalf("cancelled cell %q", c.Text)
	}
	d.key(key.NameEscape, 0)
	if len(l.SelectedNames()) != 0 {
		t.Fatal("second Esc kept the selection")
	}

	// F5 drops the sizes.
	d.key(key.NameF5, 0)
	d.settle()
	if c := sizeCell("big"); c.Text != "" {
		t.Fatalf("after F5 %q", c.Text)
	}
}

// clickMenuItem clicks the item labelled label of the open menu.
func clickMenuItem(d *uiDriver, label string) {
	d.t.Helper()
	d.frame()
	m := &d.u.menu
	for k, it := range m.Menu(0).Items {
		if it.Label == label {
			d.clickMods(widget.Center(m.ItemRect(0, k)), 0, false)
			return
		}
	}
	d.t.Fatalf("no item %q", label)
}

// learnDrive waits until the type of the lister's drive is known.
func (d *uiDriver) learnDrive() {
	d.t.Helper()
	s, dir := d.u.sizes, d.u.lister().Path
	d.waitFor("drive type", func() bool { return s.AutoAllowed(dir) || s.AutoRefused(dir) })
}

// A drive that does not answer holds up neither the folder menu nor Set
// FOLDERSIZES; the switch works and the item is greyed out once the drive
// turns out to be a network drive.
func TestFolderSizesDriveInBackground(t *testing.T) {
	d := newFileDriver(t, "a")
	d.useSizes(local.FS{})
	g := newGate(t)
	d.u.sizes.DriveType = func(string) platform.DriveType {
		g.wait()
		return platform.DriveNetwork
	}
	l := d.u.lister()
	item := func() (it widget.MenuItem) {
		var b menuBuilder
		d.u.folderMenu(&b, d.u.pane(0))
		for _, m := range b.items {
			if strings.HasPrefix(m.Label, "Folder sizes") {
				it = m
			}
		}
		return it
	}
	returnsWhile(t, "folder sizes", g, func() {
		d.frame()
		if it := item(); it.Label != "Folder sizes" || it.Disabled {
			t.Errorf("item before the answer %+v", it)
		}
		d.runBar("Set FOLDERSIZES=on")
		d.frame()
	})
	if !l.FolderSizes || l.FolderSizesActive() {
		t.Fatalf("on %v, active %v", l.FolderSizes, l.FolderSizesActive())
	}
	g.open()
	d.learnDrive()
	if it := item(); it.Label != "Folder sizes (local drives only)" || !it.Disabled {
		t.Fatalf("item after the answer %+v", it)
	}
	if l.FolderSizesActive() {
		t.Fatal("active on a network drive")
	}
}

// The "Folder sizes" switch computes the folders of the tab by itself;
// on a network drive it is greyed out.
func TestFolderSizesAutoUI(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{"a", "b"} {
		os.MkdirAll(filepath.Join(root, p), 0o755)
		os.WriteFile(filepath.Join(root, p, "x"), make([]byte, 1024), 0o644)
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	d.useSizes(local.FS{})
	drive := platform.DriveFixed
	d.u.sizes.DriveType = func(string) platform.DriveType { return drive }
	l := d.u.lister()

	folderItem := func() widget.MenuItem {
		var b menuBuilder
		d.u.folderMenu(&b, d.u.pane(0))
		for _, it := range b.items {
			if strings.HasPrefix(it.Label, "Folder sizes") {
				return it
			}
		}
		t.Fatal("no folder sizes item")
		return widget.MenuItem{}
	}
	if it := folderItem(); it.Checked || it.Disabled {
		t.Fatalf("item before %+v", it)
	}
	var b menuBuilder
	d.u.folderMenu(&b, d.u.pane(0))
	d.u.openMenu(&b, image.Pt(50, 50))
	clickMenuItem(d, "Folder sizes")
	if !l.FolderSizes || !folderItem().Checked {
		t.Fatal("not switched on")
	}
	for _, n := range []string{"a", "b"} {
		d.waitFor(n+" computed", func() bool { ds, ok := l.DirSize(l.IndexOf(n)); return ok && ds.Done })
	}
	if l.Bytes != 2048 {
		t.Fatalf("total %d", l.Bytes)
	}

	// A new tab takes the switch.
	if nl := d.u.duplicateTab(0, d.u.ws.Panes[0].Current); !nl.FolderSizes {
		t.Fatal("duplicate without folder sizes")
	}

	// The tab menu switches it too, also for a tab in the background.
	d.u.tabMenu(0, d.u.ws.Panes[0].Index(l), image.Pt(50, 50))
	clickMenuItem(d, "Folder sizes")
	if l.FolderSizes || !d.u.lister().FolderSizes {
		t.Fatalf("tab menu: background %v current %v", l.FolderSizes, d.u.lister().FolderSizes)
	}

	// Elsewhere than on a local drive the item is greyed out.
	drive = platform.DriveNetwork
	d.useSizes(local.FS{}) // forgets the drive types
	d.u.sizes.DriveType = func(string) platform.DriveType { return drive }
	d.learnDrive()
	if it := folderItem(); it.Label != "Folder sizes (local drives only)" || !it.Disabled || !it.Checked {
		t.Fatalf("network item %+v", it)
	}
}

// A drive letter that means another drive now: "Folder sizes" follows once
// Windows tells of the change.
func TestFolderSizesDrivesChanged(t *testing.T) {
	d := newFileDriver(t, "a")
	d.useSizes(local.FS{})
	var network atomic.Bool
	d.u.sizes.DriveType = func(string) platform.DriveType {
		if network.Load() {
			return platform.DriveNetwork
		}
		return platform.DriveFixed
	}
	s, dir := d.u.sizes, d.u.lister().Path
	d.waitFor("local drive", func() bool { return s.AutoAllowed(dir) })
	network.Store(true)
	d.u.drivesChanged()
	d.waitFor("network drive", func() bool { return s.AutoRefused(dir) })
	network.Store(false)
	d.u.drivesChanged()
	d.waitFor("local drive again", func() bool { return s.AutoAllowed(dir) })
}
