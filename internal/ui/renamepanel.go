package ui

import (
	"context"
	"errors"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// defaultRenamePattern is the pattern the rename panel starts with before
// one was used: every name stays as it is.
const defaultRenamePattern = "{name}{ext}" //i18n:skip a pattern

// The columns of the preview of the rename panel.
const (
	renameColOld = iota
	renameColNew
	renameColStatus
)

// renamePanel is the panel "Rename" in place of the panes: a pipeline of
// rename steps for the targets of a lister, with a preview of the new
// names. A conflict blocks the rename.
type renamePanel struct {
	show  bool
	l     *app.Lister
	dir   string        // the folder of l when the panel opened
	items []rename.Item // what is renamed, in the order of the list
	// existing are the names in the folders of items, by Item.Folder (for
	// the folder of l from the lister, copied when the panel opened): the
	// preview runs in the background.
	existing map[string][]string

	// Include subfolders: flat are the items the panel opened with; with
	// sub checked, items are the files in and below its folders
	// (app.RenameTree), read in the background. While scanning, scanned
	// items are found so far; scanGen drops a late result, scanStop cancels.
	// unreadable is the number of folders that could not be read. For search
	// hits the names in their folders are read the same way (scanHitFolders).
	flat       []rename.Item
	sub        dwidget.Checkbox
	subAt      image.Point // the top left of sub in the panel (last Layout)
	scanning   bool
	scanned    int
	scanGen    int
	scanStop   context.CancelFunc
	unreadable int

	// The steps, applied in order; sel is the one in the field. rev counts
	// the changes of the steps.
	steps     []renameStep
	sel       int
	rev       int
	stepList  *dwidget.ColumnList
	stepBtns  stepButtons
	addAt     image.Point // where the menu Add opens, in the panel
	presetsAt image.Point // where the menu Presets opens, in the panel

	// The form of the selected step (see stepForms): its text fields, the
	// first with the completions of a pattern, its check boxes and choices.
	fields [maxStepTexts]dwidget.InputBar
	boxes  [maxStepBoxes]dwidget.Checkbox
	groups [maxStepGroups]dwidget.RadioGroup

	list   *dwidget.ColumnList
	cursor int

	// The preview: rows of the steps of revision shownRev (nil with a
	// syntax error, then syntax says why and badStep is the step, else
	// -1); askedRev is the revision last computed, gen counts the
	// computations (a late result of an older one is dropped).
	rows     []rename.Row
	shownRev int
	syntax   error
	badStep  int
	askedRev int
	gen      int
	blocking int // rows that block the rename
	changed  int // rows that get a new name
	// reason is why the last rename failed and was rolled back, shown at
	// the field until the steps are changed.
	reason error

	history   []string     // patterns used in this session, the newest last
	lastSteps []renameStep // the steps of the last rename of this session
	btn       dwidget.Button
	closeBtn  dwidget.Button
	focusReq  bool        // give the field the focus (u.focusList while shown)
	after     event.Tag   // gets the focus instead of the field (a menu closed)
	origin    image.Point // the panel in the window (Layout)
	rowGap    int         // gap between text fields in the last Layout, 0 for one
	// fieldRow and boxRow are the tops of the text fields and of the
	// check boxes beside them in the last Layout (-1: not on a field's row).
	fieldRow [maxStepTexts]int
	boxRow   [maxStepBoxes]int
	drawn    bool
}

// renameReturn brings the rename panel back when the bulk rename it started
// is rolled back: the steps, the items it was opened with and whether it
// included the subfolders.
type renameReturn struct {
	steps []renameStep
	items []rename.Item
	sub   bool
}

// rolledBack reports whether the errors of a bulk rename are those of a
// rollback the user chose: each was asked about or is the rollback note.
func rolledBack(errs []job.Error) bool {
	for _, e := range errs {
		if !e.Asked && !errors.Is(e.Err, job.ErrRolledBack) {
			return false
		}
	}
	return len(errs) > 0
}

// renamePanelAgain opens the rename panel again after its bulk rename was
// rolled back because of e: with the same items and pattern and the reason
// at the field, if the lister is still shown in the same folder and no
// panel is open.
func (u *Window) renamePanelAgain(f jobFollow, e job.Error) {
	ret := f.renamePanel
	if u.panelShown() || f.l == nil || !app.SamePath(f.l.Path, f.dir) {
		return
	}
	if _, ok := u.paneOf(f.l); !ok {
		return
	}
	reason := i18n.Errorf("%v – nothing was renamed", e.Reason())
	if e.Path != "" && e.Path != f.dir {
		reason = i18n.Errorf("%s: %v – nothing was renamed", filepath.Base(e.Path), e.Reason())
	}
	u.openRenamePanel(f.l, ret.items, ret.steps, reason, ret.sub)
}

// openRenamePanel shows the rename panel for items of l with steps (the
// last ones used if none), the first in the field, fully selected; reason,
// if not nil, says why the last rename failed. sub checks "Include
// subfolders" if there are folders among items.
func (u *Window) openRenamePanel(l *app.Lister, items []rename.Item, steps []renameStep, reason error, sub bool) {
	r := &u.renamePanel
	if u.setPanel.show {
		u.takeSettingsEdits() // it does not wait for an input of Settings
	}
	if r.list == nil {
		r.list = dwidget.NewColumnList([]dwidget.Column{
			{Width: 280, MinWidth: 60},
			{Width: 280, MinWidth: 60},
			{Width: 260, MinWidth: 60},
		})
		r.list.FixedCols = 3 // the cells go by position
		r.stepList = dwidget.NewColumnList([]dwidget.Column{
			{Title: "#", Width: 40, MinWidth: 30},
			{Width: 140, MinWidth: 60},
			{Width: 600, MinWidth: 60},
		})
		r.stepList.FixedCols = 3
		r.setTitles()
	}
	if len(steps) == 0 {
		steps = r.lastSteps
	}
	if len(steps) == 0 {
		steps = []renameStep{newRenameStep(stepPattern)}
	}
	r.stopScan()
	r.show, r.l, r.dir, r.items, r.flat = true, l, l.Path, items, items
	r.existing = nil
	if !r.hits() {
		r.existing = map[string][]string{"": l.AllNames()}
	}
	r.unreadable = 0
	r.sub.Checked = sub && r.hasDirs()
	r.steps = slices.Clone(steps)
	r.cursor = 0
	r.list.EnsureVisible(0)
	r.rows, r.syntax, r.badStep = nil, nil, -1
	r.rev++
	r.shownRev, r.askedRev = r.rev-1, r.rev-1
	r.reason, r.after = reason, nil
	for j := range r.fields {
		r.fields[j].Stay = true
	}
	r.fields[0].ListBelow = true
	r.selectStep(0)
	r.focusReq = true
	switch {
	case r.sub.Checked:
		u.scanRenameTree()
	case r.hits():
		u.scanHitFolders()
	}
	u.previewRename()
	u.invalidate()
}

// setTitles gives the lists of the panel their titles in the language of the
// interface; all else is translated as it is drawn.
func (r *renamePanel) setTitles() {
	if r.list == nil {
		return // not opened yet
	}
	r.list.Columns[renameColOld].Title = i18n.T("Old name")
	r.list.Columns[renameColNew].Title = i18n.T("New name")
	r.list.Columns[renameColStatus].Title = i18n.T("Status")
	r.stepList.Columns[stepColKind].Title = i18n.C("rename", "Step")
	r.stepList.Columns[stepColSettings].Title = i18n.T("Settings")
}

// hits reports whether the panel renames search hits.
func (r *renamePanel) hits() bool { return app.IsSearch(r.dir) }

// hasDirs reports whether there are folders among the items the panel
// opened with ("Include subfolders" is grey without).
func (r *renamePanel) hasDirs() bool {
	return slices.ContainsFunc(r.flat, func(it rename.Item) bool { return it.Dir })
}

// stopScan cancels the reading of the subfolders, if it runs; its result is
// dropped.
func (r *renamePanel) stopScan() {
	r.scanGen++
	r.scanning = false
	if r.scanStop != nil {
		r.scanStop()
		r.scanStop = nil
	}
}

// setRenameSub switches "Include subfolders": on reads the subfolders, off
// goes back to the items the panel opened with.
func (u *Window) setRenameSub(on bool) {
	r := &u.renamePanel
	r.stopScan()
	r.unreadable = 0
	switch {
	case on:
		u.scanRenameTree()
	case r.hits():
		u.scanHitFolders()
	default:
		r.items = r.flat
		r.existing = map[string][]string{"": r.existing[""]}
	}
	r.cursor = 0
	r.list.EnsureVisible(0)
	r.rev++ // the preview is that of other items
	u.previewRename()
}

// renameScanProgressEvery is how often the reading of the subfolders shows
// the number of files found.
var renameScanProgressEvery = 100 * time.Millisecond

// scanRenameTree reads the files in and below the folders of the panel's
// items in the background (app.RenameTree); the preview waits for them.
func (u *Window) scanRenameTree() {
	r := &u.renamePanel
	r.stopScan()
	ctx, stop := context.WithCancel(context.Background())
	r.scanStop, r.scanning, r.scanned = stop, true, 0
	r.items, r.rows = nil, nil
	gen, l := r.scanGen, r.l
	targets := listerEntries(l, r.flat)
	if !app.SamePath(l.Path, r.dir) {
		targets = nil // the lister went elsewhere: its entries are others
	}
	read := renameTreeReader(l, r.dir, r.existing[""], targets)
	go func() {
		last := time.Now()
		res := read(ctx, func(n int) {
			if now := time.Now(); now.Sub(last) >= renameScanProgressEvery {
				last = now
				u.post(func() {
					if r.scanGen == gen {
						r.scanned = n
					}
				})
			}
		})
		u.post(func() { u.showRenameTree(gen, res) })
	}()
}

// showRenameTree takes the result of scanRenameTree started as gen; an
// older one or one for a closed panel is dropped.
func (u *Window) showRenameTree(gen int, res app.RenameTreeResult) {
	r := &u.renamePanel
	if !r.show || gen != r.scanGen || !r.scanning {
		return
	}
	r.scanning, r.scanStop = false, nil
	r.items, r.existing, r.unreadable = res.Items, res.Existing, len(res.Unreadable)
	r.rev++
	u.previewRename()
}

// scanHitFolders reads the names in the folders of the panel's search hits
// in the background (app.FolderNames); the preview waits for them.
func (u *Window) scanHitFolders() {
	r := &u.renamePanel
	r.stopScan()
	ctx, stop := context.WithCancel(context.Background())
	r.scanStop, r.scanning = stop, true
	r.items, r.rows = r.flat, nil
	gen, base, fs, folders := r.scanGen, renameBase(r.dir), r.l.Provider(), itemFolders(r.flat)
	go func() {
		existing, unreadable := app.FolderNames(ctx, fs, base, folders)
		u.post(func() { u.showHitFolders(gen, existing, unreadable) })
	}()
}

// showHitFolders takes the result of scanHitFolders started as gen; the
// hits in unreadable folders are left out. An older result or one for a
// closed panel is dropped (stopScan).
func (u *Window) showHitFolders(gen int, existing map[string][]string, unreadable []string) {
	r := &u.renamePanel
	if gen != r.scanGen {
		return
	}
	r.scanning, r.scanStop = false, nil
	r.items = slices.DeleteFunc(slices.Clone(r.flat), func(it rename.Item) bool {
		return slices.Contains(unreadable, it.Folder)
	})
	r.existing, r.unreadable = existing, len(unreadable)
	r.cursor = max(min(r.cursor, len(r.items)-1), 0)
	r.rev++
	u.previewRename()
}

// closeRenamePanel hides the panel; the active lister gets the focus.
func (u *Window) closeRenamePanel() {
	u.hideRenamePanel()
	u.focusList = true
}

// hideRenamePanel hides the panel; a preview still running is dropped.
func (u *Window) hideRenamePanel() {
	r := &u.renamePanel
	r.show = false
	r.gen++
	r.stopScan()
	for j := range r.fields {
		r.fields[j].Close()
	}
	r.l, r.items, r.flat, r.existing, r.rows = nil, nil, nil, nil, nil
	r.after = nil
	u.invalidate()
}

// previewRename computes the preview of the steps: a syntax error at once,
// the new names in the background.
func (u *Window) previewRename() {
	r := &u.renamePanel
	r.askedRev = r.rev
	r.gen++
	p, bad, err := buildPipeline(r.steps)
	r.badStep = bad
	if err != nil {
		r.rows, r.shownRev, r.syntax = nil, r.rev, i18n.Errorf("Step %d: %v", bad+1, err)
		r.blocking, r.changed = 0, 0
		return
	}
	if r.scanning {
		return // showRenameTree or showHitFolders asks again
	}
	gen, rev, items, existing := r.gen, r.rev, r.items, r.existing
	preview := p.PreviewTree
	if r.hits() && !r.sub.Checked {
		preview = p.PreviewFolders
	}
	go func() {
		rows := preview(items, existing)
		u.post(func() { u.showRenamePreview(gen, rev, rows) })
	}()
}

// showRenamePreview shows rows, the preview of the steps of revision rev
// computed as gen; an older one or one for a closed panel is dropped.
func (u *Window) showRenamePreview(gen, rev int, rows []rename.Row) {
	r := &u.renamePanel
	if !r.show || gen != r.gen {
		return
	}
	r.rows, r.shownRev, r.syntax = rows, rev, nil
	r.blocking, r.changed = rename.Blocking(rows), 0
	for _, row := range rows {
		if row.Issue != rename.Unchanged {
			r.changed++
		}
	}
}

// ready reports whether the rename can start: the preview is that of the
// steps as they are, without a conflict, and renames something.
func (r *renamePanel) ready() bool {
	return r.show && !r.scanning && r.rows != nil && r.shownRev == r.rev && r.askedRev == r.rev && r.syntax == nil &&
		r.blocking == 0 && r.changed > 0 && app.SamePath(r.l.Path, r.dir)
}

// status is the line below the field: in the error colour why the rename
// cannot start, else how many names change.
func (r *renamePanel) status() (line string, bad bool) {
	switch {
	case r.reason != nil:
		return i18n.ErrText(r.reason), true
	case r.syntax != nil:
		return i18n.ErrText(r.syntax), true
	case r.scanning && !r.sub.Checked:
		return i18n.T("Reading folders…"), false
	case r.scanning:
		return i18n.N(r.scanned, "Reading subfolders… %d file", "Reading subfolders… %d files", r.scanned), false
	case r.rows == nil:
		return "", false
	case r.blocking > 0:
		return i18n.N(r.blocking, "%d name conflicts – Rename is blocked", "%d names conflict – Rename is blocked", r.blocking), true
	}
	return i18n.N(r.changed, "%d of %d will be renamed", "%d of %d will be renamed", r.changed, len(r.rows)), false
}

// leftOut is the note beside "Include subfolders" on the folders that could
// not be read; it does not block the rename (the preview shows what is
// renamed).
func (r *renamePanel) leftOut() string {
	if r.unreadable == 0 || r.scanning {
		return ""
	}
	return i18n.N(r.unreadable, "%d folder could not be read and is left out", "%d folders could not be read and are left out", r.unreadable)
}

// runRenamePanel starts the bulk rename of the panel and closes it, if the
// preview allows it.
func (u *Window) runRenamePanel() {
	r := &u.renamePanel
	if !r.ready() {
		return
	}
	steps := slices.Clone(r.steps)
	ret := &renameReturn{steps: steps, items: r.flat, sub: r.sub.Checked}
	if err := u.startBulkRename(r.l, r.rows, ret); err != nil {
		r.reason = err
		return
	}
	for _, p := range renamePatterns(steps) {
		r.history = append(slices.DeleteFunc(r.history, func(h string) bool { return h == p }), p)
	}
	r.lastSteps = steps
	u.closeRenamePanel()
}

// renameFocusStops are the tags Tab goes through: the list of steps, the
// buttons below it that can be pressed, the field, the preview and the
// button Rename while it can be pressed.
func (u *Window) renameFocusStops() []event.Tag {
	r := &u.renamePanel
	stops := append([]event.Tag{r.stepList.Tag()}, r.stepButtonStops()...)
	stops = append(stops, r.formStops()...)
	stops = append(stops, r.list.Tag())
	if r.hasDirs() {
		stops = append(stops, r.sub.Tag())
	}
	if r.ready() {
		stops = append(stops, &r.btn.Clickable)
	}
	return stops
}

// focusRenameStop moves the focus from tag by step through the stops
// (wrapping around).
func (u *Window) focusRenameStop(gtx layout.Context, tag event.Tag, step int) {
	stops := u.renameFocusStops()
	k := max(slices.Index(stops, tag), 0)
	gtx.Execute(key.FocusCmd{Tag: stops[(k+step+len(stops))%len(stops)]})
}

// renamePanelEvents handles the input of the panel but that of the field
// (layoutRenamePanel); called every frame.
func (u *Window) renamePanelEvents(gtx layout.Context) {
	r := &u.renamePanel
	if !r.show {
		r.drawn = false
		return
	}
	if u.setPanel.show { // the settings took the place
		u.hideRenamePanel()
		return
	}
	n := len(r.items)
	for _, e := range r.list.Update(gtx, n) {
		if e.Kind == dwidget.RowClicked && e.Index >= 0 && e.Index < n {
			r.cursor = e.Index
			gtx.Execute(key.FocusCmd{Tag: r.list.Tag()})
		}
	}
	for _, e := range r.stepList.Update(gtx, len(r.steps)) {
		if e.Kind == dwidget.RowClicked && e.Index >= 0 && e.Index < len(r.steps) {
			r.selectStep(e.Index)
			gtx.Execute(key.FocusCmd{Tag: r.stepList.Tag()})
		}
	}
	r.optionEvents(gtx)
	if r.sub.Update(gtx, !r.hasDirs()) {
		u.setRenameSub(r.sub.Checked)
		n = len(r.items)
	}
	for _, tag := range u.renameFocusStops() {
		if r.isField(tag) {
			continue // the fields report their keys in Layout
		}
		fs := []event.Filter{
			key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: tag, Name: key.NameEscape},
		}
		switch tag {
		case r.list.Tag():
			fs = append(fs, key.FocusFilter{Target: tag}) // it can take the focus
			for _, name := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd} {
				fs = append(fs, key.Filter{Focus: tag, Name: name})
			}
		case r.stepList.Tag():
			fs = append(fs, key.FocusFilter{Target: tag})
			for _, f := range stepListKeys {
				f.Focus = tag
				fs = append(fs, f)
			}
		}
		for {
			ev, ok := gtx.Event(fs...)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			switch {
			case e.Name == key.NameTab:
				step := 1
				if e.Modifiers&key.ModShift != 0 {
					step = -1
				}
				u.focusRenameStop(gtx, tag, step)
			case e.Name == key.NameEscape:
				u.closeRenamePanel()
				return
			case tag == r.stepList.Tag():
				u.stepListKey(e)
			default:
				r.moveCursor(e.Name, n)
			}
		}
	}
	u.stepButtonClicks(gtx)
	if r.btn.Clicked(gtx) {
		u.runRenamePanel()
		if !r.show {
			return
		}
	}
	if r.closeBtn.Clicked(gtx) {
		u.runButton(gtx, "Rename PANEL CLOSE")
		return
	}
	// A dialog keeps the focus (one opened from a menu of the panel, which
	// asks for the focus as it closes); the request is kept until the
	// dialog closes.
	if r.focusReq && !u.dlg.IsOpen() {
		u.focusList = false
		r.focusReq = false
		if r.after != nil {
			gtx.Execute(key.FocusCmd{Tag: r.after})
		} else {
			r.focusForm(gtx)
		}
		r.after = nil
		u.invalidate()
	}
}

