package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// iconBrowseRows is the number of rows the mini browser shows.
const iconBrowseRows = 8

// iconBrowser is the mini browser of the icon panel: the folders and icon
// files of one folder. A file under the cursor is the source at once.
type iconBrowser struct {
	open     bool
	dir      string
	entries  []app.Folder // ".." first unless dir is This PC
	cursor   int
	loading  bool
	err      error
	gen      int // listing generation; older results are dropped
	list     *dwidget.ColumnList
	focused  bool
	focusReq bool
	drawn    bool            // the list was laid out in the last frame (it can take the focus)
	reveal   bool            // scroll the cursor into view after the next layout
	btn      dwidget.Button  // "...": opens and closes the browser
	rect     image.Rectangle // of the list in panel coordinates
}

func (b *iconBrowser) init() {
	b.list = dwidget.NewColumnList([]dwidget.Column{{Width: 200}}) // the title is the folder
	b.cursor = -1
}

// startDir is where the browser opens: the folder of the source file, else
// System32 (Windows) or the home folder.
func (u *Window) iconBrowseStart() string {
	if f := u.iconPanel.file; f != "" {
		return filepath.Dir(f)
	}
	if root := os.Getenv("SystemRoot"); root != "" {
		return filepath.Join(root, "System32")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return app.ThisPC
}

// toggleIconBrowser opens the browser (with the focus) or closes it.
func (u *Window) toggleIconBrowser() {
	b := &u.iconPanel.browse
	if b.open {
		b.open = false
		u.iconPanel.focusReq = true
		return
	}
	u.browseIcons(u.iconBrowseStart(), "", false)
}

// browseIcons lists dir in the browser and focuses it; the cursor goes to
// the entry named sel, else to the source file. With follow the path field
// shows dir.
func (u *Window) browseIcons(dir, sel string, follow bool) {
	p := &u.iconPanel
	b := &p.browse
	b.open, b.dir, b.loading, b.err = true, dir, true, nil
	b.entries, b.cursor = nil, -1
	b.focusReq = true
	if follow {
		p.showPath(iconFolderText(dir))
	}
	b.gen++
	gen := b.gen
	vis := u.lister().Visibility()
	go func() {
		fs, err := app.ListFolderFiles(context.Background(), local.FS{}, dir, vis, iconFileExts)
		u.post(func() {
			if gen != b.gen {
				return
			}
			b.loading, b.err = false, err
			if dir != app.ThisPC {
				fs = append([]app.Folder{{Name: "..", Path: app.Parent(dir)}}, fs...)
			}
			b.entries = fs
			b.cursor = slices.IndexFunc(fs, func(f app.Folder) bool {
				if sel != "" {
					return app.SamePath(f.Name, sel) || app.SamePath(f.Path, sel)
				}
				return f.File && app.SamePath(f.Path, p.file)
			})
			if b.cursor < 0 && len(fs) > 0 {
				b.cursor = 0
			}
			b.reveal = b.cursor >= 0
		})
	}()
}

// iconFolderText is dir as shown in the path field: with a trailing
// separator, empty for This PC.
func iconFolderText(dir string) string {
	if dir == app.ThisPC {
		return ""
	}
	if s := string(filepath.Separator); len(dir) > 0 && dir[len(dir)-1:] != s {
		return dir + s
	}
	return dir
}

// iconBrowseUp opens the parent folder with the cursor on the folder left.
func (u *Window) iconBrowseUp() {
	b := &u.iconPanel.browse
	if b.dir == app.ThisPC {
		return
	}
	u.browseIcons(app.Parent(b.dir), b.dir, true)
}

// setBrowseCursor moves the cursor to entry i; a file becomes the source.
func (u *Window) setBrowseCursor(i int) {
	p := &u.iconPanel
	b := &p.browse
	if len(b.entries) == 0 {
		return
	}
	b.cursor = min(max(i, 0), len(b.entries)-1)
	b.list.EnsureVisible(b.cursor)
	if f := b.entries[b.cursor]; f.File && !app.SamePath(f.Path, p.file) {
		u.setIconSource(f.Path)
	}
}

// activateBrowse opens folder entry i; on a file the grid gets the focus.
func (u *Window) activateBrowse(i int) {
	p := &u.iconPanel
	b := &p.browse
	if i < 0 || i >= len(b.entries) {
		return
	}
	f := b.entries[i]
	switch {
	case f.Name == ".." && i == 0:
		u.iconBrowseUp()
	case f.File:
		u.setBrowseCursor(i)
		p.focusReq = true
	default:
		u.browseIcons(f.Path, "", true)
	}
}

// iconBrowseEvents handles the browser's input; called every frame.
func (u *Window) iconBrowseEvents(gtx layout.Context) {
	p := &u.iconPanel
	b := &p.browse
	if b.btn.Clicked(gtx) {
		u.toggleIconBrowser()
	}
	n := len(b.entries)
	for _, ev := range b.list.Update(gtx, n) {
		switch ev.Kind {
		case dwidget.RowClicked:
			if ev.Index >= 0 && !ev.Secondary && !ev.Middle {
				u.setBrowseCursor(ev.Index)
			}
		case dwidget.RowActivated:
			u.activateBrowse(ev.Index)
		}
	}
	tag := b.list.Tag()
	k := func(name key.Name) event.Filter { return key.Filter{Focus: tag, Name: name} }
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: tag},
			k(key.NameUpArrow), k(key.NameDownArrow), k(key.NameHome), k(key.NameEnd),
			k(key.NamePageUp), k(key.NamePageDown), k(key.NameReturn), k(key.NameEnter),
			k(key.NameDeleteBackward), k(key.NameEscape))
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			b.focused = e.Focus
		case key.Event:
			if e.State != key.Press {
				continue
			}
			page := b.list.PageRows()
			switch e.Name {
			case key.NameUpArrow:
				u.setBrowseCursor(b.cursor - 1)
			case key.NameDownArrow:
				u.setBrowseCursor(b.cursor + 1)
			case key.NameHome:
				u.setBrowseCursor(0)
			case key.NameEnd:
				u.setBrowseCursor(n - 1)
			case key.NamePageUp:
				u.setBrowseCursor(b.cursor - page)
			case key.NamePageDown:
				u.setBrowseCursor(b.cursor + page)
			case key.NameReturn, key.NameEnter:
				u.activateBrowse(b.cursor)
			case key.NameDeleteBackward:
				u.iconBrowseUp()
			case key.NameEscape:
				u.iconPanelLeave(gtx) // the panel stays
			}
		}
	}
	if !b.open {
		b.drawn = false
	}
	if b.open && b.focusReq {
		// The router drops the focus of a tag that was not in the last frame.
		if b.drawn {
			b.focusReq = false
			gtx.Execute(key.FocusCmd{Tag: tag})
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// iconBrowseHeight is the height of the browser list: header and rows.
func (u *Window) iconBrowseHeight(gtx layout.Context) int {
	return gtx.Dp(u.th.RowHeight)*(iconBrowseRows+1) + gtx.Dp(4)
}

// layoutIconBrowse draws the browser into the exact constraints of gtx.
func (u *Window) layoutIconBrowse(gtx layout.Context) layout.Dimensions {
	p := &u.iconPanel
	b := &p.browse
	th := u.th
	size := gtx.Constraints.Max
	b.drawn = true
	title := filepath.Base(b.dir)
	if b.dir == app.ThisPC || title == "" || title == string(filepath.Separator) || title == "." {
		title = b.dir
	}
	b.list.Columns[0].Title = title
	if gtx.Metric.PxPerDp > 0 {
		b.list.Columns[0].Width = unit.Dp(float32(size.X-gtx.Dp(12)) / gtx.Metric.PxPerDp)
	}
	b.list.Layout(gtx, th, dwidget.Rows{
		N:       len(b.entries),
		Cursor:  b.cursor,
		Focused: b.focused,
		Selected: func(i int) bool {
			return b.entries[i].File && app.SamePath(b.entries[i].Path, p.file)
		},
		Cell: func(i, _ int) dwidget.Cell { return dwidget.Cell{Text: b.entries[i].Name, Color: th.Fg} },
		Icon: u.iconBrowseIcon,
	})
	if b.reveal {
		// Only now the list knows how many rows fit.
		b.reveal = false
		b.list.EnsureVisible(b.cursor)
		gtx.Execute(op.InvalidateCmd{})
	}
	theme.Frame(gtx, th.Border, size, gtx.Dp(1))
	msg := i18n.ErrText(b.err)
	if b.loading {
		msg = i18n.T("Loading…")
	}
	if msg != "" {
		pad := gtx.Dp(th.Pad)
		y := gtx.Dp(th.RowHeight)*(len(b.entries)+1) + gtx.Dp(4)
		mg := gtx
		mg.Constraints = layout.Exact(image.Pt(max(size.X-2*pad, 0), gtx.Dp(th.RowHeight)))
		st := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
		th.Text(mg, msg, text.Start, th.FgDim)
		st.Pop()
	}
	return layout.Dimensions{Size: size}
}

// iconBrowseIcon is the icon of browser entry i: up for "..", else the
// icon of the folder, drive or file.
func (u *Window) iconBrowseIcon(i, px int) dwidget.Icon {
	b := &u.iconPanel.browse
	f := b.entries[i]
	if f.Name == ".." && i == 0 {
		img, ok := u.th.Icons.Icon(uiicons.NavUp, px, u.th.Fg)
		return dwidget.Icon{Op: img, Ok: ok}
	}
	var k icons.Key
	switch {
	case b.dir == app.ThisPC:
		k = icons.ItemKey(f.Path, true)
	default:
		e := vfs.Entry{Name: f.Name, Attr: f.Attr, ModTime: f.Mod}
		k = icons.KeyFor(f.Path, &e)
	}
	img, ok := u.icons.Icon(k, px)
	return dwidget.Icon{Op: img, Ok: ok}
}
