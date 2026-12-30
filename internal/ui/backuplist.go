package ui

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/backup"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The list of the backups on the page Backup of the panel "Settings": those
// in the folder of backup.dir, the newest first, with a button that restores
// the one of the cursor (Backup RESTORE, which asks first).

// The texts of the list.
const (
	backupListLabel  i18n.Msg = "Restore a backup"
	backupListHelp   i18n.Msg = "Puts back the settings of a backup in the folder above; DuxNav asks first and restarts."
	backupListButton i18n.Msg = "Restore…"
)

// backupListItem stands for the list among the formItems, below the buttons
// of setActions.
const backupListItem = -1 - treeListCount - linkPages - setActionCount

// listBackups reads a folder; a variable for the tests.
var listBackups = backup.List

// backupList is the list and its button.
type backupList struct {
	list           *dwidget.ColumnList
	cursor         int // -1 without backups
	focused        bool
	restore        dwidget.Button
	restoreFocused bool
	// back: the list takes the focus once the question about a restore, or
	// its error, is closed.
	back bool

	// What was read: known is whether anything was, of the folder of
	// setting (backup.dir).
	items   []backup.Entry
	setting string
	known   bool
	err     error

	shown bool // the form showed the list in the last frame
	// reads are the folders being read, by their setting: at most one read
	// each, however long the folder takes to answer.
	reads map[string]*backupRead
}

// backupRead is a read of a folder that has not answered yet.
type backupRead struct {
	again bool // asked for meanwhile: read once more
	slow  bool // no answer within laterLimit
}

// init makes the list on first use.
func (b *backupList) init() {
	if b.list != nil {
		return
	}
	b.list = dwidget.NewColumnList([]dwidget.Column{
		{Width: 170, MinWidth: 80},
		{Width: 180, MinWidth: 60},
		{Width: 90, MinWidth: 50, Align: text.End},
	})
	b.setTitles()
	b.list.FixedCols = 3
	b.list.SlowWindow = -1 // no renaming
	b.cursor = -1
}

// setTitles gives the columns their titles in the language of the interface.
func (b *backupList) setTitles() {
	if b.list == nil {
		return // not made yet
	}
	for i, m := range [...]i18n.Msg{"backup\x04Made", "backup\x04Note", "Size"} {
		b.list.Columns[i].Title = i18n.T(m)
	}
}

// tags are the focus stops: the list and its button, none without backups.
func (b *backupList) tags() []event.Tag {
	if len(b.items) == 0 {
		return nil
	}
	b.init()
	return []event.Tag{b.list.Tag(), &b.restore.Clickable}
}

// focusedTag returns which of tags has the focus, -1 if none.
func (b *backupList) focusedTag() int {
	switch {
	case len(b.items) == 0:
	case b.focused:
		return 0
	case b.restoreFocused:
		return 1
	}
	return -1
}

func (b *backupList) setCursor(i int) {
	b.cursor = max(min(i, len(b.items)-1), 0)
	b.list.EnsureVisible(b.cursor)
}

// set takes what was read; the cursor stays on its backup, else it goes to
// the newest.
func (b *backupList) set(items []backup.Entry, err error) {
	b.init()
	old := ""
	if b.cursor >= 0 && b.cursor < len(b.items) {
		old = b.items[b.cursor].Path
	}
	b.items, b.err, b.known = items, err, true
	b.cursor = -1
	if len(items) > 0 {
		b.setCursor(slices.IndexFunc(items, func(e backup.Entry) bool { return e.Path == old }))
	}
}

// status is the line above the list; bad shows it as an error.
func (b *backupList) status() (s string, bad bool) {
	const failed = i18n.Msg("The folder cannot be read: %s")
	switch r := b.reads[b.setting]; {
	case r != nil && r.slow:
		return i18n.Tf(failed, errNoAnswer(laterLimit)), true
	case !b.known:
		return i18n.T("Reading…"), false
	case b.err != nil:
		return i18n.Tf(failed, b.err), true
	case len(b.items) == 0:
		return i18n.T("No backups in this folder."), false
	}
	return i18n.N(len(b.items), "%d backup", "%d backups, the newest first", len(b.items)), false
}

