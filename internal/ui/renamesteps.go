package ui

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// renameStepKind is the kind of a step of the rename panel.
type renameStepKind uint8

const (
	stepPattern renameStepKind = iota // a rename pattern
	stepReplace                       // find and replace
	stepNumber                        // a number in the name
	stepCase                          // upper and lower case
	stepRemove                        // remove characters
	stepInsert                        // insert a text
	stepTrim                          // trim the start and the end
)

// renameStepKinds are the kinds the menu "Add" offers, in its order.
var renameStepKinds = []renameStepKind{stepPattern, stepReplace, stepNumber, stepCase, stepRemove, stepInsert, stepTrim}

// The most controls of one kind a form has.
const (
	maxStepTexts  = 5
	maxStepBoxes  = 3
	maxStepGroups = 2
)

// formGroup is a choice of a form: a label above it (may be empty) and the
// options.
type formGroup struct {
	label   i18n.Msg
	options []i18n.Msg
}

// stepForm describes the form of a kind of step: the labels of its text
// fields, check boxes and choices, each shown in this order.
type stepForm struct {
	label  i18n.Msg // the name of the kind
	texts  []i18n.Msg
	boxes  []i18n.Msg
	groups []formGroup
	// boxAt names for each check box the text field it belongs to: it is
	// drawn on the row of that field and follows it with Tab. Without an
	// entry (or -1) it is in the column of check boxes.
	boxAt []int
}

// besideText is the text field check box j belongs to, -1 for none.
func (f stepForm) besideText(j int) int {
	if j < len(f.boxAt) {
		return f.boxAt[j]
	}
	return -1
}

// replaceScopes label the scopes of a replace step, in the order of
// rename.Scope.
var replaceScopes = []i18n.Msg{"Whole name", "Name only", "Extension only"}

// numberPositions label the positions of a number step, in the order of
// rename.NumberPos.
var numberPositions = []i18n.Msg{"Before name", "After name", "At position", "Replace name"}

// caseNames and caseExts label the modes of a case step for the name and
// the extension, in the order of rename.CaseMode.
var (
	caseNames = []i18n.Msg{"case\x04Keep", "case\x04lower", "case\x04UPPER", "case\x04Words", "case\x04Sentence"}
	caseExts  = caseNames[:3]
)

// The controls of the forms by kind. Number: texts start, step, digits,
// separator, position; box from end; group position. Case: groups of the
// name and of the extension.
var stepForms = [...]stepForm{
	stepPattern: {label: "step\x04Pattern", texts: []i18n.Msg{"Pattern:"}},
	stepReplace: {label: "step\x04Find/Replace", texts: []i18n.Msg{"Find:", "Replace:"},
		boxes: []i18n.Msg{"Regex", "Match case", "First only"}, groups: []formGroup{{options: replaceScopes}}},
	stepNumber: {label: "step\x04Number", texts: []i18n.Msg{"Start:", "Step:", "Digits:", "Separator:", "Position:"},
		boxes: []i18n.Msg{"From end"}, groups: []formGroup{{options: numberPositions}}, boxAt: []int{numAt}},
	stepCase: {label: "step\x04Case", groups: []formGroup{{"Name:", caseNames}, {"Extension:", caseExts}}},
	stepRemove: {label: "step\x04Remove", texts: []i18n.Msg{"Count:", "Position:"},
		boxes: []i18n.Msg{"From end"}, groups: []formGroup{{options: replaceScopes}}, boxAt: []int{charAt}},
	stepInsert: {label: "step\x04Insert", texts: []i18n.Msg{"Text:", "Position:"},
		boxes: []i18n.Msg{"From end"}, groups: []formGroup{{options: replaceScopes}}, boxAt: []int{charAt}},
	stepTrim: {label: "step\x04Trim", texts: []i18n.Msg{"Also:"},
		boxes: []i18n.Msg{"trim\x04Start", "trim\x04End"}, groups: []formGroup{{options: replaceScopes}}},
}

// The text fields of a remove step (count, position), an insert step
// (text, position) and a trim step (more characters).
const (
	charCount = 0
	charText  = 0
	charAt    = 1
	trimChars = 0
)

// The text fields of a number step.
const (
	numStart = iota
	numStep
	numDigits
	numSep
	numAt
)