// moveCursor moves the cursor of the preview by the key name (n rows).
func (r *renamePanel) moveCursor(name key.Name, n int) {
	if n == 0 {
		return
	}
	page := r.list.PageRows()
	switch name {
	case key.NameUpArrow:
		r.cursor--
	case key.NameDownArrow:
		r.cursor++
	case key.NamePageUp:
		r.cursor -= page
	case key.NamePageDown:
		r.cursor += page
	case key.NameHome:
		r.cursor = 0
	case key.NameEnd:
		r.cursor = n - 1
	}
	r.cursor = min(max(r.cursor, 0), n-1)
	r.list.EnsureVisible(r.cursor)
}

// renameFieldEvents handles what the field reported in its Layout: Enter
// starts the rename, Esc closes the panel, Tab moves on; a changed pattern
// goes into its step; changed steps get their preview.
func (u *Window) renameFieldEvents(gtx layout.Context, submitted bool) {
	r := &u.renamePanel
	for j := range r.fields {
		f := &r.fields[j]
		switch f.Left() {
		case dwidget.LeaveEscape:
			u.closeRenamePanel()
			return
		case dwidget.LeaveNext:
			u.focusRenameStop(gtx, f.Tag(), 1)
		case dwidget.LeavePrevious:
			u.focusRenameStop(gtx, f.Tag(), -1)
		}
	}
	s := &r.steps[r.sel]
	if line, caret, ok := r.fields[0].Query(); ok && s.kind == stepPattern {
		r.fields[0].SetCompletions(patternCompletions(line, caret))
	}
	for j := range s.form().texts {
		if t := r.fields[j].Text(); t != s.texts[j] && !s.textOff(j) {
			s.texts[j] = t
			r.edit()
		}
	}
	if r.rev != r.askedRev {
		u.previewRename()
	}
	if submitted {
		u.runRenamePanel()
	}
}

