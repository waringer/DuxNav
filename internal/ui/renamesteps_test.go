package ui

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// tabTo presses Tab until tag has the focus.
func (d *uiDriver) tabTo(tag any) {
	d.t.Helper()
	for range 20 {
		if d.focusedOn(tag) {
			return
		}
		d.key(key.NameTab, 0)
		d.settleFocus()
	}
	d.t.Fatalf("Tab does not reach %T", tag)
}

// addPatternStep adds a pattern step with Ins in the list of steps and
// gives it the pattern s.
func (d *uiDriver) addPatternStep(s string) {
	d.t.Helper()
	r := &d.u.renamePanel
	d.tabTo(r.stepList.Tag())
	n := len(r.steps)
	d.key(key.NameInsert, 0)
	d.frame()
	if !d.u.menu.IsOpen() {
		d.t.Fatal("Ins did not open the menu Add")
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if len(r.steps) != n+1 || !d.focusedOn(r.fields[0].Tag()) {
		d.t.Fatalf("after Add: %d steps, field focused %v", len(r.steps), d.focusedOn(r.fields[0].Tag()))
	}
	d.setPattern(s)
}

func stepPatterns(r *renamePanel) []string { return renamePatterns(r.steps) }

// TestRenameStepsChain: a second step sees the name of the first; Alt+↑
// in the list of steps swaps them and the preview follows.
func TestRenameStepsChain(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt", "b.txt"}, []string{"a.txt", "b.txt"})
	r := &d.u.renamePanel
	d.setPattern("{name}_x{ext}")
	d.addPatternStep("{counter}{ext}")
	if r.sel != 1 || !slices.Equal(stepPatterns(r), []string{"{name}_x{ext}", "{counter}{ext}"}) {
		t.Fatalf("sel %d, steps %v", r.sel, stepPatterns(r))
	}
	if got, want := newNames(r), []string{"1.txt", "2.txt"}; !slices.Equal(got, want) {
		t.Fatalf("chain: %v, want %v", got, want)
	}
	d.addPatternStep("z_{name}{ext}")
	if got, want := newNames(r), []string{"z_1.txt", "z_2.txt"}; !slices.Equal(got, want) {
		t.Fatalf("three steps: %v, want %v", got, want)
	}
	d.tabTo(r.stepList.Tag())
	d.key(key.NameUpArrow, key.ModAlt)
	d.waitFor("preview after the move", r.previewed)
	if r.sel != 1 || !slices.Equal(stepPatterns(r), []string{"{name}_x{ext}", "z_{name}{ext}", "{counter}{ext}"}) {
		t.Fatalf("Alt+Up: sel %d, steps %v", r.sel, stepPatterns(r))
	}
	if got, want := newNames(r), []string{"1.txt", "2.txt"}; !slices.Equal(got, want) || !r.ready() {
		t.Fatalf("after the move: %v, want %v (ready %v)", got, want, r.ready())
	}
	d.key(key.NameDownArrow, key.ModAlt)
	d.key(key.NameDownArrow, key.ModAlt) // at the end: stays
	d.waitFor("preview", r.previewed)
	if r.sel != 2 || stepPatterns(r)[2] != "z_{name}{ext}" {
		t.Fatalf("Alt+Down: sel %d, steps %v", r.sel, stepPatterns(r))
	}
}

// TestRenameStepsRemove: Del removes the selected step, the last one
// stays; the buttons are off at the edges.
func TestRenameStepsRemove(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	r := &d.u.renamePanel
	if remove, up, down := r.stepButtonsEnabled(); remove || up || down {
		t.Fatalf("one step: remove %v, up %v, down %v", remove, up, down)
	}
	d.setPattern("p{ext}")
	d.addPatternStep("q_{name}{ext}")
	if remove, up, down := r.stepButtonsEnabled(); !remove || !up || down {
		t.Fatalf("second of two: remove %v, up %v, down %v", remove, up, down)
	}
	d.tabTo(r.stepList.Tag())
	d.key(key.NameDeleteForward, 0)
	d.waitFor("preview", r.previewed)
	if !slices.Equal(stepPatterns(r), []string{"p{ext}"}) || r.sel != 0 || r.fields[0].Text() != "p{ext}" {
		t.Fatalf("after Del: steps %v, sel %d, field %q", stepPatterns(r), r.sel, r.fields[0].Text())
	}
	if newNames(r)[0] != "p.txt" {
		t.Fatalf("preview %v", newNames(r))
	}
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if len(r.steps) != 1 {
		t.Fatal("the last step was removed")
	}
}

// TestRenameStepsError: a syntax error in step 2 colours its row, names
// the step in the status and blocks the rename.
func TestRenameStepsError(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	r := &d.u.renamePanel
	d.setPattern("p{ext}")
	d.addPatternStep("{bogus}")
	if c := r.stepCell(d.u.th, 1, stepColSettings); c.Color != d.u.th.Error || !strings.HasPrefix(c.Text, "Step 2: ") {
		t.Fatalf("bad step cell %+v", c)
	}
	if c := r.stepCell(d.u.th, 0, stepColSettings); c.Color != d.u.th.Fg || c.Text != "p{ext}" {
		t.Fatalf("good step cell %+v", c)
	}
	d.frame()
	if !strings.HasPrefix(r.fields[0].Hint, "Step 2: column 1") || r.ready() {
		t.Fatalf("hint %q, ready %v", r.fields[0].Hint, r.ready())
	}
	d.setPattern("q{ext}")
	if r.badStep != -1 || r.stepCell(d.u.th, 1, stepColSettings).Color == d.u.th.Error || !r.ready() {
		t.Fatalf("fixed: bad step %d, ready %v", r.badStep, r.ready())
	}
}

// TestRenameStepsSelect: ↑ ↓ Home End in the list of steps load the step
// into the field; typing changes only that step.
func TestRenameStepsSelect(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	r := &d.u.renamePanel
	d.setPattern("one{ext}")
	d.addPatternStep("two_{name}{ext}")
	d.addPatternStep("three_{name}{ext}")
	d.tabTo(r.stepList.Tag())
	for _, c := range []struct {
		k    key.Name
		sel  int
		text string
	}{{key.NameHome, 0, "one{ext}"}, {key.NameDownArrow, 1, "two_{name}{ext}"}, {key.NameEnd, 2, "three_{name}{ext}"}, {key.NameUpArrow, 1, "two_{name}{ext}"}} {
		d.key(c.k, 0)
		d.frame()
		if r.sel != c.sel || r.fields[0].Text() != c.text {
			t.Fatalf("%s: sel %d, field %q", c.k, r.sel, r.fields[0].Text())
		}
	}
	d.tabTo(r.fields[0].Tag())
	d.setPattern("2_{name}{ext}")
	if want := []string{"one{ext}", "2_{name}{ext}", "three_{name}{ext}"}; !slices.Equal(stepPatterns(r), want) {
		t.Fatalf("steps %v, want %v", stepPatterns(r), want)
	}
	if newNames(r)[0] != "three_2_one.txt" {
		t.Fatalf("preview %v", newNames(r))
	}
}

// TestRenameStepsRemember: the panel opens again with the steps of the
// last rename; Reset leaves one step; PATTERN= gives one step.
func TestRenameStepsRemember(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt", "keep.md"}, []string{"a.txt"})
	r := &d.u.renamePanel
	l := d.u.lister()
	d.setPattern("{name}_1{ext}")
	d.addPatternStep("x_{name}{ext}")
	d.key(key.NameReturn, 0)
	d.waitFor("renamed", func() bool { return exists(l.Join("x_a_1.txt")) && len(d.u.jobs.follow) == 0 })
	if !slices.Contains(r.history, "{name}_1{ext}") || !slices.Contains(r.history, "x_{name}{ext}") {
		t.Fatalf("history %v", r.history)
	}
	d.settleFocus()
	d.key(key.NameF2, key.ModShift)
	d.settleFocus()
	if want := []string{"{name}_1{ext}", "x_{name}{ext}"}; !r.show || !slices.Equal(stepPatterns(r), want) || r.sel != 0 {
		t.Fatalf("again: shown %v, steps %v, sel %d", r.show, stepPatterns(r), r.sel)
	}
	if !d.focusedOn(r.fields[0].Tag()) || r.fields[0].Text() != "{name}_1{ext}" {
		t.Fatalf("field focused %v, text %q", d.focusedOn(r.fields[0].Tag()), r.fields[0].Text())
	}
	d.tabTo(&r.stepBtns.reset.Clickable)
	d.key(key.NameSpace, 0)
	d.waitFor("preview", r.previewed)
	if !slices.Equal(stepPatterns(r), []string{defaultRenamePattern}) || r.fields[0].Text() != defaultRenamePattern {
		t.Fatalf("after Reset: steps %v, field %q", stepPatterns(r), r.fields[0].Text())
	}
	d.key(key.NameEscape, 0)
	d.frame()
	d.runLine(`Rename PANEL PATTERN="z{ext}"`)
	if !r.show || !slices.Equal(stepPatterns(r), []string{"z{ext}"}) {
		t.Fatalf("PATTERN=: shown %v, steps %v", r.show, stepPatterns(r))
	}
}

// TestRenameStepsReturns: a rolled back rename brings the panel back with
// all its steps.
func TestRenameStepsReturns(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt", "b.txt"}, []string{"a.txt", "b.txt"})
	r := &d.u.renamePanel
	l := d.u.lister()
	d.setPattern("{name}_1{ext}")
	d.addPatternStep("x_{name}{ext}")
	if err := testtemp.Remove(l.Join("b.txt")); err != nil {
		t.Fatal(err)
	}
	d.key(key.NameReturn, 0)
	d.waitFor("question", func() bool { return d.tq().IsOpen() && d.tq().Title == "Cannot rename" })
	d.key(key.NameEscape, 0) // Roll back
	d.waitFor("panel back", func() bool { return r.show && len(d.u.jobs.follow) == 0 })
	if want := []string{"{name}_1{ext}", "x_{name}{ext}"}; !slices.Equal(stepPatterns(r), want) {
		t.Fatalf("steps %v, want %v", stepPatterns(r), want)
	}
	if !strings.Contains(errStr(r.reason), "nothing was renamed") {
		t.Fatalf("reason %q", r.reason)
	}
}

// TestRenameStepsMenuEsc: Esc closes the menu Add first, the list of
// steps keeps the focus; the next Esc closes the panel.
func TestRenameStepsMenuEsc(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	r := &d.u.renamePanel
	d.tabTo(r.stepList.Tag())
	d.key(key.NameInsert, 0)
	d.frame()
	if !d.u.menu.IsOpen() {
		t.Fatal("Ins did not open the menu")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if d.u.menu.IsOpen() || !r.show || len(r.steps) != 1 || !d.focusedOn(r.stepList.Tag()) {
		t.Fatalf("first Esc: menu %v, shown %v, %d steps, list focused %v",
			d.u.menu.IsOpen(), r.show, len(r.steps), d.focusedOn(r.stepList.Tag()))
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if r.show {
		t.Fatal("second Esc did not close the panel")
	}
}

// TestRenameStepsButtonFocus: Up moves the step; at the top it turns off
// and hands the focus to the list of steps.
func TestRenameStepsButtonFocus(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	r := &d.u.renamePanel
	d.setPattern("p{ext}")
	d.addPatternStep("q_{name}{ext}")
	d.tabTo(&r.stepBtns.up.Clickable)
	d.key(key.NameSpace, 0)
	d.settleFocus()
	if r.sel != 0 || stepPatterns(r)[0] != "q_{name}{ext}" || !d.focusedOn(r.stepList.Tag()) {
		t.Fatalf("after Up: sel %d, steps %v, list focused %v", r.sel, stepPatterns(r), d.focusedOn(r.stepList.Tag()))
	}
}

// addReplaceStep adds a find/replace step with Ins and the second item of
// the menu Add; its field Find gets the focus.
func (d *uiDriver) addReplaceStep() {
	d.t.Helper()
	r := &d.u.renamePanel
	d.tabTo(r.stepList.Tag())
	d.key(key.NameInsert, 0)
	d.frame()
	d.key(key.NameDownArrow, 0)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if s := r.steps[r.sel]; s.kind != stepReplace || !d.focusedOn(r.fields[0].Tag()) {
		d.t.Fatalf("after Add: kind %d, Find focused %v", s.kind, d.focusedOn(r.fields[0].Tag()))
	}
}

// setReplace types s over the field Replace and waits for the preview.
func (d *uiDriver) setReplace(s string) {
	d.t.Helper()
	r := &d.u.renamePanel
	d.tabTo(r.fields[1].Tag())
	d.selectAllField()
	d.typeText(s)
	d.waitFor("preview of replace "+s, func() bool { return r.fields[1].Text() == s && r.previewed() })
}

// TestRenameReplaceForm: a find/replace step after a pattern step; an
// empty Find does nothing; Find and Replace change the preview; the
// switches go into the step; Tab goes through the whole form.
func TestRenameReplaceForm(t *testing.T) {
	d := renamePanelDriver(t, []string{"a_b_c.TXT", "d.txt"}, []string{"a_b_c.TXT", "d.txt"})
	r := &d.u.renamePanel
	d.setPattern("{name}_x{ext}")
	d.addReplaceStep()
	if text, empty := r.steps[1].summary(); !empty || text != "empty" || r.stepCell(d.u.th, 1, stepColSettings).Color != d.u.th.FgDim {
		t.Fatalf("empty step: %q %v", text, empty)
	}
	d.setPattern("_") // Find
	d.setReplace(" ")
	if got, want := newNames(r), []string{"a b c x.TXT", "d x.txt"}; !slices.Equal(got, want) {
		t.Fatalf("replace: %v, want %v", got, want)
	}
	if text, _ := r.steps[1].summary(); text != `"_" → " "` {
		t.Fatalf("summary %q", text)
	}
	// Tab: Replace → Regex → Match case → First only → Apply to → preview.
	for _, want := range []any{r.boxes[0].Tag(), r.boxes[1].Tag(), r.boxes[2].Tag(), r.groups[0].Tag(), r.list.Tag()} {
		d.key(key.NameTab, 0)
		d.settleFocus()
		if !d.focusedOn(want) {
			t.Fatalf("Tab: focus not on %T", want)
		}
	}
	d.tabTo(r.boxes[2].Tag())
	d.key(key.NameSpace, 0)
	d.waitFor("preview", func() bool { return r.steps[1].replaceOpts().First && r.previewed() })
	if got, want := newNames(r), []string{"a b_c_x.TXT", "d x.txt"}; !slices.Equal(got, want) {
		t.Fatalf("first only: %v, want %v", got, want)
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.key(key.NameDownArrow, 0) // Name only
	d.waitFor("preview", func() bool { return r.steps[1].replaceOpts().Scope == rename.ScopeName && r.previewed() })
	if text, _ := r.steps[1].summary(); text != `"_" → " "  (first, name only)` {
		t.Fatalf("summary %q", text)
	}
	if !r.ready() {
		t.Fatal("not ready")
	}
}

// TestRenameReplaceRegex: Regex with groups; an invalid expression is the
// error of its step and blocks; case matters only with Match case.
func TestRenameReplaceRegex(t *testing.T) {
	d := renamePanelDriver(t, []string{"12-ab.txt"}, []string{"12-ab.txt"})
	r := &d.u.renamePanel
	d.addReplaceStep()
	d.tabTo(r.boxes[0].Tag())
	d.key(key.NameSpace, 0)
	d.frame()
	d.tabTo(r.fields[0].Tag())
	d.setPattern(`(\d+)-(\w+)`)
	d.setReplace("$2-$1")
	if got := newNames(r); got[0] != "ab-12.txt" {
		t.Fatalf("groups: %v", got)
	}
	d.tabTo(r.fields[0].Tag())
	d.setPattern("(")
	d.frame()
	if r.ready() || r.badStep != 1 || !strings.HasPrefix(r.fields[1].Hint, "Step 2: regex: ") || r.fields[0].Hint != "" {
		t.Fatalf("invalid: ready %v, bad %d, hints %q / %q", r.ready(), r.badStep, r.fields[0].Hint, r.fields[1].Hint)
	}
	d.setPattern("AB")
	d.setReplace("x")
	if got := newNames(r); got[0] != "12-x.txt" {
		t.Fatalf("ignore case: %v", got)
	}
	d.tabTo(r.boxes[1].Tag())
	d.key(key.NameSpace, 0)
	d.waitFor("preview", func() bool { return r.steps[1].replaceOpts().MatchCase && r.previewed() })
	if got := newNames(r); got[0] != "12-ab.txt" {
		t.Fatalf("match case: %v", got)
	}
}

// TestRenameReplaceSelect: choosing a step loads its form: a pattern step
// shows only its field, a replace step its texts and switches.
func TestRenameReplaceSelect(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	r := &d.u.renamePanel
	d.setPattern("p_{name}{ext}")
	d.addReplaceStep()
	d.setPattern("p")
	d.setReplace("q")
	d.tabTo(r.boxes[0].Tag())
	d.key(key.NameSpace, 0)
	d.frame()
	d.tabTo(r.stepList.Tag())
	d.key(key.NameUpArrow, 0)
	d.frame()
	if r.fields[0].Text() != "p_{name}{ext}" || r.fields[1].Open || slices.Contains(r.formStops(), r.fields[1].Tag()) {
		t.Fatalf("pattern step: field %q, Replace open %v", r.fields[0].Text(), r.fields[1].Open)
	}
	if r.fields[0].LabelWidth != 0 || r.rowGap != 0 {
		t.Fatalf("pattern step: label width %d, gap %d", r.fields[0].LabelWidth, r.rowGap)
	}
	r.boxes[0].Checked = false // shown state only; the step keeps its own
	d.key(key.NameDownArrow, 0)
	d.frame()
	if r.fields[0].Text() != "p" || r.fields[1].Text() != "q" || !r.boxes[0].Checked {
		t.Fatalf("replace step: find %q, replace %q, regex %v", r.fields[0].Text(), r.fields[1].Text(), r.boxes[0].Checked)
	}
	// Find and Replace start in line, with a gap between the rows.
	if r.fields[0].FieldX() != r.fields[1].FieldX() || r.fields[0].FieldX() == 0 || r.rowGap <= 0 {
		t.Fatalf("form: fields at %d / %d, gap %d", r.fields[0].FieldX(), r.fields[1].FieldX(), r.rowGap)
	}
	if !slices.Equal(stepPatterns(r), []string{"p_{name}{ext}"}) {
		t.Fatalf("patterns %v", stepPatterns(r))
	}
}

// addStepOf adds a step of kind with Ins and the menu Add behind the
// selected one; the first control of its form gets the focus.
func (d *uiDriver) addStepOf(kind renameStepKind) {
	d.t.Helper()
	r := &d.u.renamePanel
	d.tabTo(r.stepList.Tag())
	d.key(key.NameInsert, 0)
	d.frame()
	for range slices.Index(renameStepKinds, kind) {
		d.key(key.NameDownArrow, 0)
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if s := r.steps[r.sel]; s.kind != kind || !d.focusedOn(r.formStops()[0]) {
		d.t.Fatalf("after Add: kind %d, first control focused %v", s.kind, d.focusedOn(r.formStops()[0]))
	}
}

// setStepText types s over text field j of the form and waits for the
// preview.
func (d *uiDriver) setStepText(j int, s string) {
	d.t.Helper()
	r := &d.u.renamePanel
	d.tabTo(r.fields[j].Tag())
	d.selectAllField()
	d.typeText(s)
	d.waitFor("preview of "+s, func() bool { return r.fields[j].Text() == s && r.previewed() })
}

// chooseStep presses key on choice j of the form and waits for the
// preview.
func (d *uiDriver) chooseStep(j int, name key.Name) {
	d.t.Helper()
	r := &d.u.renamePanel
	d.tabTo(r.groups[j].Tag())
	d.key(name, 0)
	d.waitFor("preview", r.previewed)
}

// TestRenameNumber: a number step before the name, with digits, after the
// name, at a position (from the end) and in place of the name; Position
// and From end count only at a position; a text that is no number is the
// error of the step.
func TestRenameNumber(t *testing.T) {
	d := renamePanelDriver(t, []string{"abc.txt", "def.txt"}, []string{"abc.txt", "def.txt"})
	r := &d.u.renamePanel
	d.addStepOf(stepNumber)
	if !d.focusedOn(r.fields[numStart].Tag()) {
		t.Fatal("Start not focused")
	}
	d.waitFor("preview", r.previewed)
	check := func(what string, want ...string) {
		t.Helper()
		if got := newNames(r); !slices.Equal(got, want) {
			t.Fatalf("%s: %v, want %v", what, got, want)
		}
	}
	check("default", "1_abc.txt", "2_def.txt")
	if stops := r.formStops(); slices.Contains(stops, r.fields[numAt].Tag()) || slices.Contains(stops, r.boxes[0].Tag()) ||
		!slices.Contains(stops, r.fields[numSep].Tag()) {
		t.Fatal("Position, From end and Separator: wrong stops before the name")
	}
	d.setStepText(numDigits, "3")
	check("digits", "001_abc.txt", "002_def.txt")
	d.chooseStep(0, key.NameDownArrow) // After name
	check("after", "abc_001.txt", "def_002.txt")
	if text, _ := r.steps[1].summary(); text != "name_001  (start 1, step 1)" {
		t.Fatalf("summary %q", text)
	}
	d.chooseStep(0, key.NameDownArrow) // At position
	if stops := r.formStops(); !slices.Contains(stops, r.fields[numAt].Tag()) || !slices.Contains(stops, r.boxes[0].Tag()) ||
		slices.Contains(stops, r.fields[numSep].Tag()) {
		t.Fatal("Position, From end and Separator: wrong stops at a position")
	}
	// From end follows Position with Tab and is on its row.
	if stops := r.formStops(); slices.Index(stops, r.boxes[0].Tag()) != slices.Index(stops, r.fields[numAt].Tag())+1 {
		t.Fatal("From end does not follow Position")
	}
	d.frame() // Off follows in the next layout
	if r.fields[numAt].Off || !r.fields[numSep].Off {
		t.Fatalf("off: position %v, separator %v", r.fields[numAt].Off, r.fields[numSep].Off)
	}
	if r.boxRow[0] != r.fieldRow[numAt] || r.fieldRow[numAt] == r.fieldRow[numStart] {
		t.Fatalf("From end at %d, Position at %d, Start at %d", r.boxRow[0], r.fieldRow[numAt], r.fieldRow[numStart])
	}
	d.setStepText(numAt, "1")
	check("at", "a001bc.txt", "d002ef.txt")
	d.tabTo(r.boxes[0].Tag())
	d.key(key.NameSpace, 0)
	d.waitFor("preview", func() bool { return r.steps[1].flags[0] && r.previewed() })
	check("from end", "ab001c.txt", "de002f.txt")
	d.chooseStep(0, key.NameDownArrow) // Replace name
	check("replace", "001.txt", "002.txt")
	d.setStepText(numStart, "x")
	d.frame()
	if r.ready() || r.badStep != 1 || !strings.HasPrefix(r.fields[numAt].Hint, "Step 2: start must be a number from -1000000000 to") {
		t.Fatalf("invalid: ready %v, bad %d, hint %q", r.ready(), r.badStep, r.fields[numAt].Hint)
	}
	if c := r.stepCell(d.u.th, 1, stepColSettings); c.Color != d.u.th.Error {
		t.Fatal("bad step not in the error colour")
	}
	d.setStepText(numStart, "10")
	check("start", "010.txt", "011.txt")
	// Counting down, also below 0.
	d.setStepText(numStep, "-10")
	check("down", "010.txt", "000.txt")
	d.setStepText(numStart, "5")
	check("negative", "005.txt", "-005.txt")
	d.setStepText(numStep, "0")
	if r.ready() || !strings.Contains(r.fields[numAt].Hint, "other than 0") {
		t.Fatalf("step 0: ready %v, hint %q", r.ready(), r.fields[numAt].Hint)
	}
}

// TestRenameCase: a case step starts with lower case extensions and the
// focus on its first choice; Words and Sentence change the name; Keep for
// both does nothing.
func TestRenameCase(t *testing.T) {
	d := renamePanelDriver(t, []string{"my_file-name (draft).TXT"}, []string{"my_file-name (draft).TXT"})
	r := &d.u.renamePanel
	d.addStepOf(stepCase)
	if !d.focusedOn(r.groups[0].Tag()) {
		t.Fatal("choice Name not focused")
	}
	d.waitFor("preview", r.previewed)
	check := func(what, want string) {
		t.Helper()
		if got := newNames(r); len(got) != 1 || got[0] != want {
			t.Fatalf("%s: %v, want %q", what, got, want)
		}
	}
	check("default", "my_file-name (draft).txt")
	if text, empty := r.steps[1].summary(); text != "ext: lower" || empty {
		t.Fatalf("summary %q", text)
	}
	d.chooseStep(0, key.NameEnd) // Sentence
	check("sentence", "My_file-name (draft).txt")
	d.chooseStep(0, key.NameUpArrow) // Words
	check("words", "My_File-Name (Draft).txt")
	if text, _ := r.steps[1].summary(); text != "name: Words, ext: lower" {
		t.Fatalf("summary %q", text)
	}
	// Tab: Name → Extension → preview.
	d.tabTo(r.groups[0].Tag())
	for _, want := range []any{r.groups[1].Tag(), r.list.Tag()} {
		d.key(key.NameTab, 0)
		d.settleFocus()
		if !d.focusedOn(want) {
			t.Fatalf("Tab: focus not on %T", want)
		}
	}
	d.chooseStep(1, key.NameEnd) // UPPER
	check("upper", "My_File-Name (Draft).TXT")
	d.chooseStep(0, key.NameHome)
	d.chooseStep(1, key.NameHome)
	if text, empty := r.steps[1].summary(); text != "no change" || !empty || r.ready() {
		t.Fatalf("keep: summary %q %v, ready %v", text, empty, r.ready())
	}
	if c := r.stepCell(d.u.th, 1, stepColSettings); c.Color != d.u.th.FgDim {
		t.Fatal("no change not dimmed")
	}
}

// TestRenameNumberCase: pattern, number and case steps chain; swapping
// them changes the preview; choosing a step loads its form; Shift+F2 after
// the rename brings all steps back.
func TestRenameNumberCase(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.TXT", "keep.md"}, []string{"a.TXT"})
	r := &d.u.renamePanel
	l := d.u.lister()
	d.setPattern("x{name}{ext}")
	d.addStepOf(stepNumber)
	d.setStepText(numSep, "-")
	d.addStepOf(stepCase)
	d.chooseStep(0, key.NameDownArrow) // lower → after the number: 1-xa.txt
	d.chooseStep(0, key.NameDownArrow) // UPPER
	if got := newNames(r); got[0] != "1-XA.txt" {
		t.Fatalf("chain: %v", got)
	}
	d.tabTo(r.stepList.Tag())
	d.key(key.NameUpArrow, key.ModAlt) // case before the number
	d.waitFor("preview", r.previewed)
	if r.sel != 1 || newNames(r)[0] != "1-XA.txt" {
		t.Fatalf("swapped: sel %d, %v", r.sel, newNames(r))
	}
	d.key(key.NameUpArrow, key.ModAlt) // case first, then the pattern adds x
	d.waitFor("preview", r.previewed)
	if newNames(r)[0] != "1-xA.txt" {
		t.Fatalf("case first: %v", newNames(r))
	}
	d.key(key.NameEnd, 0) // the number step
	d.frame()
	if r.fields[numSep].Text() != "-" || r.fields[numStart].Text() != "1" || r.groups[0].Value != int(rename.NumBefore) {
		t.Fatalf("number form: sep %q, start %q, position %d", r.fields[numSep].Text(), r.fields[numStart].Text(), r.groups[0].Value)
	}
	d.key(key.NameHome, 0) // the case step
	d.frame()
	if r.fields[0].Open || r.groups[0].Value != int(rename.CaseUpper) || r.groups[1].Value != int(rename.CaseLower) {
		t.Fatalf("case form: field open %v, name %d, ext %d", r.fields[0].Open, r.groups[0].Value, r.groups[1].Value)
	}
	want := slices.Clone(r.steps)
	d.tabTo(&r.btn.Clickable)
	d.key(key.NameReturn, 0)
	d.waitFor("renamed", func() bool { return exists(l.Join("1-xA.txt")) && len(d.u.jobs.follow) == 0 })
	d.settleFocus()
	d.key(key.NameF2, key.ModShift)
	d.settleFocus()
	if !r.show || !slices.Equal(r.steps, want) || !d.focusedOn(r.groups[0].Tag()) {
		t.Fatalf("again: shown %v, steps %v, want %v, choice focused %v", r.show, r.steps, want, d.focusedOn(r.groups[0].Tag()))
	}
}

// TestRenameRemoveChars: a remove step takes one character from the start
// of the name; count, position, From end (beside Position) and the scope
// change the preview; a count that is no number is the error of the step,
// count 0 does nothing.
func TestRenameRemoveChars(t *testing.T) {
	d := renamePanelDriver(t, []string{"abcdef.txt"}, []string{"abcdef.txt"})
	r := &d.u.renamePanel
	d.addStepOf(stepRemove)
	if !d.focusedOn(r.fields[charCount].Tag()) {
		t.Fatal("Count not focused")
	}
	d.waitFor("preview", r.previewed)
	check := func(what, want string) {
		t.Helper()
		if got := newNames(r); len(got) != 1 || got[0] != want {
			t.Fatalf("%s: %v, want %q", what, got, want)
		}
	}
	check("default", "bcdef.txt")
	d.setStepText(charCount, "2")
	d.setStepText(charAt, "1")
	check("at", "adef.txt")
	if stops := r.formStops(); slices.Index(stops, r.boxes[0].Tag()) != slices.Index(stops, r.fields[charAt].Tag())+1 {
		t.Fatal("From end does not follow Position")
	}
	d.tabTo(r.boxes[0].Tag())
	d.key(key.NameSpace, 0)
	d.waitFor("preview", func() bool { return r.steps[1].flags[0] && r.previewed() })
	check("from end", "abcf.txt")
	if r.boxRow[0] != r.fieldRow[charAt] {
		t.Fatalf("From end at %d, Position at %d", r.boxRow[0], r.fieldRow[charAt])
	}
	d.chooseStep(0, key.NameDownArrow) // Extension only
	check("extension", "abcdef.t")
	if text, empty := r.steps[1].summary(); text != "2 at 1  (from end, extension only)" || empty {
		t.Fatalf("summary %q", text)
	}
	d.setStepText(charCount, "x")
	d.frame()
	if r.ready() || r.badStep != 1 || !strings.HasPrefix(r.fields[charAt].Hint, "Step 2: count must be a number from 0 to 255") {
		t.Fatalf("invalid: ready %v, bad %d, hint %q", r.ready(), r.badStep, r.fields[charAt].Hint)
	}
	d.setStepText(charCount, "0")
	if text, empty := r.steps[1].summary(); text != "nothing" || !empty || r.ready() {
		t.Fatalf("count 0: summary %q %v, ready %v", text, empty, r.ready())
	}
	// Empty count and position are 0.
	s := newRenameStep(stepRemove)
	s.texts[charCount], s.texts[charAt] = "", ""
	if text, empty := s.summary(); text != "nothing" || !empty {
		t.Fatalf("empty count: summary %q %v", text, empty)
	}
	s.texts[charCount] = "1"
	if text, _ := s.summary(); text != "1 at 0" {
		t.Fatalf("empty position: summary %q", text)
	}
}

// TestRenameInsertTrim: an insert step without text does nothing; with
// text it inserts at the position; a trim step behind it trims white space
// and the characters of Also at the start and/or the end.
func TestRenameInsertTrim(t *testing.T) {
	d := renamePanelDriver(t, []string{"__ab-.txt"}, []string{"__ab-.txt"})
	r := &d.u.renamePanel
	d.addStepOf(stepInsert)
	if !d.focusedOn(r.fields[charText].Tag()) {
		t.Fatal("Text not focused")
	}
	d.waitFor("preview", r.previewed)
	if text, empty := r.steps[1].summary(); text != "empty" || !empty || r.ready() {
		t.Fatalf("no text: summary %q %v, ready %v", text, empty, r.ready())
	}
	check := func(what, want string) {
		t.Helper()
		if got := newNames(r); len(got) != 1 || got[0] != want {
			t.Fatalf("%s: %v, want %q", what, got, want)
		}
	}
	d.setStepText(charText, "1")
	d.setStepText(charAt, "2")
	check("insert", "__1ab-.txt")
	if text, _ := r.steps[1].summary(); text != `"1" at 2` {
		t.Fatalf("summary %q", text)
	}
	d.setStepText(charAt, "-1")
	d.frame()
	if r.ready() || !strings.HasPrefix(r.fields[charAt].Hint, "Step 2: position must be a number from 0 to 255") {
		t.Fatalf("invalid: ready %v, hint %q", r.ready(), r.fields[charAt].Hint)
	}
	d.setStepText(charAt, "2")
	d.addStepOf(stepTrim)
	if !d.focusedOn(r.fields[trimChars].Tag()) {
		t.Fatal("Also not focused")
	}
	if got, want := r.formStops(), []event.Tag{r.fields[trimChars].Tag(), r.boxes[0].Tag(), r.boxes[1].Tag(), r.groups[0].Tag()}; !slices.Equal(got, want) {
		t.Fatal("trim: wrong stops")
	}
	d.waitFor("preview", r.previewed)
	check("white space only", "__1ab-.txt")
	d.setStepText(trimChars, "_-")
	check("both ends", "1ab.txt")
	d.tabTo(r.boxes[0].Tag())
	d.key(key.NameSpace, 0) // Start off
	d.waitFor("preview", func() bool { return !r.steps[2].flags[0] && r.previewed() })
	check("end only", "__1ab.txt")
	if text, _ := r.steps[2].summary(); text != `end, also "_-"` {
		t.Fatalf("summary %q", text)
	}
	d.tabTo(r.boxes[1].Tag())
	d.key(key.NameSpace, 0) // End off
	d.waitFor("preview", func() bool { return !r.steps[2].flags[1] && r.previewed() })
	if text, empty := r.steps[2].summary(); text != "no change" || !empty {
		t.Fatalf("neither: summary %q %v", text, empty)
	}
	if c := r.stepCell(d.u.th, 2, stepColSettings); c.Color != d.u.th.FgDim {
		t.Fatal("no change not dimmed")
	}
}