// renameStep is one step of the pipeline of the rename panel, as plain data
// (a value: copies do not share anything): the texts, check boxes and
// choices of its form.
type renameStep struct {
	kind    renameStepKind
	texts   [maxStepTexts]string
	flags   [maxStepBoxes]bool
	choices [maxStepGroups]int
}

// newRenameStep is a new step of kind: a pattern or find step that changes
// nothing, a number step that puts "1_" before the names, a case step that
// makes extensions lower case, a remove step for the first character, an
// insert step without text and a trim step for white space at both ends.
// The character steps work on the name without the extension.
func newRenameStep(kind renameStepKind) renameStep {
	s := renameStep{kind: kind}
	switch kind {
	case stepPattern:
		s.texts[0] = defaultRenamePattern
	case stepNumber:
		s.texts = [maxStepTexts]string{numStart: "1", numStep: "1", numSep: "_", numAt: "0"}
	case stepCase:
		s.choices = [maxStepGroups]int{int(rename.CaseKeep), int(rename.CaseLower)}
	case stepRemove:
		s.texts[charCount], s.texts[charAt] = "1", "0"
		s.choices[0] = int(rename.ScopeName)
	case stepInsert:
		s.texts[charAt] = "0"
		s.choices[0] = int(rename.ScopeName)
	case stepTrim:
		s.flags = [maxStepBoxes]bool{true, true}
		s.choices[0] = int(rename.ScopeName)
	}
	return s
}

// patternStep is a pattern step with the pattern p.
func patternStep(p string) renameStep {
	s := newRenameStep(stepPattern)
	s.texts[0] = p
	return s
}

// texts are ms in the language of the interface.
func texts(ms []i18n.Msg) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = i18n.T(m)
	}
	return out
}

// form is the form of the kind of the step.
func (s renameStep) form() stepForm { return stepForms[s.kind] }

// label is the name of the kind of the step.
func (s renameStep) label() string { return i18n.T(s.form().label) }

// pattern is the pattern of a pattern step.
func (s renameStep) pattern() string { return s.texts[0] }

// replaceOpts are the options of a replace step.
func (s renameStep) replaceOpts() rename.ReplaceOptions {
	return rename.ReplaceOptions{Regex: s.flags[0], MatchCase: s.flags[1], First: s.flags[2], Scope: rename.Scope(s.choices[0])}
}

// badNumber stands for a text that is no number; NewNumber refuses it
// with the range.
const badNumber = math.MinInt32

// num is the number in text field i, empty if it is empty and badNumber
// if it is no number.
func (s renameStep) num(i int, empty int64) int64 {
	t := strings.TrimSpace(s.texts[i])
	if t == "" {
		return empty
	}
	n, err := strconv.ParseInt(t, 10, 32)
	if err != nil {
		return badNumber
	}
	return n
}

// numberOpts are the options of a number step; an empty start or step is
// no number, empty digits and position are 0.
func (s renameStep) numberOpts() rename.NumberOptions {
	num := s.num
	return rename.NumberOptions{
		Start: num(numStart, badNumber), Step: num(numStep, badNumber), Width: int(num(numDigits, 0)),
		Sep: s.texts[numSep], Pos: rename.NumberPos(s.choices[0]), At: int(num(numAt, 0)), FromEnd: s.flags[0],
	}
}

// removeOpts, insertOpts and trimOpts are the settings of the character
// steps; an empty count or position is 0.
func (s renameStep) removeOpts() rename.Remove {
	return rename.Remove{Count: int(s.num(charCount, 0)), At: int(s.num(charAt, 0)), FromEnd: s.flags[0], Scope: rename.Scope(s.choices[0])}
}

func (s renameStep) insertOpts() rename.Insert {
	return rename.Insert{Text: s.texts[charText], At: int(s.num(charAt, 0)), FromEnd: s.flags[0], Scope: rename.Scope(s.choices[0])}
}

func (s renameStep) trimOpts() rename.Trim {
	return rename.Trim{Chars: s.texts[trimChars], Start: s.flags[0], End: s.flags[1], Scope: rename.Scope(s.choices[0])}
}