// patternCompletions returns the placeholders that complete the one open
// before caret in the rename pattern text, with the bytes they replace.
func patternCompletions(text string, caret int) (from, to int, items []dwidget.Completion) {
	caret = min(max(caret, 0), len(text))
	open := strings.LastIndexByte(text[:caret], '{')
	if open < 0 || strings.ContainsRune(text[open:caret], '}') {
		return caret, caret, nil
	}
	to = caret
	for to < len(text) && isPatternLetter(text[to]) {
		to++
	}
	if to < len(text) && text[to] == '}' {
		to++
	}
	prefix := strings.ToLower(text[open:caret])
	for _, h := range rename.Hints {
		if strings.HasPrefix(strings.ToLower(h.Text), prefix) {
			items = append(items, dwidget.Completion{Text: h.Text, Label: i18n.T(h.Label)})
		}
	}
	return open, to, items
}

func isPatternLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// renameCell is cell j of row i of the preview as drawn: the names with
// their blanks at the edges marked, those of the folders before them too,
// and those before the extension of a file.
func (u *Window) renameCell(i, j int) dwidget.Cell {
	c := u.renamePanel.cellOf(u.th, i, j)
	if j != renameColStatus {
		items := u.renamePanel.items
		c.MarkBlanks = u.settings.Lister.MarksBlanks()
		c.MarkExt = i < len(items) && !items[i].Dir && u.settings.Lister.MarksExtBlanks()
	}
	return c
}

