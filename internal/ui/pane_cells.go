package ui

import (
	"fmt"
	"image/color"
	"strings"

	"gioui.org/op/paint"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// nameCell is the cell of the name of e in c, its blanks marked as the
// settings say; folders have no extension.
func (u *Window) nameCell(e *vfs.Entry, c color.NRGBA) widget.Cell {
	s := &u.settings.Lister
	return widget.Cell{Text: e.DisplayName(), Color: c, MarkBlanks: s.MarksBlanks(), MarkExt: !e.IsDir() && s.MarksExtBlanks()}
}

func (u *Window) cell(l *app.Lister, cs []widget.Column, i, j int) widget.Cell {
	th := u.th
	e := l.Entry(i)
	dim := th.FgDim
	id := cs[j].ID
	if l.Path == app.ThisPC {
		return driveCell(l, e, id, th.Fg, th.FgDir, dim)
	}
	if l.IsPlaceholder(i) { // a job has still to create it
		switch id {
		case idName:
			c := u.nameCell(e, dim)
			c.Italic = true
			return c
		case idSize:
			if !e.IsDir() {
				return widget.Cell{Text: app.FormatSize(e.Size), Color: dim}
			}
		case idType:
			return widget.Cell{Text: app.TypeName(e), Color: dim}
		case idExt:
			return widget.Cell{Text: app.Extension(e), Color: dim}
		case idAttr:
			return widget.Cell{Text: app.AttrString(e.Attr), Color: dim}
		}
		return widget.Cell{} // no times yet
	}
	fg, fgDir := th.Fg, th.FgDir
	if u.jobMarks.dimmed(l.Join(e.Name)) { // copied or moved right now
		fg, fgDir = dim, dim
	}
	switch id {
	case idName:
		c := fg
		if e.IsDir() {
			c = fgDir
		}
		if e.IsHidden() {
			c = dim
		}
		return u.nameCell(e, c)
	case idSize:
		switch {
		case !e.IsDir():
		case app.IsSearch(l.Path):
			return widget.Cell{} // found folders have no size (yet)
		case !app.IsVirtual(l.Path): // the bin knows folder sizes
			return dirSizeCell(l, i, fg, dim)
		}
		return widget.Cell{Text: app.FormatSize(e.Size), Color: fg}
	case idType:
		return widget.Cell{Text: app.TypeName(e), Color: dim}
	case idModified:
		return widget.Cell{Text: u.formatDate(e.ModTime), Color: dim}
	case idCreated:
		return widget.Cell{Text: u.formatDate(e.Created), Color: dim}
	case idExt:
		return widget.Cell{Text: app.Extension(e), Color: dim}
	case idAttr:
		return widget.Cell{Text: app.AttrString(e.Attr), Color: dim}
	case idLinks:
		return u.linksCell(l, i)
	case idOrigin, idFolder:
		return widget.Cell{Text: app.Origin(e), Color: dim, MarkBlanks: u.settings.Lister.MarksBlanks()}
	case idDeleted:
		if d := app.Deleted(e); d != 0 {
			return widget.Cell{Text: u.formatDate(d), Color: dim}
		}
	}
	return widget.Cell{}
}

// driveCell is the cell of column id for drive e in ThisPC; the sizes and
// the file system stay empty for drives that are not ready.
func driveCell(l *app.Lister, e *vfs.Entry, id string, fg, fgDir, dim color.NRGBA) widget.Cell {
	d, _ := l.Drive(e.Name)
	switch id {
	case idName:
		return widget.Cell{Text: d.DisplayName(), Color: fgDir}
	case idType:
		return widget.Cell{Text: i18n.T(d.TypeName()), Color: dim}
	case idFS:
		return widget.Cell{Text: app.DriveFS(e), Color: dim}
	}
	if e.Size <= 0 { // not ready
		return widget.Cell{}
	}
	free := app.DriveFree(e)
	switch id {
	case idTotal:
		return widget.Cell{Text: app.FormatSize(e.Size), Color: fg}
	case idFree:
		return widget.Cell{Text: app.FormatSize(free), Color: fg}
	case idUsed:
		used := e.Size - free
		return widget.Cell{Text: fmt.Sprintf("%s (%d %%)", app.FormatSize(used), used*100/e.Size), Color: dim}
	}
	return widget.Cell{}
}

// locationIcon returns the icon of a lister location (tabs, path bar).
func (u *Window) locationIcon(path string) widget.IconFunc {
	return func(px int) widget.Icon {
		if app.IsSearch(path) {
			op, ok := u.th.Icons.Icon(uiicons.LocationSearch, px, u.th.Fg)
			return widget.Icon{Op: op, Ok: ok}
		}
		if path == app.RecycleBin {
			op, ok := u.binIcon(px) // full or empty
			return widget.Icon{Op: op, Ok: ok}
		}
		k := icons.LocationKey(path)
		if path != "" {
			k = itemKey(path) // a disconnected drive
		}
		op, ok := u.icons.Icon(k, px)
		return widget.Icon{Op: op, Ok: ok}
	}
}

// rowIcon returns the icon of row i of l, or none while it loads.
func (u *Window) rowIcon(l *app.Lister, i, px int) widget.Icon {
	e := l.Entry(i)
	if l.Path == app.ThisPC {
		op, ok := u.icons.Icon(itemKey(e.Name), px) // drive root
		return widget.Icon{Op: op, Ok: ok}
	}
	full := l.Join(e.Name)
	var op paint.ImageOp
	ok, size, raise := false, 0, 0
	if u.thumbable(l, i, e) {
		op, ok = u.thumbView.icon(full, e, px)
		switch h := u.thumbView.height(full, e, px); {
		case ok && l.View == app.ViewPower:
			raise = (px - h) / 2 // from the bottom to the middle of the row
		case !ok && l.View != app.ViewPower:
			// Until the thumbnail is made: the file icon, as high as the
			// picture will be (the row may be lower than px).
			size = h
		}
	}
	if !ok {
		op, ok = u.icons.Icon(icons.KeyFor(full, e), px) // until the thumbnail is made
	}
	faded := e.IsHidden() || u.cut.has(full) || u.jobMarks.dimmed(full) || l.IsPlaceholder(i)
	ic := u.linkMark(u.jobBadge(widget.Icon{Op: op, Ok: ok, Faded: faded}, full, px), l, i, px)
	ic.Size, ic.Raise = size, raise
	return ic
}

// dirSizeCell shows the size of the folder in row i: dim while it is
// computed, with "≥" if parts could not be read, empty if unknown.
func dirSizeCell(l *app.Lister, i int, fg, dim color.NRGBA) widget.Cell {
	ds, ok := l.DirSize(i)
	if !ok {
		return widget.Cell{}
	}
	text := app.FormatSize(ds.Bytes)
	if ds.Incomplete {
		text = "≥ " + text
	}
	if !ds.Done {
		return widget.Cell{Text: text, Color: dim}
	}
	return widget.Cell{Text: text, Color: fg}
}

func (u *Window) status(l *app.Lister) widget.Status {
	th := u.th
	s := widget.Status{LeftColor: th.Fg}
	var parts []string
	add := func(text string) { parts = append(parts, text) }
	switch {
	case l.Path == app.ThisPC:
		add(i18n.N(l.Matching(), "%d drive", "%d drives", l.Matching()))
	case l.Unreachable != nil:
		add(i18n.T("not connected"))
	case l.Denied:
		add(i18n.T("access denied"))
	case l.Missing:
		add(i18n.T("not found"))
	default:
		sel := app.FormatSize(l.SelBytes)
		if l.SelDirsUnsized() > 0 {
			sel = "≥ " + sel // folders without a computed size
		}
		add(i18n.Tf("%d/%d folders", l.SelDirs, l.Dirs))
		add(i18n.Tf("%d/%d files", l.SelFiles, l.Files))
		add(sel + " / " + app.FormatSize(l.Bytes))
		if n := l.FilteredOut(); n > 0 && !l.Loading && !l.Sorting {
			add(i18n.Tf("%d filtered out", n))
		}
		if l.AsAdmin() {
			add(i18n.T("as admin"))
		}
		if l.WatchFailed {
			if k := shortcutIn(u.keys.list, "Go REFRESH"); k != "" { // keymap.json
				add(i18n.Tf("not watched (%s to refresh)", k))
			} else {
				add(i18n.T("not watched"))
			}
		}
	}
	switch {
	case app.IsSearch(l.LoadingPath()):
		add(i18n.Tf("searching… %d found", l.Dirs+l.Files))
	case l.Loading:
		add(i18n.Tf("loading… %d", l.Dirs+l.Files))
	case l.Stopped && app.IsSearch(l.Path):
		add(i18n.Tf("stopped, %d found", l.Dirs+l.Files))
	case app.IsSearch(l.Path):
		add(i18n.Tf("%d found", l.Dirs+l.Files))
	case l.Sorting:
		add(i18n.T("sorting…"))
	}
	s.Left = strings.Join(parts, "  ·  ")
	if l.Total > 0 {
		s.Right = i18n.Tf("%s free of %s", app.FormatSize(int64(l.Free)), app.FormatSize(int64(l.Total)))
		s.Used = 1 - float32(l.Free)/float32(l.Total)
		s.ShowMeter = true
	}
	return s
}