// textOff reports whether text field i does not count with the other
// settings: the position of a number step only at a position, its
// separator not there and not in place of the name.
func (s renameStep) textOff(i int) bool {
	if s.kind != stepNumber {
		return false
	}
	pos := rename.NumberPos(s.choices[0])
	switch i {
	case numAt:
		return pos != rename.NumAt
	case numSep:
		return pos == rename.NumAt || pos == rename.NumReplace
	}
	return false
}

// isNumber reports whether text field i takes a number; the others take a
// part of a name.
func (s renameStep) isNumber(i int) bool {
	switch s.kind {
	case stepNumber:
		return i != numSep
	case stepRemove:
		return true
	case stepInsert:
		return i == charAt
	}
	return false
}

// boxOff reports whether check box i does not count with the other
// settings: From end of a number step only at a position.
func (s renameStep) boxOff(i int) bool {
	return s.kind == stepNumber && i == 0 && rename.NumberPos(s.choices[0]) != rename.NumAt
}

// summary is the step in short, for the list of steps; empty reports a
// step that does nothing.
func (s renameStep) summary() (text string, empty bool) {
	switch s.kind {
	case stepReplace:
		return s.replaceSummary()
	case stepNumber:
		n, err := rename.NewNumber(s.numberOpts())
		if err != nil {
			return i18n.ErrText(err), false
		}
		name := i18n.C("sample", "name")
		c := rename.Ctx{Item: rename.Item{Name: name}}
		o := s.numberOpts()
		return i18n.Tf("%s  (start %d, step %d)", n.Apply(&c, name), o.Start, o.Step), false
	case stepCase:
		var parts []string
		if s.choices[0] != int(rename.CaseKeep) {
			parts = append(parts, i18n.Tf("name: %s", i18n.T(caseNames[s.choices[0]])))
		}
		if s.choices[1] != int(rename.CaseKeep) {
			parts = append(parts, i18n.Tf("ext: %s", i18n.T(caseExts[s.choices[1]])))
		}
		if len(parts) == 0 {
			return i18n.T("no change"), true
		}
		return strings.Join(parts, ", "), false
	case stepRemove, stepInsert, stepTrim:
		return s.charsSummary()
	}
	return s.pattern(), false
}

// charsSummary is the summary of a character step: what it does, then
// "from end" and the scope unless it is the name.
func (s renameStep) charsSummary() (text string, empty bool) {
	if _, err := s.build(); err != nil {
		return i18n.ErrText(err), false
	}
	var opts []string
	switch s.kind {
	case stepRemove:
		o := s.removeOpts()
		if o.Count == 0 {
			return i18n.T("nothing"), true
		}
		text = i18n.Tf("%d at %d", o.Count, o.At)
	case stepInsert:
		o := s.insertOpts()
		if o.Text == "" {
			return i18n.C("step", "empty"), true
		}
		text = i18n.Tf("%s at %d", quoteName(o.Text), o.At)
	case stepTrim:
		o := s.trimOpts()
		switch {
		case o.Start && o.End:
			text = i18n.T("start and end")
		case o.Start:
			text = i18n.C("trim", "start")
		case o.End:
			text = i18n.C("trim", "end")
		default:
			return i18n.T("no change"), true
		}
		if o.Chars != "" {
			text = i18n.Tf("%s, also %s", text, quoteName(o.Chars))
		}
	}
	if s.kind != stepTrim && s.flags[0] {
		opts = append(opts, i18n.T("from end"))
	}
	switch rename.Scope(s.choices[0]) {
	case rename.ScopeWhole:
		opts = append(opts, i18n.T("whole name"))
	case rename.ScopeExt:
		opts = append(opts, i18n.T("extension only"))
	}
	if len(opts) > 0 {
		text += "  (" + strings.Join(opts, ", ") + ")"
	}
	return text, false
}

func (s renameStep) replaceSummary() (text string, empty bool) {
	find, repl, o := s.texts[0], s.texts[1], s.replaceOpts()
	if find == "" {
		return i18n.C("step", "empty"), true
	}
	text = quoteName(find) + " → " + quoteName(repl)
	var opts []string
	if o.Regex {
		opts = append(opts, i18n.T("regex"))
	}
	if o.MatchCase {
		opts = append(opts, i18n.C("option", "case"))
	}
	if o.First {
		opts = append(opts, i18n.C("option", "first"))
	}
	switch o.Scope {
	case rename.ScopeName:
		opts = append(opts, i18n.T("name only"))
	case rename.ScopeExt:
		opts = append(opts, i18n.T("extension only"))
	}
	if len(opts) > 0 {
		text += "  (" + strings.Join(opts, ", ") + ")"
	}
	return text, false
}