// cellOf is cell j of row i of the preview: conflicts in the error colour
// with the reason, unchanged names dimmed.
func (r *renamePanel) cellOf(th *theme.Theme, i, j int) dwidget.Cell {
	if r.rows == nil || i >= len(r.rows) {
		if j == renameColOld && i < len(r.items) {
			return dwidget.Cell{Text: filepath.Join(r.items[i].Folder, r.items[i].Name), Color: th.Fg}
		}
		return dwidget.Cell{Color: th.Fg}
	}
	row := r.rows[i]
	c, status := th.Fg, ""
	switch {
	case row.Issue.Blocks():
		c, status = th.Error, i18n.ErrText(row.Detail)
	case row.Issue == rename.Unchanged:
		c, status = th.FgDim, i18n.T("unchanged")
	}
	switch j {
	case renameColOld: // with the folder below that of the lister
		return dwidget.Cell{Text: filepath.Join(row.Folder, row.Old), Color: c}
	case renameColNew:
		return dwidget.Cell{Text: row.New, Color: c}
	}
	return dwidget.Cell{Text: status, Color: c}
}

// place is the folder or the search whose entries are renamed, for the
// title row.
func (r *renamePanel) place() string {
	if r.hits() {
		return app.SearchTitle(r.dir)
	}
	return r.dir
}

