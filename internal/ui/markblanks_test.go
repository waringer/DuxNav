package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Names in the list have their blanks at the edges marked unless
// lister.markBlanks is off; the text of the cell stays the name, other
// columns and drives have no marks.
func TestMarkBlanksSetting(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`, " a.txt")
	u := d.u
	l := u.lister()
	cs := d.tv().list.Columns
	i := l.IndexOf(" a.txt")
	if i < 0 {
		t.Fatal("no entry")
	}
	name := columnIndex(cs, idName)
	marked := func() bool { return u.cell(l, cs, i, name).MarkBlanks }
	if c := u.cell(l, cs, i, name); !c.MarkBlanks || c.Text != " a.txt" {
		t.Errorf("default: %+v", c)
	}
	if u.cell(l, cs, i, columnIndex(cs, idSize)).MarkBlanks {
		t.Error("the size is marked")
	}
	d.runOK("Settings lister.markBlanks=toggle")
	if marked() {
		t.Error("marked after toggle")
	}
	u.settingsSaver.wait()
	var doc struct {
		Lister map[string]any `json:"lister"`
	}
	if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &doc) != nil || doc.Lister["markBlanks"] != false {
		t.Errorf("saved %v: %v", err, doc.Lister)
	}
	d.runOK("Settings lister.markBlanks=on")
	if !marked() {
		t.Error("not marked after on")
	}
	d.runOK("Go THISPC")
	d.settle()
	if l = u.lister(); l.Path != app.ThisPC || l.Len() > 0 && u.cell(l, cs, 0, name).MarkBlanks {
		t.Error("not in This PC, or a drive is marked")
	}
}

// Names of files in the list have their blanks before the extension marked
// unless lister.markExtBlanks is off, whatever markBlanks is; folders have
// no extension.
func TestMarkExtBlanksSetting(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`, "a .txt")
	u := d.u
	l := u.lister()
	cs := d.tv().list.Columns
	name := columnIndex(cs, idName)
	cell := func(s string) dwidget.Cell {
		t.Helper()
		i := l.IndexOf(s)
		if i < 0 {
			t.Fatalf("no entry %q", s)
		}
		return u.cell(l, cs, i, name)
	}
	if c := cell("a .txt"); !c.MarkExt || !c.MarkBlanks || c.Text != "a .txt" {
		t.Errorf("default: %+v", c)
	}
	if u.nameCell(&vfs.Entry{Name: "dir .x", Attr: vfs.AttrDir}, u.th.Fg).MarkExt {
		t.Error("a folder is marked")
	}
	d.runOK("Settings lister.markBlanks=off")
	if c := cell("a .txt"); !c.MarkExt || c.MarkBlanks {
		t.Errorf("markBlanks off: %+v", c)
	}
	d.runOK("Settings lister.markBlanks=on")
	d.runOK("Settings lister.markExtBlanks=toggle")
	if c := cell("a .txt"); c.MarkExt || !c.MarkBlanks {
		t.Errorf("markExtBlanks off: %+v", c)
	}
	if s, _ := savedSettings(t, u, file)["lister"].(map[string]any); s["markExtBlanks"] != false {
		t.Errorf("saved %v", s)
	}
}

// The folder tree marks the names of folders, not groups and drives, and
// follows lister.markBlanks.
func TestMarkBlanksTree(t *testing.T) {
	d, root := newTreeDriver(t, " sub")
	u := d.u
	u.favorites.Add(filepath.Join(root, " sub"))
	d.settle()
	check := func(on bool) {
		t.Helper()
		seen := map[app.NodeKind]bool{}
		rows := u.treeRows()
		for i := range rows.N {
			k := u.tree.model.Node(i).Kind
			seen[k] = true
			if want := on && k != app.NodeGroup && k != app.NodeDrive; rows.Row(i).MarkBlanks != want {
				t.Errorf("setting %v, node %q of kind %d: marked %v", on, rows.Row(i).Label, k, !want)
			}
		}
		if !seen[app.NodeGroup] || !seen[app.NodeFavorite] || !seen[app.NodeDrive] || !seen[app.NodeDir] {
			t.Errorf("kinds %v", seen)
		}
	}
	check(true)
	off := false
	u.settings.Lister.MarkBlanks = &off
	check(false)
}