// build is the step of the rename engine.
func (s renameStep) build() (rename.Step, error) {
	switch s.kind {
	case stepReplace:
		return rename.NewReplace(s.texts[0], s.texts[1], s.replaceOpts())
	case stepNumber:
		return rename.NewNumber(s.numberOpts())
	case stepCase:
		return rename.NewCase(rename.CaseMode(s.choices[0]), rename.CaseMode(s.choices[1]))
	case stepRemove:
		return rename.NewRemove(s.removeOpts())
	case stepInsert:
		return rename.NewInsert(s.insertOpts())
	case stepTrim:
		return rename.NewTrim(s.trimOpts())
	}
	return rename.NewPattern(s.pattern())
}

// patterns are the patterns of the steps, for the history of the field.
func renamePatterns(steps []renameStep) []string {
	var out []string
	for _, s := range steps {
		if s.kind == stepPattern {
			out = append(out, s.pattern())
		}
	}
	return out
}

// buildPipeline builds the steps; bad is the index of the step that does
// not build, else -1.
func buildPipeline(steps []renameStep) (p rename.Pipeline, bad int, err error) {
	for i, s := range steps {
		st, err := s.build()
		if err != nil {
			return nil, i, err
		}
		p = append(p, st)
	}
	return p, -1, nil
}

// The columns of the list of steps.
const (
	stepColNo = iota
	stepColKind
	stepColSettings
)

// stepButtons are the buttons below the list of steps.
type stepButtons struct {
	add, remove, up, down, reset, presets dwidget.Button
}

// stepCell is cell j of step i: a step that does not build in the error
// colour, its error as the settings.
func (r *renamePanel) stepCell(th *theme.Theme, i, j int) dwidget.Cell {
	if i >= len(r.steps) {
		return dwidget.Cell{Color: th.Fg}
	}
	s := r.steps[i]
	settings, empty := s.summary()
	c := th.Fg
	if empty {
		c = th.FgDim
	}
	if i == r.badStep {
		c, settings = th.Error, i18n.ErrText(r.syntax)
	}
	switch j {
	case stepColNo:
		return dwidget.Cell{Text: strconv.Itoa(i + 1), Color: c}
	case stepColKind:
		return dwidget.Cell{Text: s.label(), Color: c}
	}
	return dwidget.Cell{Text: settings, Color: c}
}

// edit notes a change of the steps: the preview is computed again, the
// reason of a failed rename goes.
func (r *renamePanel) edit() {
	r.rev++
	r.reason = nil
}

// selectStep makes step i the one in the form: its texts in the fields,
// its switches and choices in the controls; fields it has not are closed.
func (r *renamePanel) selectStep(i int) {
	i = min(max(i, 0), len(r.steps)-1)
	r.sel = i
	s := r.steps[i]
	n := len(s.form().texts)
	for j := range r.fields {
		if j < n {
			r.fields[j].Set(s.texts[j])
		} else {
			r.fields[j].Close()
		}
	}
	r.fields[0].Complete, r.fields[0].History = false, nil
	if s.kind == stepPattern {
		r.fields[0].Complete, r.fields[0].History = true, r.history
	}
	for j := range r.boxes {
		r.boxes[j].Checked = s.flags[j]
	}
	for j := range r.groups {
		r.groups[j].Value = s.choices[j]
	}
	r.stepList.EnsureVisible(i)
}

// isField reports whether tag is one of the text fields of the form.
func (r *renamePanel) isField(tag event.Tag) bool {
	for j := range r.fields {
		if tag == r.fields[j].Tag() {
			return true
		}
	}
	return false
}

