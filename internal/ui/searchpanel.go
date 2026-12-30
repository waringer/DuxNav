package ui

import (
	"errors"
	"image"
	"io/fs"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The fields of the panel "Search": From first, then Containing (the text
// of a content search, CONTAINS), then the criteria of advFields from
// searchCrit0 on.
const (
	searchFrom0     = 0
	searchContains0 = 1
	searchCrit0     = 2
)

// searchFieldCount is the number of text fields of the panel "Search".
const searchFieldCount = len(advFields) + searchCrit0

// searchFields are the text fields of the panel "Search": where to search,
// the text in the files, then the criteria as in the panel "Filter".
var searchFields = append([]panelField{
	{key: "FROM", label: "search\x04From", help: `empty = this folder, sub\dir, D:\x; ↓ ↑ suggestions`},
	{key: "CONTAINS", label: "search\x04Containing", help: "text in the files; Match case tells upper and lower case apart"},
}, advFields[:]...)

// matchCaseLabel is the label of the box CASE of the panel "Search".
const matchCaseLabel i18n.Msg = "Match case"

// The labels of the button that starts and stops the search.
const (
	searchRun  i18n.Msg = "search\x04Search"
	searchStop i18n.Msg = "search\x04Stop"
)

// searchPanel is the panel "Search" of a tab (Search PANEL): fields for
// where and what to search, below the list. The fields are checked as they
// are typed; the search starts with Enter or the button "Search".
type searchPanel struct {
	open   bool
	fields [searchFieldCount]dwidget.InputBar
	// matchCase is CASE; grey (and without effect) while Containing is
	// empty.
	matchCase dwidget.Checkbox
	caseRect  image.Rectangle // where matchCase is in the panel (last Layout)
	show      dwidget.RadioGroup
	run       dwidget.Button // "Search", "Stop" while the search of the tab runs
	clear     dwidget.Button
	close     dwidget.Button
	// shown is the search location the fields were loaded from ("" while
	// the tab shows none), from the folder it started in; a tab that
	// leaves the search empties From again if it is still that folder.
	shown, from string
	texts       [searchFieldCount]string // the texts of the fields last seen
	raw         [searchFieldCount]string // these as filters have them (panelField.typed)
	bad         [searchFieldCount]error  // why the text of a field is not valid
	focused     [searchFieldCount]bool   // the field had the focus in the last frame
	// gen counts the searches started; a check of From that comes back
	// for an older one is dropped.
	gen       int
	wantFocus int // as in advPanel
	rects     [searchFieldCount]image.Rectangle
	// fromSug suggests folders for From; fromLine and fromSeq are its
	// last query.
	fromSug  pathSuggest
	fromLine string
	fromSeq  int
}

// openSearchPanel opens the panel of the tab of p with the focus in Name
// (From is mostly right as it is); an open one only takes the focus. The
// panel "Filter" of the tab closes.
func (u *Window) openSearchPanel(p paneParts) {
	u.closeAdvPanel(p)
	s := &p.tv.search
	if !s.open {
		s.open = true
		s.init()
		s.sync(p.l)
	}
	s.fields[searchCrit0].Focus()
	s.wantFocus = 3
}

// closeSearchPanel closes the panel of the tab of p; a running search goes
// on.
func (u *Window) closeSearchPanel(p paneParts) {
	s := &p.tv.search
	if !s.open {
		return
	}
	s.open = false
	s.wantFocus = 0
	s.focused = [searchFieldCount]bool{}
	s.gen++ // a pending check starts nothing
	u.focusList = true
}

// init sets up the widgets once.
func (s *searchPanel) init() {
	for j := range s.fields {
		s.fields[j].Stay, s.fields[j].Boxed = true, true
		if !s.fields[j].Open {
			s.fields[j].Set("") // opens the field
		}
	}
	s.show.Horizontal = true
	from := &s.fields[searchFrom0]
	from.Complete, from.ListBelow = true, true
	s.fromSug.show = func(paths []dwidget.Suggestion) {
		from.SetCompletions(0, len(s.fromLine), dirCompletions(s.fromLine, paths))
	}
	// Typing asks anew and leaving From closes its list (Stay), also when
	// the panel opens again; both change Seq.
	s.fromSug.active = func() bool { return from.Seq() == s.fromSeq }
}

// suggestFrom answers a query of From while it has the focus: the folders
// that start with its text, a relative one in the folder a relative From
// names (see resolveFrom).
func (u *Window) suggestFrom(gtx layout.Context, s *searchPanel, l *app.Lister) {
	f := &s.fields[searchFrom0]
	t, _, ok := f.Query()
	if !ok {
		return // typing asks; a text set by sync does not
	}
	s.fromLine, s.fromSeq = t, f.Seq()
	if base := folderOf(l.Path); base != s.fromSug.base {
		s.fromSug.base = base
		s.fromSug.reset()
	}
	u.suggest(&s.fromSug, t, l.Visibility())
	gtx.Execute(op.InvalidateCmd{})
}

// sync loads the search l shows into the fields if it is not the one they
// show; fields being typed in with a text that is not valid keep it. A tab
// that left its search empties From if it still names that search's folder.
func (s *searchPanel) sync(l *app.Lister) {
	if !app.IsSearch(l.Path) {
		if s.shown != "" {
			if s.fields[searchFrom0].Text() == s.from {
				s.setField(searchFrom0, "")
			}
			s.shown, s.from = "", ""
		}
		return
	}
	if l.Path == s.shown {
		return
	}
	q, err := app.ParseSearchPath(l.Path)
	if err != nil {
		return
	}
	s.shown, s.from = l.Path, q.From
	s.setField(searchFrom0, q.From)
	s.setField(searchContains0, q.Contains)
	s.matchCase.Checked = q.Case
	for j := searchCrit0; j < searchFieldCount; j++ {
		if s.bad[j] != nil && s.focused[j] {
			continue
		}
		s.setField(j, q.Filter.Get(searchFields[j].key))
	}
	s.show.Value = max(slices.Index(advShow, q.Filter.Get("SHOW")), 0)
}

// setField sets field j to raw, its text as filters have it, which is valid
// then.
func (s *searchPanel) setField(j int, raw string) {
	t := searchFields[j].shown(raw)
	s.fields[j].Set(t)
	s.fields[j].Hint = ""
	s.texts[j], s.raw[j], s.bad[j] = t, raw, nil
}

// languageChanged shows the sizes and the reasons in the fields in another
// language.
func (s *searchPanel) languageChanged() {
	for j, fd := range searchFields {
		f := &s.fields[j]
		hint := f.Hint != ""
		if t := fd.shown(s.raw[j]); f.Open && t != f.Text() {
			f.Set(t)
			s.texts[j] = t
		}
		if s.bad[j] != nil && j >= searchCrit0 { // a comma may be valid now
			s.raw[j] = fd.typed(f.Text())
			s.bad[j] = check(j, s.raw[j])
		}
		if hint {
			f.Hint = i18n.ErrText(s.bad[j])
		}
	}
}

// check returns why text, as filters have it, is not valid for field j (nil
// if it is); only the criteria are checked here.
func check(j int, text string) error {
	if j < searchCrit0 {
		return nil
	}
	var f app.AdvFilter
	key := searchFields[j].key
	if err := f.Set(key, text); err != nil {
		return filterReason(err)
	}
	return nil
}

// filter returns the criteria of the fields and the first field whose text
// is not valid (-1 if all are).
func (s *searchPanel) filter() (app.AdvFilter, int) {
	var f app.AdvFilter
	first := -1
	for j := searchCrit0; j < searchFieldCount; j++ {
		t := searchFields[j].typed(s.fields[j].Text())
		if s.bad[j] = check(j, t); s.bad[j] != nil && first < 0 {
			first = j
		}
		f.Set(searchFields[j].key, t) // a bad one leaves f unchanged
	}
	f.Set("SHOW", advShow[s.show.Value])
	return f, first
}

// stops are the tags Tab goes through in the panel: Match case after
// Containing, unless it is grey.
func (s *searchPanel) stops() []event.Tag {
	var t []event.Tag
	for j := range s.fields {
		t = append(t, s.fields[j].Tag())
		if j == searchContains0 && !s.caseOff() {
			t = append(t, s.matchCase.Tag())
		}
	}
	return append(t, s.show.Tag(), &s.run.Clickable, &s.clear.Clickable, &s.close.Clickable)
}

// caseOff reports whether Match case is grey: Containing is empty.
func (s *searchPanel) caseOff() bool { return s.fields[searchContains0].Text() == "" }

// query is the search of the fields below from; the location drops CASE
// without a text.
func (s *searchPanel) query(from string, f app.AdvFilter) app.SearchQuery {
	return app.SearchQuery{From: from, Filter: f, Contains: s.fields[searchContains0].Text(), Case: s.matchCase.Checked}
}

// focusStop moves the focus from tag by step through the stops (wrapping).
// Match case, grey while it has the focus, counts as Containing.
func (s *searchPanel) focusStop(gtx layout.Context, tag event.Tag, step int) {
	t := s.stops()
	k := slices.Index(t, tag)
	if k < 0 && tag == s.matchCase.Tag() {
		k = slices.Index(t, s.fields[searchContains0].Tag())
	}
	k = max(k, 0)
	gtx.Execute(key.FocusCmd{Tag: t[(k+step+len(t))%len(t)]})
}

// searching reports whether the search of l runs.
func searching(l *app.Lister) bool { return app.IsSearch(l.LoadingPath()) }

// submitSearch starts the search of the fields of the panel of p, or stops
// the running one. A field that is not valid shows why and takes the focus;
// whether From is a folder is checked off the UI thread first. via is where
// it comes from (cmdTarget.via).
func (u *Window) submitSearch(gtx layout.Context, p paneParts, via string) {
	s, l := &p.tv.search, p.l
	if searching(l) {
		u.runReported(gtx, cmdTarget{p: p, via: via}, searchCmd+" STOP")
		return
	}
	f, bad := s.filter()
	from, ferr := resolveFrom(l, s.fields[searchFrom0].Text())
	path := ""
	switch {
	case bad >= 0:
	case ferr != nil:
		s.bad[searchFrom0], bad = i18n.Errorf("Not a full path"), searchFrom0
	case from == "":
		s.bad[searchFrom0], bad = i18n.Errorf("No folder to search in here; give one"), searchFrom0
	default:
		var err error
		if path, err = searchPath(l, s.query(from, f)); err != nil {
			s.bad[searchFrom0], bad = i18n.Errorf("Not a folder path"), searchFrom0
		}
	}
	for j := range s.fields {
		s.fields[j].Hint = i18n.ErrText(s.bad[j])
	}
	if bad >= 0 {
		gtx.Execute(key.FocusCmd{Tag: s.fields[bad].Tag()})
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	s.gen++
	gen := s.gen
	go func() {
		var why error
		switch fi, err := winpath.Stat(from); {
		case errors.Is(err, fs.ErrNotExist):
			why = i18n.Errorf("Not found")
		case errors.Is(err, fs.ErrPermission):
			why = i18n.Errorf("Access denied")
		case err != nil:
			why = err
		case !fi.IsDir():
			why = i18n.Errorf("Not a folder")
		}
		u.post(func() { u.searchChecked(l, gen, path, why) })
	}()
}

// searchChecked starts the search at path in l once From was checked (why
// is the reason it is no folder, nil if it is one). The panel goes with the
// search into a new tab.
func (u *Window) searchChecked(l *app.Lister, gen int, path string, why error) {
	p, ok := u.paneOf(l)
	s := &u.view(l).search
	if !ok || !s.open || s.gen != gen {
		return // closed, another tab, or started again
	}
	if why != nil {
		s.bad[searchFrom0] = why
		s.fields[searchFrom0].Hint = i18n.ErrText(why)
		s.fields[searchFrom0].Focus()
		u.invalidate()
		return
	}
	// From a search the fields refine it: the hits are replaced.
	newTab := u.settings.Tabs.SearchPlace() == app.SearchNewTab && !app.IsSearch(l.Path)
	nl := u.startSearch(p.idx, u.ws.Panes[p.idx].Current, l, path, newTab)
	if nl == nil || nl == l {
		return
	}
	u.closeSearchPanel(p)
	ns := &u.view(nl).search
	ns.open = true
	ns.init()
	ns.show.Value = s.show.Value
	for j := range s.fields {
		ns.setField(j, searchFields[j].typed(s.fields[j].Text()))
	}
	u.focusList = true
}

// layoutSearchPanel draws the panel of the tab of p below its list and
// handles its input; nothing while it is closed.
func (u *Window) layoutSearchPanel(gtx layout.Context, p paneParts) layout.Dimensions {
	s := &p.tv.search
	if !s.open {
		return layout.Dimensions{}
	}
	th, l := u.th, p.l
	s.sync(l)
	if u.searchPanelKeys(gtx, p) {
		return layout.Dimensions{} // closed
	}
	s.show.Update(gtx, len(advShow), false)
	if s.run.Clicked(gtx) {
		u.submitSearch(gtx, p, viaButton)
	}
	if s.clear.Clicked(gtx) {
		for j := range s.fields {
			s.setField(j, "")
		}
		s.show.Value = 0
		s.matchCase.Checked = false
	}
	s.matchCase.Update(gtx, s.caseOff())
	if s.close.Clicked(gtx) {
		u.runReported(gtx, cmdTarget{p: p, via: viaButton}, searchCmd+" PANEL CLOSE")
		return layout.Dimensions{}
	}

	w := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Pad)
	barH := gtx.Dp(th.BarHeight)
	cols := 2
	if w < 2*gtx.Dp(advMinColumn) {
		cols = 1
	}
	colW := (w - (cols-1)*pad) / cols
	lw := 0
	for _, f := range searchFields {
		lw = max(lw, th.TextWidth(gtx, i18n.T(f.label))+pad)
	}
	// From and Containing have a row of their own across the panel, Match
	// case at the right of Containing (below it in one column); the
	// criteria follow in rows as in the panel "Filter".
	type cell struct{ x, y, w int }
	var cells [searchFieldCount]cell
	rowH := gtx.Dp(th.RowHeight)
	h := 1 // the line above
	cells[searchFrom0] = cell{0, h, w}
	h += s.fields[searchFrom0].Height(gtx, th)
	caseLabel := i18n.T(matchCaseLabel)
	caseW := rowH + th.TextWidth(gtx, caseLabel) + 2*pad
	containsH := s.fields[searchContains0].Height(gtx, th)
	if cols == 2 {
		cells[searchContains0] = cell{0, h, w - caseW - 2*pad}
		y := h + (gtx.Dp(th.BarHeight)-rowH)/2
		s.caseRect = image.Rect(w-caseW-pad, y, w-pad, y+rowH)
		h += containsH
	} else {
		cells[searchContains0] = cell{0, h, w}
		h += containsH
		s.caseRect = image.Rect(pad+lw, h, min(pad+lw+caseW, w), h+rowH)
		h += rowH
	}
	for r := searchCrit0; r < searchFieldCount; r += cols {
		rh := 0
		for j := r; j < min(r+cols, searchFieldCount); j++ {
			cells[j] = cell{((j - searchCrit0) % cols) * (colW + pad), h, colW}
			rh = max(rh, s.fields[j].Height(gtx, th))
		}
		h += rh
	}
	size := image.Pt(w, h+barH)
	theme.Fill(gtx, th.Bar, size)
	theme.Fill(gtx, th.Border, image.Pt(w, 1))

	help := ""
	for j := range s.fields {
		c, f := cells[j], &s.fields[j]
		f.LabelWidth = lw
		st := op.Offset(image.Pt(c.x, c.y)).Push(gtx.Ops)
		fg := gtx
		fg.Constraints = layout.Exact(image.Pt(c.w, f.Height(gtx, th)))
		_, submitted := f.Layout(fg, th, i18n.T(searchFields[j].label))
		st.Pop()
		if j == searchFrom0 {
			u.suggestFrom(gtx, s, l)
		}
		s.rects[j] = image.Rect(c.x, c.y, c.x+c.w, c.y+f.Height(gtx, th))
		if u.searchFieldEvents(gtx, p, j, submitted) {
			return layout.Dimensions{} // closed
		}
		if s.focused[j] {
			help = searchFields[j].helpLine()
		}
	}
	{
		st := op.Offset(s.caseRect.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(s.caseRect.Size())
		s.matchCase.Layout(g, th, caseLabel, s.caseOff())
		st.Pop()
		if s.matchCase.Focused() {
			help = i18n.T("Match case: Space switches it, Enter searches")
		}
	}
	if s.wantFocus > 0 {
		s.wantFocus--
		gtx.Execute(op.InvalidateCmd{})
	}

	// The last row: SHOW, the syntax of the focused field, Search (Stop),
	// Clear and ×.
	y := h
	at := func(x, w int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(w, 0), barH))
		f(g)
		st.Pop()
	}
	at(pad, lw, func(gtx layout.Context) { th.Text(gtx, i18n.T(panelShow), text.Start, th.FgDim) })
	showW := 0
	at(pad+lw, w-lw-pad, func(gtx layout.Context) {
		defer op.Offset(image.Pt(0, (barH-rowH)/2)).Push(gtx.Ops).Pop()
		showW = s.show.Layout(gtx, th, texts(advShowLabels), false).Size.X
	})
	clearLabel := i18n.T(panelClear)
	clearW := th.TextWidth(gtx, clearLabel) + 4*pad
	right := w - barH - pad - clearW
	runLabel := i18n.T(searchRun)
	if searching(l) {
		runLabel = i18n.T(searchStop)
	}
	runW := textsWidth(gtx, th, i18n.T(searchRun), i18n.T(searchStop)) + 4*pad
	runX := right - pad - runW
	at(pad+lw+showW+pad, runX-pad-(pad+lw+showW+pad), func(gtx layout.Context) {
		th.Text(gtx, help, text.Start, th.FgDim)
	})
	at(runX, runW, func(gtx layout.Context) {
		g := gtx
		g.Constraints = layout.Exact(image.Pt(runW, barH-2))
		focusButton(g, th, &s.run, runLabel, true)
	})
	at(right, clearW, func(gtx layout.Context) {
		g := gtx
		g.Constraints = layout.Exact(image.Pt(clearW, barH-2))
		focusButton(g, th, &s.clear, clearLabel, true)
	})
	at(w-barH, barH, func(gtx layout.Context) {
		closeButton(gtx, th, &s.close, gtx.Focused(&s.close.Clickable))
	})
	return layout.Dimensions{Size: size}
}

// searchFieldEvents handles field j after its Layout: a criterion is
// checked as it is typed, the reason shows after Enter, Tab or leaving the
// field. Enter searches, Esc closes the panel; it reports whether it did.
func (u *Window) searchFieldEvents(gtx layout.Context, p paneParts, j int, submitted bool) bool {
	s := &p.tv.search
	f := &s.fields[j]
	if t := f.Text(); t != s.texts[j] {
		s.texts[j], s.raw[j] = t, searchFields[j].typed(t)
		s.bad[j] = check(j, s.raw[j])
	}
	focused := gtx.Focused(f.Tag())
	left := f.Left()
	if left == dwidget.LeaveEscape {
		u.closeSearchPanel(p)
		return true
	}
	if why := i18n.ErrText(s.bad[j]); (left != dwidget.LeaveNone || (s.focused[j] && !focused)) && f.Hint != why {
		f.Hint = why
		gtx.Execute(op.InvalidateCmd{})
	}
	s.focused[j] = focused
	switch {
	case left == dwidget.LeaveNext:
		s.focusStop(gtx, f.Tag(), 1)
	case left == dwidget.LeavePrevious:
		s.focusStop(gtx, f.Tag(), -1)
	case submitted:
		u.submitSearch(gtx, p, viaKey)
	}
	return false
}

// searchPanelKeys handles Tab and Esc on the stops of the panel that are
// not fields, and Enter on Match case (it searches); it reports whether the
// panel closed.
func (u *Window) searchPanelKeys(gtx layout.Context, p paneParts) bool {
	s := &p.tv.search
	for _, tag := range []event.Tag{s.matchCase.Tag(), s.show.Tag(), &s.run.Clickable, &s.clear.Clickable, &s.close.Clickable} {
		for {
			filters := []event.Filter{
				key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift},
				key.Filter{Focus: tag, Name: key.NameEscape}}
			if tag == s.matchCase.Tag() {
				filters = append(filters, key.Filter{Focus: tag, Name: key.NameReturn},
					key.Filter{Focus: tag, Name: key.NameEnter})
			}
			ev, ok := gtx.Event(filters...)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			switch e.Name {
			case key.NameEscape:
				u.closeSearchPanel(p)
				return true
			case key.NameReturn, key.NameEnter:
				u.submitSearch(gtx, p, viaKey)
				continue
			}
			step := 1
			if e.Modifiers&key.ModShift != 0 {
				step = -1
			}
			s.focusStop(gtx, tag, step)
		}
	}
	return false
}
