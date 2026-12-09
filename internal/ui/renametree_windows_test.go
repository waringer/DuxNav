package ui

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/rename"
)

// makeTree creates the files paths (slash separated) below root, with
// their folders; a path ending in a slash is an empty folder. A name
// starting with "." is that of a hidden file without the dot.
func makeTree(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		dir, name := path.Split(p)
		hide := strings.HasPrefix(name, ".")
		full := filepath.Join(root, filepath.FromSlash(dir), strings.TrimPrefix(name, "."))
		if strings.HasSuffix(p, "/") {
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if hide {
			hidden(t, full)
		}
	}
}

func hidden(t *testing.T, path string) {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_HIDDEN); err != nil {
		t.Fatal(err)
	}
}

// treeFiles lists the files and folders below root, slash separated.
func treeFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		if err != nil || p == root {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if e.IsDir() {
			rel += "/"
		}
		out = append(out, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// recursiveDriver shows a folder with top.txt, keep.txt and the folder
// Fotos with a subfolder, a hidden file in it and an empty folder.
func recursiveDriver(t *testing.T) (*uiDriver, string) {
	d := newFileDriver(t, "top.txt", "keep.txt")
	d.useQueue(&fakeRecycle{})
	root := d.u.lister().Path
	makeTree(t, root, "Fotos/b.jpg", "Fotos/a.jpg", "Fotos/2024/d.jpg", "Fotos/2024/c.jpg",
		"Fotos/2024/.h.jpg", "Fotos/empty/")
	d.waitFor("listed", func() bool { return d.u.lister().IndexOf("Fotos") >= 0 })
	return d, root
}

// TestRenameRecursive: Rename PATTERN= RECURSIVE renames the selected
// files and the files in the selected folders and their subfolders, not
// the folders; each folder counts on its own; hidden files only if the
// lister shows them. Ctrl+Z takes all of it back.
func TestRenameRecursive(t *testing.T) {
	d, root := recursiveDriver(t)
	l := d.u.lister()
	l.SetShowHidden(false)
	before := treeFiles(t, root)
	base := filepath.Base(root)
	l.SelectNames(map[string]bool{"Fotos": true, "top.txt": true})
	d.runReported(`Rename PATTERN="{parent}_{counter:2}{ext}" RECURSIVE`)
	want := []string{
		"Fotos/", "Fotos/2024/", "Fotos/2024/h.jpg", "Fotos/2024/2024_01.jpg", "Fotos/2024/2024_02.jpg",
		"Fotos/Fotos_01.jpg", "Fotos/Fotos_02.jpg", "Fotos/empty/",
		base + "_01.txt", "keep.txt",
	}
	slices.Sort(want)
	d.waitFor("renamed", func() bool {
		return slices.Equal(treeFiles(t, root), want) && len(d.u.jobs.undo) == 1 && len(d.u.jobs.follow) == 0
	})
	if d.u.dlg.IsOpen() {
		t.Fatalf("dialog %q", d.u.dlg.Text)
	}
	d.settleFocus()
	d.key("Z", key.ModShortcut)
	d.waitFor("old names back", func() bool {
		return slices.Equal(treeFiles(t, root), before) && len(d.u.jobs.follow) == 0
	})

	// Shown hidden files are renamed too.
	l.SetShowHidden(true)
	d.settle()
	l.SelectNames(map[string]bool{"Fotos": true})
	d.runReported(`Rename PATTERN="{parent}_{counter:2}{ext}" RECURSIVE`)
	d.waitFor("renamed with the hidden file", func() bool {
		got := treeFiles(t, root)
		return slices.Contains(got, "Fotos/2024/2024_03.jpg") && !slices.Contains(got, "Fotos/2024/h.jpg") &&
			len(d.u.jobs.follow) == 0
	})
}

// TestRenameRecursiveRefused: a conflict in a subfolder, also with a hidden
// file the lister does not show, is a dialog naming the file by its path;
// nothing is renamed. RECURSIVE does not go alone.
func TestRenameRecursiveRefused(t *testing.T) {
	d, root := recursiveDriver(t)
	l := d.u.lister()
	l.SetShowHidden(false)
	makeTree(t, root, "Fotos/2024/.2024_02.jpg")
	before := treeFiles(t, root)
	l.SelectNames(map[string]bool{"Fotos": true})
	d.runReported(`Rename PATTERN="{parent}_{counter:2}{ext}" RECURSIVE`)
	d.waitFor("dialog", func() bool { return d.tq().IsOpen() })
	if want := filepath.Join("Fotos", "2024", "d.jpg") + " → 2024_02.jpg"; !strings.Contains(d.tq().Text, want) ||
		!strings.Contains(d.tq().Text, "1 name conflicts") {
		t.Fatalf("dialog %q, want %q", d.tq().Text, want)
	}
	if got := treeFiles(t, root); !slices.Equal(got, before) || len(d.u.queue().Snapshot()) != 0 {
		t.Fatalf("renamed: %q", got)
	}
	d.tq().Close()

	x := cmdTarget{p: d.u.pane(d.u.ws.Active)}
	if err := d.u.runCommandOn(d.gtx(), x, "Rename RECURSIVE", nil); err != errRenameRecursive {
		t.Errorf("Rename RECURSIVE: %v", err)
	}
}

// oldCells are the texts of the column "Old name" of the rename panel.
func oldCells(d *uiDriver) []string {
	r := &d.u.renamePanel
	var out []string
	for i := range r.items {
		out = append(out, r.cellOf(d.u.th, i, renameColOld).Text)
	}
	return out
}

// waitTree waits until the rename panel has read the subfolders and shows
// their preview.
func (d *uiDriver) waitTree(what string) {
	d.t.Helper()
	r := &d.u.renamePanel
	d.waitFor(what, func() bool { return !r.scanning && r.previewed() && r.rows != nil })
}

// clickSub clicks "Include subfolders" of the rename panel.
func (d *uiDriver) clickSub() {
	r := &d.u.renamePanel
	d.frame()
	at := r.origin.Add(r.subAt)
	d.click(f32.Pt(float32(at.X+6), float32(at.Y+6)))
	d.settleFocus()
}

// TestRenamePanelSubfolders: "Include subfolders" (Space or a click) reads
// the files in and below the selected folders; the preview shows them by
// their path, each folder counts on its own; off goes back to the
// selection. Rename renames in the tree, not the folders.
func TestRenamePanelSubfolders(t *testing.T) {
	d, root := recursiveDriver(t)
	r := &d.u.renamePanel
	l := d.u.lister()
	l.SetShowHidden(false)
	d.settle()
	l.SelectNames(map[string]bool{"Fotos": true, "top.txt": true})
	d.runLine("Rename PANEL")
	d.setPattern("{parent}_{counter:2}{ext}")
	flat := oldCells(d)
	if r.sub.Checked || len(flat) != 2 {
		t.Fatalf("checked %v, items %q", r.sub.Checked, flat)
	}
	// Tab order: … the preview, the switch, Rename.
	d.tabTo(r.list.Tag())
	d.key(key.NameTab, 0)
	d.settleFocus()
	if !d.focusedOn(r.sub.Tag()) {
		t.Fatal("Tab from the preview does not go to Include subfolders")
	}
	d.key(key.NameSpace, 0)
	d.waitTree("tree preview")
	j := filepath.Join
	if want := []string{"top.txt", j("Fotos", "a.jpg"), j("Fotos", "b.jpg"), j("Fotos", "2024", "c.jpg"), j("Fotos", "2024", "d.jpg")}; !slices.Equal(oldCells(d), want) {
		t.Fatalf("old names %q, want %q", oldCells(d), want)
	}
	base := filepath.Base(root)
	if want := []string{base + "_01.txt", "Fotos_01.jpg", "Fotos_02.jpg", "2024_01.jpg", "2024_02.jpg"}; !slices.Equal(newNames(r), want) {
		t.Fatalf("new names %q, want %q", newNames(r), want)
	}
	if !r.ready() {
		t.Fatal("Rename is off")
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	if !d.focusedOn(&r.btn.Clickable) {
		t.Fatal("Tab from Include subfolders does not go to Rename")
	}

	d.clickSub()
	d.waitFor("flat again", func() bool { return !r.sub.Checked && r.previewed() && slices.Equal(oldCells(d), flat) })
	d.clickSub()
	d.waitTree("tree again")
	d.u.runRenamePanel()
	want := []string{
		"Fotos/", "Fotos/2024/", "Fotos/2024/2024_01.jpg", "Fotos/2024/2024_02.jpg", "Fotos/2024/h.jpg",
		"Fotos/Fotos_01.jpg", "Fotos/Fotos_02.jpg", "Fotos/empty/", base + "_01.txt", "keep.txt",
	}
	slices.Sort(want)
	d.waitFor("renamed", func() bool {
		return slices.Equal(treeFiles(t, root), want) && len(d.u.jobs.follow) == 0
	})
	if r.show {
		t.Fatal("panel still shown")
	}
}

// TestRenamePanelSubfoldersOff: without folders among the targets the
// switch is grey and no Tab stop; neither Space nor a click checks it.
func TestRenamePanelSubfoldersOff(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt", "b.txt"}, []string{"a.txt", "b.txt"})
	r := &d.u.renamePanel
	d.setPattern("x{name}{ext}")
	if slices.Contains(d.u.renameFocusStops(), event.Tag(r.sub.Tag())) {
		t.Fatal("grey switch is a Tab stop")
	}
	d.clickSub()
	if r.sub.Checked || r.scanning || len(r.items) != 2 {
		t.Fatalf("grey switch clicked: checked %v, scanning %v", r.sub.Checked, r.scanning)
	}
	d.key(key.NameSpace, 0) // the click gave it the focus
	d.settleFocus()
	if r.sub.Checked || r.scanning || len(r.items) != 2 {
		t.Fatalf("grey switch, Space: checked %v, scanning %v", r.sub.Checked, r.scanning)
	}
	d.u.closeRenamePanel()
	d.settle()
	d.runLine("Rename PANEL RECURSIVE")
	if r.sub.Checked || r.scanning {
		t.Fatal("PANEL RECURSIVE checked the switch without folders")
	}
}

// TestRenamePanelSubfoldersState: while the subfolders are read, the
// status counts the files and Rename is off; a result of an older reading
// or one after switching off is dropped; closing the panel cancels the
// reading; folders that could not be read are noted, not blocking.
func TestRenamePanelSubfoldersState(t *testing.T) {
	d, _ := recursiveDriver(t)
	r := &d.u.renamePanel
	d.u.lister().SelectNames(map[string]bool{"Fotos": true})
	d.runLine(`Rename PANEL RECURSIVE PATTERN="x{counter}{ext}"`)
	if !r.sub.Checked {
		t.Fatal("PANEL RECURSIVE did not check Include subfolders")
	}
	d.waitTree("tree")
	n := len(r.items)

	// A reading in progress.
	r.scanning, r.scanned = true, 5
	if line, bad := r.status(); line != "Reading subfolders… 5 files" || bad || r.ready() {
		t.Fatalf("status %q %v, ready %v", line, bad, r.ready())
	}
	r.scanning = false

	// Late results are dropped.
	gen := r.scanGen
	fake := app.RenameTreeResult{Items: []rename.Item{{Name: "late.txt"}}, Existing: map[string][]string{}}
	d.u.showRenameTree(gen, fake) // not scanning
	d.u.showRenameTree(gen-1, fake)
	if len(r.items) != n {
		t.Fatalf("late result shown: %d items", len(r.items))
	}
	d.u.setRenameSub(true)
	gen = r.scanGen
	r.sub.Checked = false
	d.u.setRenameSub(false) // switched off while reading
	d.u.showRenameTree(gen, fake)
	if r.scanning || len(r.items) != 1 || r.items[0].Name != "Fotos" {
		t.Fatalf("after switching off: scanning %v, items %+v", r.scanning, r.items)
	}

	// Folders left out.
	r.sub.Checked = true
	d.u.setRenameSub(true)
	gen = r.scanGen
	d.u.showRenameTree(gen, app.RenameTreeResult{Items: []rename.Item{{Name: "a.jpg", Folder: "Fotos"}},
		Existing: map[string][]string{"Fotos": {"a.jpg"}}, Unreadable: []string{"Fotos\\x", "Fotos\\y"}})
	d.waitFor("preview", func() bool { return r.previewed() && r.rows != nil })
	if got := r.leftOut(); got != "2 folders could not be read and are left out" || !r.ready() {
		t.Fatalf("left out %q, ready %v", got, r.ready())
	}

	// Closing cancels.
	d.u.setRenameSub(true)
	stop := r.scanStop
	if stop == nil || !r.scanning {
		t.Fatal("not reading")
	}
	d.u.closeRenamePanel()
	if r.scanning || r.scanStop != nil {
		t.Fatal("closing did not stop the reading")
	}
}

// TestRenamePanelSubfoldersReturns: a rename of the panel with subfolders
// that is rolled back brings the panel back with the switch checked and
// the tree read again.
func TestRenamePanelSubfoldersReturns(t *testing.T) {
	d, root := recursiveDriver(t)
	r := &d.u.renamePanel
	d.u.lister().SelectNames(map[string]bool{"Fotos": true})
	d.runLine(`Rename PANEL RECURSIVE PATTERN="x_{name}{ext}"`)
	d.waitTree("tree")
	// d.jpg is gone since the preview: its rename fails after the others.
	if err := os.Remove(filepath.Join(root, "Fotos", "2024", "d.jpg")); err != nil {
		t.Fatal(err)
	}
	d.u.runRenamePanel()
	d.waitFor("question", func() bool { return d.tq().IsOpen() && d.tq().Title == "Cannot rename" })
	d.key(key.NameEscape, 0) // Roll back
	d.waitFor("panel back", func() bool { return r.show && len(d.u.jobs.follow) == 0 })
	if !r.sub.Checked {
		t.Fatal("Include subfolders not checked again")
	}
	d.waitTree("tree again")
	if !slices.Contains(oldCells(d), filepath.Join("Fotos", "2024", "c.jpg")) || !exists(filepath.Join(root, "Fotos", "a.jpg")) {
		t.Fatalf("items %q", oldCells(d))
	}
}

// TestRenameRecursiveFlat: without selected folders RECURSIVE renames like
// without it; a selected folder without files is a dialog.
func TestRenameRecursiveFlat(t *testing.T) {
	d, root := recursiveDriver(t)
	l := d.u.lister()
	l.SelectNames(map[string]bool{"top.txt": true})
	d.runReported(`Rename PATTERN="new{ext}" RECURSIVE`)
	d.waitFor("renamed", func() bool { return exists(l.Join("new.txt")) && len(d.u.jobs.follow) == 0 })

	makeTree(t, root, "empty/")
	d.waitFor("listed", func() bool { return l.IndexOf("empty") >= 0 })
	l.ClearSelection()
	l.SelectNames(map[string]bool{"empty": true})
	d.runReported(`Rename PATTERN="new{ext}" RECURSIVE`)
	d.waitFor("dialog", func() bool { return d.tq().IsOpen() })
	if !strings.Contains(d.tq().Text, "no files in the selected folders") || !exists(l.Join("empty")) {
		t.Fatalf("dialog %q", d.tq().Text)
	}
}

// TestRenamePresetRecursive: Rename PRESET= RECURSIVE renames in the tree
// by the steps of the preset.
func TestRenamePresetRecursive(t *testing.T) {
	data := renamePresetsWith(t, renamePresetOf("Upper", obj{"type": "case", "name": "upper", "ext": "keep"},
		obj{"type": "number", "digits": 2, "separator": "-"}))
	d := renamePresetsDriver(t, data, "top.txt")
	l := d.u.lister()
	makeTree(t, l.Path, "Fotos/a.jpg", "Fotos/sub/b.jpg", "Fotos/sub/c.jpg")
	d.waitFor("listed", func() bool { return l.IndexOf("Fotos") >= 0 })
	l.SelectNames(map[string]bool{"Fotos": true})
	d.runReported("Rename PRESET=upper RECURSIVE")
	want := []string{"Fotos/", "Fotos/01-A.jpg", "Fotos/sub/", "Fotos/sub/01-B.jpg", "Fotos/sub/02-C.jpg", "top.txt"}
	d.waitFor("renamed", func() bool {
		return slices.Equal(treeFiles(t, l.Path), want) && len(d.u.jobs.follow) == 0
	})
}