// formStops are the controls of the form of the selected step that count,
// in the order of Tab: the text fields, each followed by the check boxes
// beside it, the other check boxes, the choices.
func (r *renamePanel) formStops() []event.Tag {
	s := r.steps[r.sel]
	f := s.form()
	var stops []event.Tag
	boxes := func(text int) {
		for j := range f.boxes {
			if f.besideText(j) == text && !s.boxOff(j) {
				stops = append(stops, r.boxes[j].Tag())
			}
		}
	}
	for j := range f.texts {
		if !s.textOff(j) {
			stops = append(stops, r.fields[j].Tag())
		}
		boxes(j)
	}
	boxes(-1)
	for j := range f.groups {
		stops = append(stops, r.groups[j].Tag())
	}
	return stops
}

// focusForm gives the first control of the form the focus; a text field
// gets it with its text fully selected.
func (r *renamePanel) focusForm(gtx layout.Context) {
	stops := r.formStops()
	if len(stops) == 0 {
		return
	}
	for j := range r.fields {
		if stops[0] == r.fields[j].Tag() {
			r.fields[j].Set(r.fields[j].Text())
			r.fields[j].Focus()
			return
		}
	}
	gtx.Execute(key.FocusCmd{Tag: stops[0]})
}

// optionEvents handles the check boxes and choices of the form (every
// frame, also those the step has not, so that they can take the focus).
func (r *renamePanel) optionEvents(gtx layout.Context) {
	s := &r.steps[r.sel]
	f := s.form()
	changed := false
	for j := range r.boxes {
		off := j >= len(f.boxes) || s.boxOff(j)
		if r.boxes[j].Update(gtx, off) && !off {
			s.flags[j] = r.boxes[j].Checked
			changed = true
		}
	}
	for j := range r.groups {
		off := j >= len(f.groups)
		n := 1
		if !off {
			n = len(f.groups[j].options)
		}
		if r.groups[j].Update(gtx, n, off) && !off {
			s.choices[j] = r.groups[j].Value
			changed = true
		}
	}
	if changed {
		r.edit()
	}
}

// columnBoxes are the check boxes of the form that belong to no text field.
func (f stepForm) columnBoxes() []int {
	var out []int
	for j := range f.boxes {
		if f.besideText(j) < 0 {
			out = append(out, j)
		}
	}
	return out
}

// layoutFormBox draws check box j of the selected step (gtx: its row).
func (u *Window) layoutFormBox(gtx layout.Context, j int) {
	r := &u.renamePanel
	s := r.steps[r.sel]
	gtx.Constraints.Min = image.Point{}
	r.boxes[j].Layout(gtx, u.th, i18n.T(s.form().boxes[j]), s.boxOff(j))
}

// controlCols is the number of columns right of the text fields: one for
// the check boxes (also those beside a text field, so that they never
// cover a choice), one for each choice.
func (f stepForm) controlCols() int {
	cols := len(f.groups)
	if len(f.boxes) > 0 {
		cols++
	}
	return cols
}

// layoutFormControls draws the check boxes of the form that belong to no
// text field in a column and each choice in a column beside it (gtx: their
// area).
func (u *Window) layoutFormControls(gtx layout.Context) {
	r := &u.renamePanel
	th := u.th
	s := r.steps[r.sel]
	f := s.form()
	rowH := gtx.Dp(th.RowHeight)
	colBoxes := f.columnBoxes()
	cols := f.controlCols()
	if cols == 0 {
		return
	}
	colW := gtx.Constraints.Max.X / cols
	x := 0
	at := func(x, y, w, h int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, h))
		f(g)
		st.Pop()
	}
	if len(f.boxes) > 0 { // the boxes beside text fields are drawn with them
		for row, j := range colBoxes {
			at(x, row*rowH, colW, rowH, func(g layout.Context) { u.layoutFormBox(g, j) })
		}
		x += colW
	}
	for j, grp := range f.groups {
		y := 0
		if grp.label != "" {
			at(x, 0, colW, rowH, func(g layout.Context) { th.Text(g, i18n.T(grp.label), text.Start, th.FgDim) })
			y = rowH
		}
		at(x, y, colW, len(grp.options)*rowH, func(g layout.Context) {
			r.groups[j].Layout(g, th, texts(grp.options), false)
		})
		x += colW
	}
}

// formControlsHeight is the height of the column of check boxes and the
// choices of the form in pixels.
func formControlsHeight(gtx layout.Context, th *theme.Theme, f stepForm) int {
	rows := len(f.columnBoxes())
	for _, g := range f.groups {
		n := len(g.options)
		if g.label != "" {
			n++
		}
		rows = max(rows, n)
	}
	return rows * gtx.Dp(th.RowHeight)
}