// readBackups reads the folder for backups again, in the background, if the
// form shows the list; if not, it is read once it does.
func (u *Window) readBackups() {
	b := &u.setPanel.backups
	if !b.shown {
		return
	}
	setting := u.settings.Backup.Dir
	if setting != b.setting {
		b.items, b.err, b.known, b.cursor = nil, nil, false, -1
		b.setting = setting
	}
	u.invalidate()
	if r := b.reads[setting]; r != nil {
		r.again = true
		return
	}
	r := &backupRead{}
	if b.reads == nil {
		b.reads = map[string]*backupRead{}
	}
	b.reads[setting] = r
	late := time.AfterFunc(laterLimit, func() {
		u.post(func() {
			r.slow = true
			u.invalidate()
		})
	})
	read := listBackups
	go func() {
		var items []backup.Entry
		dir, err := config.Dir()
		if err == nil {
			items, err = read(backupDirOf(setting, dir))
		}
		late.Stop()
		u.post(func() {
			delete(b.reads, setting)
			if setting != b.setting {
				return // another folder is set by now
			}
			b.set(items, err)
			if r.again {
				u.readBackups()
			}
			u.invalidate()
		})
	}()
}

// showBackups notes whether the form shows the list; it is read whenever it
// comes into the form.
func (u *Window) showBackups(shown bool) {
	b := &u.setPanel.backups
	if shown == b.shown {
		return
	}
	b.shown = shown
	b.focused, b.restoreFocused, b.back = false, false, false
	u.readBackups()
}

// backupListEvents handles the input of the list and its button.
func (u *Window) backupListEvents(gtx layout.Context) {
	b := &u.setPanel.backups
	b.init()
	restore := false
	for _, ev := range b.list.Update(gtx, len(b.items)) {
		if ev.Index < 0 || ev.Index >= len(b.items) {
			continue
		}
		switch ev.Kind {
		case dwidget.RowClicked:
			gtx.Execute(key.FocusCmd{Tag: b.list.Tag()})
			b.setCursor(ev.Index)
		case dwidget.RowActivated:
			b.setCursor(ev.Index)
			restore = true
		}
	}
	tag := b.list.Tag()
	k := func(name key.Name) event.Filter { return key.Filter{Focus: tag, Name: name} }
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: tag},
			k(key.NameUpArrow), k(key.NameDownArrow), k(key.NameHome), k(key.NameEnd),
			k(key.NamePageUp), k(key.NamePageDown), k(key.NameReturn), k(key.NameEnter))
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			b.focused = e.Focus
		case key.Event:
			if e.State != key.Press || len(b.items) == 0 {
				continue
			}
			switch e.Name {
			case key.NameUpArrow:
				b.setCursor(b.cursor - 1)
			case key.NameDownArrow:
				b.setCursor(b.cursor + 1)
			case key.NamePageUp:
				b.setCursor(b.cursor - b.list.PageRows())
			case key.NamePageDown:
				b.setCursor(b.cursor + b.list.PageRows())
			case key.NameHome:
				b.setCursor(0)
			case key.NameEnd:
				b.setCursor(len(b.items) - 1)
			case key.NameReturn, key.NameEnter:
				restore = true
			}
		}
	}
	b.restoreFocused = gtx.Focused(&b.restore.Clickable)
	if b.restore.Clicked(gtx) {
		restore = true
	}
	if len(b.items) == 0 {
		if b.focused || b.restoreFocused {
			// Neither is a stop of Tab any more.
			gtx.Execute(key.FocusCmd{Tag: u.setPanel.pages.Tag()})
		}
		return
	}
	if restore && b.cursor >= 0 && b.cursor < len(b.items) {
		u.restoreBackup(gtx, b.items[b.cursor].Path)
	}
}

