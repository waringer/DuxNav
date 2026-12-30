package ui

import (
	"image"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/f32"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// fileDrop is a file or folder dragged (OLE) over the toolbars or the
// table of the panel "Toolbars", to become a new button there.
type fileDrop struct {
	on            bool
	panel         bool     // over the table of the panel, else a toolbar
	toBar, toSlot int      // the toolbar (view index) and the gap there
	slot          toolSlot // the place in the panel
	to            toolRow  // where the button goes: in toolbarsState, in the document of the menu page if panel
	err           error    // why it cannot go there (panel)
}

// fileDropProbe stands for the new button while the drag is on: what it
// is becomes known only on the drop.
//
//i18n:skip never shown
var fileDropProbe = toolButton{Text: "x", Tip: "x", Icon: iconShell + "x", Command: cmdLines{"Open PATH=x"}}

// toolRowsRect returns the rows of the table of the menu page shown in the
// window, if there is one that takes dropped files (not Favorites).
func (u *Window) toolRowsRect() (image.Rectangle, bool) {
	p := u.menuPage
	if p == nil || !p.show || !p.drawn || p.tableSize.X <= 0 || p == &u.favPanel {
		return image.Rectangle{}, false
	}
	top := p.origin.Add(image.Pt(p.tableX, p.tableY))
	r := image.Rectangle{Min: top.Add(image.Pt(0, p.tableHeader)), Max: top.Add(p.tableSize)}
	return r, !r.Empty()
}

// fileDropAt returns where a file dragged to pt (window) goes; active
// false: there is no drag. A toolbar takes it with Alt held only.
func (u *Window) fileDropAt(pt image.Point, active, alt bool) fileDrop {
	if !active {
		return fileDrop{}
	}
	return u.buttonDropAt(pt, fileDropProbe, alt)
}

// buttonDropAt returns where button b dragged to pt (window) goes: into
// the table of the panel "Toolbars" or, if bars, onto a toolbar.
func (u *Window) buttonDropAt(pt image.Point, b toolButton, bars bool) fileDrop {
	if u.toolAddBlocked() != nil {
		return fileDrop{}
	}
	st := &u.toolbarsState
	if r, ok := u.toolRowsRect(); ok && pt.In(r) {
		p := u.menuPage
		if p.doc.locked() != nil {
			return fileDrop{}
		}
		pos := f32.Pt(float32(pt.X-r.Min.X), float32(pt.Y-r.Min.Y))
		sl, err := u.toolSlotAt(p, false, pos, func(to toolRow) error {
			_, err := p.doc.addAt(b, to, false)
			return err
		})
		return fileDrop{on: true, panel: true, slot: sl, to: sl.to, err: err}
	}
	if !bars || st.readErr != nil {
		return fileDrop{}
	}
	for j, r := range u.barRects {
		if j >= len(u.toolbars) || !pt.In(r) {
			continue
		}
		slot := u.toolbars[j].bar.InsertAt(pt.X - r.Min.X)
		to, ok := st.viewPlace(j, slot)
		if !ok {
			return fileDrop{}
		}
		return fileDrop{on: true, toBar: j, toSlot: slot, to: to}
	}
	return fileDrop{}
}

// toolbarDropZones adds the toolbars and the table of the menu page to the
// drop zones: a single file or folder dropped there becomes a button or
// an entry. A toolbar takes it with Alt held only, the page (opened for
// it) always.
func (u *Window) toolbarDropZones(m *dropMap) {
	if u.toolAddBlocked() != nil {
		return
	}
	add := func(r image.Rectangle, label, altHint string) {
		m.zones = append(m.zones, dropZone{r: r, accept: u.dropToolbarFile, label: label, single: true, altHint: altHint})
	}
	if u.toolbarsState.readErr == nil {
		for j, r := range u.barRects {
			if j < len(u.toolbars) {
				add(r, i18n.T("Add button"), i18n.T("Hold Alt to add a button"))
			}
		}
	}
	if r, ok := u.toolRowsRect(); ok && u.menuPage.doc.locked() == nil {
		add(r, i18n.T(u.dropTexts(true).add), "")
	}
}

// dropTexts are the texts for a file dropped on the table of the menu page
// or a toolbar.
type dropTexts struct {
	title  i18n.Msg // of the dialogs
	add    i18n.Msg
	none   i18n.Msg // the file cannot be read
	refuse i18n.Msg // it cannot go there
}

// dropsEntry reports whether a file dropped on the table of the menu page
// (panel) or a toolbar becomes an entry of the context menu, else a button.
func (u *Window) dropsEntry(panel bool) bool { return panel && u.menuPage == &u.ctxPanel }

func (u *Window) dropTexts(panel bool) dropTexts {
	if u.dropsEntry(panel) {
		return dropTexts{"Context menu", "Add entry", "No entry for %s:\n%v", "The entry cannot go there:\n%v"}
	}
	return dropTexts{"Toolbars", "Add button", "No button for %s:\n%v", "The button cannot go there:\n%v"}
}

// dropToolbarFile makes a button or entry of the file or folder paths[0]
// dropped at pt: Go for a folder, Open for a file; in the context menu
// Run with the entries it is opened for for a program.
func (u *Window) dropToolbarFile(paths []string, pt image.Point) {
	fd := u.fileDropAt(pt, true, true) // the zone checked Alt
	if !fd.on || fd.err != nil || len(paths) != 1 {
		return
	}
	path := paths[0]
	texts, prog := u.dropTexts(fd.panel), u.dropsEntry(fd.panel)
	go func() {
		fi, err := winpath.Stat(path)
		u.post(func() {
			if err != nil {
				u.showError(i18n.T(texts.title), i18n.Tf(texts.none, path, err))
				return
			}
			if u.toolAddBlocked() != nil {
				return
			}
			if err := u.addToolButtonAt(fileButton(path, fi.IsDir(), prog), fd.to, fd.panel); err != nil {
				u.showError(i18n.T(texts.title), i18n.Tf(texts.refuse, err))
			}
		})
	}()
}

// addToolButtonAt adds button b at to (as addAt takes it): into the
// document of the menu page shown if panel, else onto a toolbar. The
// document and its file follow, the cursor of the panel goes to it.
func (u *Window) addToolButtonAt(b toolButton, to toolRow, panel bool) error {
	if panel {
		p := u.menuPage
		if p == nil {
			return nil // the page closed meanwhile
		}
		at, err := p.doc.addAt(b, to, true)
		if err != nil {
			return err
		}
		u.menuChanged(p)
		p.cursorTo(at)
		return nil
	}
	at, err := u.toolbarsState.addAt(b, to, true)
	if err != nil {
		return err
	}
	u.toolStructChanged()
	if u.toolPanel.show {
		u.toolPanel.cursorTo(at)
	}
	return nil
}

// fileButton returns the button for path: named after it (a file without
// its extension), with its shell icon and the path as its tip. With prog
// a program (by its extension) runs with the entries the menu is opened
// for.
func fileButton(path string, dir, prog bool) toolButton {
	name, line := folderName(path), "Go PATH="+command.Quote(path)
	if !dir {
		name = filepath.Base(path)
		if n := strings.TrimSuffix(name, filepath.Ext(name)); n != "" {
			name = n
		}
		line = "Open PATH=" + command.Quote(path)
		if prog && app.IsProgram(path) {
			line = "Run PATH=" + command.Quote(path) + " {selpaths}"
		}
	}
	return toolButton{Text: name, Icon: iconShell + path, Tip: path, Command: cmdLines{line}}
}

// addAt adds button b at to (as moveTo takes it) by the rules of moveTo;
// with apply false it only reports whether it can. It returns the new
// place.
func (s *toolbarsState) addAt(b toolButton, to toolRow, apply bool) (toolRow, error) {
	if s.readErr != nil {
		return to, errToolUnreadable
	}
	if err := checkToolButton(b); err != nil {
		return to, err
	}
	n := len(s.bars)
	if to.bar < 0 || to.bar >= n {
		return to, errToolOutside
	}
	// From a toolbar of its own behind the others: no place moves.
	tmp := toolbarsState{bars: append(slices.Clone(s.bars), toolbarState{buttons: []buttonState{{def: b, decoded: true}}})}
	at, err := tmp.moveTo(toolRow{bar: n, button: 0}, to, true)
	if err != nil {
		return to, err
	}
	if apply {
		s.bars = tmp.bars[:n:n]
	}
	return at, nil
}