// addRenameStep puts a new step of kind behind the selected one; the
// first control of its form gets the focus.
func (u *Window) addRenameStep(kind renameStepKind) {
	r := &u.renamePanel
	if !r.show {
		return
	}
	r.steps = slices.Insert(r.steps, r.sel+1, newRenameStep(kind))
	r.edit()
	r.selectStep(r.sel + 1)
	r.after = nil
	r.focusReq = true
	u.invalidate()
}

// removeRenameStep removes the selected step; the last one stays.
func (r *renamePanel) removeStep() {
	if len(r.steps) < 2 {
		return
	}
	r.steps = slices.Delete(r.steps, r.sel, r.sel+1)
	r.edit()
	r.selectStep(min(r.sel, len(r.steps)-1))
}

// moveStep moves the selected step by d (±1) within the list.
func (r *renamePanel) moveStep(d int) {
	j := r.sel + d
	if j < 0 || j >= len(r.steps) {
		return
	}
	r.steps[r.sel], r.steps[j] = r.steps[j], r.steps[r.sel]
	r.edit()
	r.sel = j
	r.stepList.EnsureVisible(j)
}

// resetSteps leaves one pattern step that changes nothing.
func (r *renamePanel) resetSteps() {
	r.steps = []renameStep{newRenameStep(stepPattern)}
	r.edit()
	r.selectStep(0)
}

// stepMenu opens the menu of the kinds of steps below the button Add;
// back gets the focus if the menu closes without a choice.
func (u *Window) stepMenu(back event.Tag) {
	r := &u.renamePanel
	var b menuBuilder
	for _, k := range renameStepKinds {
		b.add(dwidget.MenuItem{Label: newRenameStep(k).label()}, func(layout.Context) { u.addRenameStep(k) })
	}
	b.pre = 1
	if u.openMenu(&b, r.origin.Add(r.addAt)) != nil {
		r.after = back
	}
}

// stepButtonsEnabled reports which buttons below the list of steps can be
// pressed.
func (r *renamePanel) stepButtonsEnabled() (remove, up, down bool) {
	return len(r.steps) > 1, r.sel > 0, r.sel < len(r.steps)-1
}

// stepButtonStops are the buttons below the list of steps that Tab goes
// through: those that can be pressed.
func (r *renamePanel) stepButtonStops() []event.Tag {
	remove, up, down := r.stepButtonsEnabled()
	stops := []event.Tag{&r.stepBtns.add.Clickable}
	for _, b := range []struct {
		c  *dwidget.Button
		on bool
	}{{&r.stepBtns.remove, remove}, {&r.stepBtns.up, up}, {&r.stepBtns.down, down}, {&r.stepBtns.reset, true}, {&r.stepBtns.presets, true}} {
		if b.on {
			stops = append(stops, &b.c.Clickable)
		}
	}
	return stops
}

// stepListKeys are the keys of the list of steps besides Tab and Esc.
var stepListKeys = []key.Filter{
	{Name: key.NameUpArrow, Optional: key.ModAlt},
	{Name: key.NameDownArrow, Optional: key.ModAlt},
	{Name: key.NameHome},
	{Name: key.NameEnd},
	{Name: key.NameInsert},
	{Name: key.NameDeleteForward},
}

// stepListKey handles key e in the list of steps.
func (u *Window) stepListKey(e key.Event) {
	r := &u.renamePanel
	alt := e.Modifiers&key.ModAlt != 0
	switch {
	case e.Name == key.NameUpArrow && alt:
		r.moveStep(-1)
	case e.Name == key.NameDownArrow && alt:
		r.moveStep(1)
	case e.Name == key.NameUpArrow:
		r.selectStep(r.sel - 1)
	case e.Name == key.NameDownArrow:
		r.selectStep(r.sel + 1)
	case e.Name == key.NameHome:
		r.selectStep(0)
	case e.Name == key.NameEnd:
		r.selectStep(len(r.steps) - 1)
	case e.Name == key.NameInsert:
		u.stepMenu(r.stepList.Tag())
	case e.Name == key.NameDeleteForward:
		r.removeStep()
	}
}