// The text fields of the rename panel that take a part of a name mark its
// blanks, numbers do not; they follow lister.markBlanks.
func TestMarkBlanksRenameFields(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	r := &d.u.renamePanel
	for kind, want := range map[renameStepKind][]bool{
		stepPattern: {true},
		stepReplace: {true, true},
		stepNumber:  {false, false, false, true, false},
		stepRemove:  {false, false},
		stepInsert:  {true, false},
		stepTrim:    {true},
	} {
		for _, on := range []bool{true, false} {
			d.u.settings.Lister.MarkBlanks = &on
			r.steps, r.sel = []renameStep{newRenameStep(kind)}, 0
			d.frame()
			for j, w := range want {
				if got := r.fields[j].MarkBlanks; got != (w && on) {
					t.Errorf("setting %v, %s, field %d: marked %v", on, stepForms[kind].label, j, got)
				}
			}
		}
	}
}

// The new folders dialog marks blanks as lister.markBlanks says, a dialog
// after it for another text does not.
func TestMarkBlanksNewFolders(t *testing.T) {
	d, _ := openNewFolders(t, false)
	if !d.u.dlg.MarkBlanks {
		t.Error("not marked")
	}
	d.u.dlg.Close()
	d.u.ask(dwidget.Dialog{Title: "Other", Buttons: []string{"OK"}}, 0, nil)
	if d.u.dlg.MarkBlanks {
		t.Error("the next dialog is marked")
	}
	d.u.dlg.Close()
	off := false
	d.u.settings.Lister.MarkBlanks = &off
	d.u.newFoldersDialog(d.u.lister())
	if !d.u.dlg.IsOpen() || d.u.dlg.MarkBlanks {
		t.Error("marked with the setting off")
	}
}

// The preview of the rename panel marks the blanks before the extension of
// files, not of folders, and follows lister.markExtBlanks alone.
func TestMarkExtBlanksRenamePreview(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	d.setPattern("{name} {ext}")
	r := &d.u.renamePanel
	d.waitFor("preview", func() bool { return r.previewed() && len(r.rows) == 1 })
	set := func(edges, ext bool) {
		d.u.settings.Lister.MarkBlanks, d.u.settings.Lister.MarkExtBlanks = &edges, &ext
	}
	marks := func(col int) [2]bool {
		c := d.u.renameCell(0, col)
		return [2]bool{c.MarkBlanks, c.MarkExt}
	}
	if c := d.u.renameCell(0, renameColNew); c.Text != "a .txt" || !c.MarkExt {
		t.Errorf("new name: %+v", c)
	}
	for _, want := range [][2]bool{{true, true}, {true, false}, {false, true}, {false, false}} {
		set(want[0], want[1])
		if o, n, s := marks(renameColOld), marks(renameColNew), marks(renameColStatus); o != want || n != want || s != [2]bool{} {
			t.Errorf("settings %v: old %v, new %v, status %v", want, o, n, s)
		}
	}
	set(true, true)
	r.items[0].Dir = true
	if got := marks(renameColNew); got != [2]bool{true, false} {
		t.Errorf("folder: %v", got)
	}
}

// The preview of the rename panel marks the old and the new names, not the
// status, and follows lister.markBlanks.
func TestMarkBlanksRenamePreview(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	d.setPattern(" {name}{ext}")
	r := &d.u.renamePanel
	d.waitFor("preview", func() bool { return r.previewed() && len(r.rows) == 1 })
	if c := d.u.renameCell(0, renameColNew); c.Text != " a.txt" || !c.MarkBlanks {
		t.Errorf("new name: %+v", c)
	}
	if !d.u.renameCell(0, renameColOld).MarkBlanks || d.u.renameCell(0, renameColStatus).MarkBlanks {
		t.Error("the old name is not marked, or the status is")
	}
	off := false
	d.u.settings.Lister.MarkBlanks = &off
	if d.u.renameCell(0, renameColNew).MarkBlanks {
		t.Error("marked with the setting off")
	}
}

// The columns Folder and Original location, the quick filter and the pattern
// bar mark blanks as lister.markBlanks says.
func TestMarkBlanksFolderAndFilter(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	u := d.u
	d.runOK("Search *.txt")
	d.settle()
	l, tv := u.lister(), d.tv()
	cs := append(tv.list.Columns[:len(tv.list.Columns):len(tv.list.Columns)], dwidget.Column{ID: idOrigin})
	tv.filter.Show("x ")
	tv.pattern.Show("* ")
	d.frame()
	for _, on := range []bool{true, false} {
		u.settings.Lister.MarkBlanks = &on
		d.frame()
		for _, id := range []string{idFolder, idOrigin} {
			if got := u.cell(l, cs, 0, columnIndex(cs, id)).MarkBlanks; got != on {
				t.Errorf("column %s: %v, want %v", id, got, on)
			}
		}
		if tv.filter.MarkBlanks != on || tv.pattern.MarkBlanks != on {
			t.Errorf("filter %v, pattern %v, want %v", tv.filter.MarkBlanks, tv.pattern.MarkBlanks, on)
		}
	}
}