// layoutRenamePanel draws the panel: the title row with the folder, the
// field with the status below it, the preview and the button Rename.
func (u *Window) layoutRenamePanel(gtx layout.Context) layout.Dimensions {
	r := &u.renamePanel
	th := u.th
	size := gtx.Constraints.Max
	r.drawn = true
	r.origin = image.Point{} // Layout of the window adds where the panel is
	theme.Fill(gtx, th.Bar, size)
	pad := gtx.Dp(th.Pad)
	rowH := gtx.Dp(th.BarHeight)
	gap := gtx.Dp(unit.Dp(6))
	w := max(size.X-2*pad, 0)
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	at := func(x, y, w, h int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(w, 0), max(h, 0)))
		f(g)
		st.Pop()
	}
	// Title row: name, folder or search, ×.
	title := i18n.T("Rename")
	titleW := th.TextWidth(gtx, title) + 2*gap // bold is wider
	at(0, 0, titleW, rowH, func(gtx layout.Context) {
		th.TextWeight(gtx, title, text.Start, th.Fg, font.Bold)
	})
	at(titleW, 0, w-rowH-titleW, rowH, func(gtx layout.Context) {
		th.Text(gtx, r.place(), text.End, th.FgDim)
	})
	at(w-rowH, 0, rowH, rowH, func(gtx layout.Context) {
		closeButton(gtx, th, &r.closeBtn, false)
	})
	// The steps and the buttons below them.
	y := rowH + gap
	stepsH := gtx.Dp(th.BarHeight) + 5*gtx.Dp(th.RowHeight) + 2
	at(0, y, w, stepsH, func(gtx layout.Context) {
		theme.Fill(gtx, th.Bg, gtx.Constraints.Max)
		r.stepList.Layout(gtx, th, dwidget.Rows{
			N:        len(r.steps),
			Cursor:   r.sel,
			Focused:  gtx.Focused(r.stepList.Tag()),
			Selected: func(int) bool { return false },
			Cell:     func(i, j int) dwidget.Cell { return r.stepCell(th, i, j) },
		})
		theme.Frame(gtx, th.Border, gtx.Constraints.Max, gtx.Dp(1))
	})
	y += stepsH + gap
	at(0, y, w, rowH, func(gtx layout.Context) {
		u.layoutStepButtons(gtx, image.Pt(pad, pad+y))
	})
	y += rowH + gap
	// The form: the text fields on the left with the status below the
	// last one, the check boxes and choices on the right; without text
	// fields the status is below the controls.
	line, bad := r.status()
	step := r.steps[r.sel]
	form := step.form()
	nt := len(form.texts)
	ctlH := formControlsHeight(gtx, th, form)
	fieldsW, ctlX := w, w
	if ctlH > 0 {
		fieldsW = w / 2
		if nt == 0 {
			fieldsW = 0
		}
		ctlX = fieldsW
		if nt > 0 {
			ctlX += gap
		}
	}
	// Labels of one width, so that the fields start in line, and gaps, so
	// that they do not run into each other.
	lw := 0
	r.rowGap = 0
	if nt > 1 {
		r.rowGap = gap
		for _, l := range form.texts {
			lw = max(lw, th.TextWidth(gtx, i18n.T(l)))
		}
	}
	var submitted bool
	fy := y
	r.boxRow = [maxStepBoxes]int{-1, -1, -1}
	for j := range r.fields {
		f := &r.fields[j]
		f.Hint, f.Info, f.LabelWidth, f.Off = "", "", lw, step.textOff(j)
		if j >= nt {
			continue
		}
		f.MarkBlanks = u.settings.Lister.MarksBlanks() && !step.isNumber(j)
		h := rowH
		if j == nt-1 { // the status below
			h = 2 * rowH
			f.Info = line
			if bad {
				f.Hint, f.Info = line, ""
			}
		}
		at(0, fy, fieldsW, h, func(gtx layout.Context) {
			_, ok := f.Layout(gtx, th, i18n.T(form.texts[j]))
			submitted = submitted || ok
		})
		// Check boxes of this field on its row, right of it.
		r.fieldRow[j] = fy
		for k := range form.boxes {
			if form.besideText(k) == j {
				by := fy
				r.boxRow[k] = by
				at(ctlX, by, (w-ctlX)/form.controlCols(), rowH, func(gtx layout.Context) { u.layoutFormBox(gtx, k) })
			}
		}
		fy += h + r.rowGap
	}
	if ctlH > 0 {
		at(ctlX, y, w-ctlX, ctlH, u.layoutFormControls)
	}
	u.renameFieldEvents(gtx, submitted)
	if !r.show {
		return layout.Dimensions{Size: size}
	}
	formH := ctlH
	if nt > 0 {
		formH = max(formH, fy-r.rowGap-y)
	} else {
		// The status below the controls.
		at(0, y+ctlH, w, rowH, func(gtx layout.Context) {
			c := th.FgDim
			if bad {
				c = th.Error
			}
			layout.Inset{Left: th.Pad, Right: th.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				th.Text(gtx, line, text.Start, c)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
		})
		formH += rowH
	}
	y += formH + gap
	// The button row at the bottom, the preview between.
	btnW := max(th.TextWidth(gtx, title)+2*pad, gtx.Dp(100))
	btnY := max(size.Y-2*pad-rowH, y)
	at(0, y, w, btnY-gap-y, func(gtx layout.Context) {
		theme.Fill(gtx, th.Bg, gtx.Constraints.Max)
		r.list.Layout(gtx, th, dwidget.Rows{
			MarkBlanks: u.settings.Lister.MarksBlanks(),
			MarkExt:    u.settings.Lister.MarksExtBlanks(),
			N:          len(r.items),
			Cursor:     r.cursor,
			Focused:    gtx.Focused(r.list.Tag()),
			Selected:   func(int) bool { return false },
			Cell:       func(i, j int) dwidget.Cell { return u.renameCell(i, j) },
		})
		theme.Frame(gtx, th.Border, gtx.Constraints.Max, gtx.Dp(1))
	})
	// Left of Rename: "Include subfolders" and the folders left out.
	r.subAt = image.Pt(pad, pad+btnY)
	at(0, btnY, w-btnW-gap, rowH, func(gtx layout.Context) {
		g := gtx
		g.Constraints.Min = image.Point{}
		d := r.sub.Layout(g, th, i18n.T("Include subfolders"), !r.hasDirs())
		msg := r.leftOut()
		if msg == "" {
			return
		}
		x := d.Size.X + gap
		defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
		g.Constraints = layout.Exact(image.Pt(max(gtx.Constraints.Max.X-x, 0), rowH))
		th.Text(g, msg, text.Start, th.Error)
	})
	at(w-btnW, btnY, btnW, rowH, func(gtx layout.Context) {
		focusButton(gtx, th, &r.btn, title, r.ready())
	})
	return layout.Dimensions{Size: size}
}