// stepButtonClicks handles the buttons below the list of steps; a button
// with the focus that can no longer be pressed hands it to the list.
func (u *Window) stepButtonClicks(gtx layout.Context) {
	r := &u.renamePanel
	b := &r.stepBtns
	if b.add.Clicked(gtx) {
		u.openFrom(&b.add, func() { u.stepMenu(&b.add.Clickable) })
	}
	if b.remove.Clicked(gtx) {
		r.removeStep()
	}
	if b.up.Clicked(gtx) {
		r.moveStep(-1)
	}
	if b.down.Clicked(gtx) {
		r.moveStep(1)
	}
	if b.reset.Clicked(gtx) {
		r.resetSteps()
	}
	if b.presets.Clicked(gtx) {
		u.openFrom(&b.presets, func() { u.renamePresetsMenu(&b.presets.Clickable) })
	}
	remove, up, down := r.stepButtonsEnabled()
	for _, c := range []struct {
		c  *dwidget.Button
		on bool
	}{{&b.remove, remove}, {&b.up, up}, {&b.down, down}} {
		if !c.on && gtx.Focused(&c.c.Clickable) {
			gtx.Execute(key.FocusCmd{Tag: r.stepList.Tag()})
		}
	}
}

// layoutStepButtons draws the buttons below the list of steps at the left
// of the row (gtx: the row); addAt becomes the place of the menu Add.
func (u *Window) layoutStepButtons(gtx layout.Context, panelAt image.Point) {
	r := &u.renamePanel
	th := u.th
	b := &r.stepBtns
	remove, up, down := r.stepButtonsEnabled()
	h := gtx.Constraints.Max.Y
	pad := gtx.Dp(th.Pad)
	gap := gtx.Dp(4)
	x := 0
	for _, it := range []struct {
		c     *dwidget.Button
		label string
		on    bool
	}{{&b.add, i18n.T("Add ▾"), true}, {&b.remove, i18n.T("Remove"), remove}, {&b.up, i18n.C("order", "Up"), up},
		{&b.down, i18n.C("order", "Down"), down}, {&b.reset, i18n.T("Reset"), true}, {&b.presets, i18n.T("Presets ▾"), true}} {
		w := max(th.TextWidth(gtx, it.label)+2*pad, gtx.Dp(64))
		switch it.c {
		case &b.add:
			r.addAt = panelAt.Add(image.Pt(x, h))
		case &b.presets:
			r.presetsAt = panelAt.Add(image.Pt(x, h))
		}
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, h))
		u.markOpen(it.c)
		focusButton(g, th, it.c, it.label, it.on)
		st.Pop()
		x += w + gap
	}
}

// closeButton draws the × that closes a panel, filling the constraints;
// focused draws it as hovered.
func closeButton(gtx layout.Context, th *theme.Theme, c *dwidget.Button, focused bool) layout.Dimensions {
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		sz := gtx.Constraints.Max
		hot, pressed := c.Look(true)
		theme.ButtonFill(gtx, th, hot || focused, pressed, sz)
		if !dwidget.UIIcon(gtx, th, uiicons.TabClose, th.Fg, gtx.Dp(th.UIIcon)) {
			th.Text(gtx, "×", text.Middle, th.Fg)
		}
		return layout.Dimensions{Size: sz}
	})
}

// focusButton is a button of a panel that Tab reaches: framed in the
// accent colour while it has the focus, dimmed and inert while disabled.
func focusButton(gtx layout.Context, th *theme.Theme, c *dwidget.Button, label string, enabled bool) layout.Dimensions {
	sz := gtx.Constraints.Max
	draw := func(gtx layout.Context) layout.Dimensions {
		fg, frame := th.Fg, th.Border
		hot, pressed := c.Look(enabled)
		bg := theme.ButtonBg(th, th.Bg, hot, pressed)
		if !enabled {
			fg = th.FgDim
		}
		if enabled && gtx.Focused(&c.Clickable) {
			frame = th.Accent
		}
		theme.Fill(gtx, bg, sz)
		theme.Frame(gtx, frame, sz, gtx.Dp(1))
		th.Text(gtx, label, text.Middle, fg)
		return layout.Dimensions{Size: sz}
	}
	if !enabled {
		return draw(gtx)
	}
	return c.Layout(gtx, draw)
}