// restoreBackup runs Backup RESTORE for the backup at path. If it fails, the
// list is read again: the file may be gone.
func (u *Window) restoreBackup(gtx layout.Context, path string) {
	x := u.toolbarTarget()
	x.via = viaButton
	u.setPanel.backups.back = true
	line := backupCmd + " RESTORE FROM=" + command.Quote(path)
	report := func(err error) {
		if err != nil && !isDisabled(err) {
			u.cmdError(x, line, err)
			u.readBackups()
		}
	}
	if err := u.runCommandOn(gtx, x, line, report); !errors.Is(err, errPending) {
		report(err)
	}
}

// layoutBackupList draws the name, the help, the status, the list and the
// button at y, as wide as the constraints, and returns the y below.
func (u *Window) layoutBackupList(gtx layout.Context, y int) int {
	p, th := &u.setPanel, u.th
	b := &p.backups
	b.init()
	pad, gap := gtx.Dp(th.Pad), gtx.Dp(unit.Dp(6))
	lineH, btnH, line := gtx.Dp(th.RowHeight), gtx.Dp(th.BarHeight), max(gtx.Dp(1), 1)
	fw := gtx.Constraints.Max.X - 2*pad
	top := y
	formAt(gtx, pad, y, fw, lineH, func(gtx layout.Context) {
		th.TextWeight(gtx, i18n.T(backupListLabel), text.Start, th.Fg, font.Bold)
	})
	y += lineH
	y += layoutHelp(gtx, th, pad, y, fw, i18n.T(backupListHelp))
	status, bad := b.status()
	c := th.FgDim
	if bad {
		c = th.Error
	}
	formAt(gtx, pad+lineH, y, fw-lineH, lineH, func(gtx layout.Context) { th.Text(gtx, status, text.Start, c) })
	y += lineH

	// Indented like the long choices (setList).
	listH := lineH + gtx.Dp(4) + setListRows*lineH + 2*line
	formAt(gtx, pad+lineH, y, min(gtx.Dp(unit.Dp(480)), max(fw-lineH, 0)), listH, func(gtx layout.Context) {
		size := gtx.Constraints.Max
		theme.Fill(gtx, th.Bg, size)
		b.list.Layout(gtx, th, dwidget.Rows{
			N:        len(b.items),
			Cursor:   b.cursor,
			Focused:  b.focused,
			Selected: func(i int) bool { return i == b.cursor },
			Cell: func(i, j int) dwidget.Cell {
				e, s := b.items[i], ""
				switch j {
				case 0:
					s = e.Made.Format("2006-01-02 15:04:05") // as the question
					if e.N > 1 {
						s += fmt.Sprintf(" (%d)", e.N)
					}
				case 1:
					if e.Mark == backup.BeforeRestore {
						s = i18n.T("Before a restore")
					}
				case 2:
					s = app.FormatSize(e.Size)
				}
				return dwidget.Cell{Text: s, Color: th.Fg}
			},
		})
		frame := th.Border
		if b.focused {
			frame = th.Cursor
		}
		theme.Frame(gtx, frame, size, line)
	})
	p.stopY[b.list.Tag()] = [2]int{top, y + listH}
	y += listH + gap

	button := i18n.T(backupListButton)
	w := min(3*pad+gtx.Dp(th.UIIcon)+th.TextWidth(gtx, button)+pad, max(fw-lineH, 0))
	formAt(gtx, pad+lineH, y, w, btnH, func(gtx layout.Context) {
		layoutFormButton(gtx, th, &b.restore, uiicons.MenuRestore, button, len(b.items) > 0, b.restoreFocused)
	})
	p.stopY[&b.restore.Clickable] = [2]int{y, y + btnH}
	return y + btnH + 2*gap
}
