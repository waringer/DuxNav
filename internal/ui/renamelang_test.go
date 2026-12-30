package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/rename"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// renameAsker collects what the rename panel shows.
type renameAsker struct {
	pageAsker
	r *renamePanel
}

// newRenameAsker opens the rename panel for a.txt and b.txt in a folder
// that also has keep.txt, with the rename presets of data.
func newRenameAsker(t *testing.T, tag, data string) *renameAsker {
	t.Helper()
	d := renamePresetsDriver(t, data, "a.txt", "b.txt", "keep.txt")
	d.speak(tag)
	d.u.lister().SelectNames(map[string]bool{"a.txt": true, "b.txt": true})
	a := &renameAsker{pageAsker{asker: asker{d: d}, hide: []string{d.u.lister().Path, "DIR"}}, &d.u.renamePanel}
	d.renamePanelWith(newRenameStep(stepPattern))
	a.previewed()
	return a
}

func (a *renameAsker) previewed() {
	a.d.t.Helper()
	a.d.waitFor("preview", a.r.previewed)
	a.d.frame()
}

// steps gives the panel the steps ss and waits for their preview.
func (a *renameAsker) steps(ss ...renameStep) {
	a.d.t.Helper()
	a.r.steps = ss
	a.r.edit()
	a.r.selectStep(len(ss) - 1)
	a.d.frame()
	a.previewed()
}

func (a *renameAsker) panel(what string) {
	a.add(what, a.texts(image.Rect(0, 0, farAway, farAway))...)
}

// state notes the status line and the cells of the preview.
func (a *renameAsker) state(what string) {
	line, _ := a.r.status()
	ls := []string{line, a.r.leftOut()}
	for i := range a.r.items {
		var cs []string
		for j := range 3 {
			cs = append(cs, a.r.cellOf(a.d.u.th, i, j).Text)
		}
		ls = append(ls, strings.Join(cs, " | "))
	}
	a.add(what, ls...)
}

// input notes a dialog with an input and what it says to texts.
func (a *renameAsker) input(what string, open func(), texts ...string) {
	var hints []string
	a.open(what, func() {
		open()
		for _, s := range texts {
			hints = append(hints, a.d.u.dlg.Validate(&a.d.u.dlg, dwidget.DialogResult{Text: s}))
		}
	})
	a.add(what+": hints", hints...)
}

// stepWith is a new step of kind changed by f.
func stepWith(kind renameStepKind, f func(s *renameStep)) renameStep {
	s := newRenameStep(kind)
	f(&s)
	return s
}

// summarySteps are steps with every part a summary can have.
func summarySteps() []renameStep {
	var ss []renameStep
	add := func(k renameStepKind, f func(s *renameStep)) { ss = append(ss, stepWith(k, f)) }
	add(stepReplace, func(s *renameStep) {})
	for c := range replaceScopes {
		add(stepReplace, func(s *renameStep) { s.texts[0], s.texts[1], s.choices[0] = "a", "b", c })
		add(stepRemove, func(s *renameStep) { s.choices[0] = c })
		add(stepInsert, func(s *renameStep) { s.texts[0], s.choices[0] = "x", c })
		add(stepTrim, func(s *renameStep) { s.texts[0], s.choices[0] = "_", c })
	}
	add(stepReplace, func(s *renameStep) { s.texts[0], s.flags = "a", [maxStepBoxes]bool{true, true, true} })
	for c := range numberPositions {
		add(stepNumber, func(s *renameStep) { s.choices[0] = c })
	}
	for c := range caseNames {
		add(stepCase, func(s *renameStep) { s.choices[0] = c })
	}
	for c := range caseExts {
		add(stepCase, func(s *renameStep) { s.choices[1] = c })
	}
	add(stepRemove, func(s *renameStep) { s.texts[charCount] = "0" })
	add(stepRemove, func(s *renameStep) { s.flags[0] = true })
	add(stepInsert, func(s *renameStep) {})
	add(stepInsert, func(s *renameStep) { s.texts[0], s.flags[0], s.choices[0] = "x", true, 0 })
	for _, f := range [][maxStepBoxes]bool{{true, true}, {true}, {false, true}, {}} {
		add(stepTrim, func(s *renameStep) { s.flags = f })
	}
	return ss
}

// badSteps are steps with each mistake one can type.
func badSteps() []renameStep {
	var ss []renameStep
	for _, p := range []string{"{", "ab{foo}", "{name:1}", "{date:}", "{counter:1:2:3:4}", "{counter:0}", "{counter:x}", "{counter:1:x}", "{counter:1:1:0}"} {
		ss = append(ss, patternStep(p))
	}
	for i, s := range []string{"x", "0", "99", "", "999"} {
		if i != numSep {
			ss = append(ss, stepWith(stepNumber, func(st *renameStep) { st.texts[i], st.choices[0] = s, int(rename.NumAt) }))
		}
	}
	ss = append(ss,
		stepWith(stepRemove, func(s *renameStep) { s.texts[charCount] = "x" }),
		stepWith(stepRemove, func(s *renameStep) { s.texts[charAt] = "999" }),
		stepWith(stepInsert, func(s *renameStep) { s.texts[charAt] = "-1" }))
	for _, re := range badRegexes {
		ss = append(ss, stepWith(stepReplace, func(s *renameStep) { s.texts[0], s.flags[0] = re, true }))
	}
	return ss
}

// badRegexes have each mistake of a regular expression.
var badRegexes = []string{`(`, `)`, `[a`, `[b-a]`, `[[:foo:]]`, `\y`, `(?P<n`, `(?z)`, `a**`, `*`, `a{2000}`, `a\`, "\xff",
	strings.Repeat("(", 1001) + strings.Repeat(")", 1001), `((a{100}){100}){100}`}

const somePresets = `{"version": 1, "presets": [{"name": "Alpha", "steps": [{"type": "case"}]}, {"name": "Beta", "steps": [{"type": "trim"}]}]}`

// renameTexts returns what the panel, its menus and dialogs and the
// commands of renaming show in the language tag.
func renameTexts(t *testing.T, tag string) []asked {
	a := newRenameAsker(t, tag, somePresets)
	d, u, r := a.d, a.d.u, a.r
	for _, k := range renameStepKinds {
		a.steps(newRenameStep(k))
		a.panel("panel " + stepTypes[k])
	}
	var ls []string
	for _, s := range summarySteps() {
		text, _ := s.summary()
		ls = append(ls, text)
	}
	a.add("summaries", ls...)
	for _, s := range badSteps() {
		a.steps(newRenameStep(stepPattern), s)
		what := s.texts[0]
		if len(what) > 30 {
			what = what[:30]
		}
		a.add("bad "+stepTypes[s.kind]+" "+strings.ToValidUTF8(what, "?"), strings.ToValidUTF8(shortened(statusOf(r)), "?"), strings.ToValidUTF8(shortened(r.stepCell(u.th, 1, stepColSettings).Text), "?"))
	}

	for _, p := range []string{"x{ext}", "b{ext}", "keep{ext}", "a:{counter}", " ", "CON{ext}", strings.Repeat("n", 260), "{name}_{ext}"} {
		a.steps(patternStep(p))
		what := p
		if len(what) > 10 {
			what = what[:10]
		}
		a.state("preview " + what)
	}
	r.unreadable = 1
	a.state("one folder left out")
	r.unreadable = 2
	a.state("two folders left out")
	r.unreadable, r.scanning = 0, true
	a.add("reading folders", statusOf(r))
	r.sub.Checked = true
	for r.scanned = range 3 {
		a.add("reading subfolders", statusOf(r))
	}
	r.scanning, r.sub.Checked = false, false

	a.steps(patternStep("x{ext}"))
	l := u.lister()
	for _, e := range []job.Error{{Path: l.Join("b.txt"), Err: os.ErrNotExist}, {Path: l.Path, Err: os.ErrPermission}} {
		u.hideRenamePanel()
		u.renamePanelAgain(jobFollow{l: l, dir: l.Path, renamePanel: &renameReturn{steps: []renameStep{patternStep("y{ext}")}, items: renameItems(l)}}, e)
		a.add("rolled back", statusOf(r))
	}
	r.edit()
	d.frame()
	a.previewed()

	ls = nil
	_, _, cs := patternCompletions("{", 1)
	for _, c := range cs {
		ls = append(ls, c.Text+" | "+c.Label)
	}
	a.add("placeholders", ls...)

	a.menu("menu Add", func() { u.stepMenu(r.stepList.Tag()) })
	presets := func() { u.renamePresetsMenu(&r.stepBtns.presets.Clickable) }
	a.menu("menu Presets", presets)
	a.input("save", u.saveRenamePresetDialog, "", "alpha", "New")
	a.input("rename", func() { u.renameRenamePresetDialog("Alpha") }, "", "beta", "New")
	a.open("delete", func() { u.deleteRenamePresetAsk("Alpha") })
	a.open("missing", func() { u.renamePresetMissing("Gamma") })
	a.open("gone", func() { u.renamePresetGone(i18n.T("Delete preset"), "Gamma") })
	preset := func(args string) {
		call, err := command.Parse("RenamePreset " + args)
		if err != nil {
			t.Fatal(err)
		}
		_, ca, err := commands.Bind(nil, call)
		if err != nil {
			t.Fatal(err)
		}
		if err := runRenamePreset(&cmdCtx{u: u}, ca); err != nil {
			t.Fatal(err)
		}
	}
	a.open("rename a missing one", func() { preset("RENAME=Gamma") })
	save := func() { preset("SAVE") }
	a.steps(patternStep("{foo}"))
	a.open("save a bad step", save)
	u.closeRenamePanel()
	a.open("save without the panel", save)
	d.renamePanelWith(newRenameStep(stepPattern))
	old := u.renamePresets
	u.renamePresets = nil
	a.menu("menu Presets, none", presets)
	u.renamePresets, u.renamePresetsErr = old, errors.New("why")
	a.menu("menu Presets, broken", presets)
	a.open("missing, broken", func() { u.renamePresetMissing("Gamma") })
	a.open("gone, broken", func() { u.renamePresetGone(i18n.T("Delete preset"), "Gamma") })

	rows := func(n int) []rename.Row {
		items := make([]rename.Item, n)
		for i := range items {
			items[i].Name = string(rune('a' + i))
		}
		p, err := rename.NewPattern(":")
		if err != nil {
			t.Fatal(err)
		}
		return rename.Pipeline{p}.Preview(items, nil)
	}
	dirs := strings.Split(strings.Repeat("D ", 12), " ")
	for _, n := range []int{1, 2, 12} {
		a.add("conflicts", i18n.ErrText(conflictError(rows(n))))
		a.add("unreadable", i18n.ErrText(unreadableError(dirs[:n])))
	}
	a.add("nothing to rename", i18n.ErrText(errNothingToRename))
	_, err := patternPipeline("{foo}")
	a.add("pattern of a command", i18n.ErrText(err))
	return a.done()
}

func statusOf(r *renamePanel) string {
	line, _ := r.status()
	return line
}

// shortened is s without most of a long run of parentheses.
func shortened(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, strings.Repeat("(", 100), ""), strings.Repeat(")", 100), "")
}

// TestRenameEnglish: the English texts are those from before there were
// translations.
func TestRenameEnglish(t *testing.T) {
	checkGolden(t, "rename-en.txt", renameTexts(t, i18n.English))
}

func TestRenameGerman(t *testing.T) {
	checkGolden(t, "rename-de.txt", renameTexts(t, "de"))
}

// TestRenameTranslated: every text of the panel, its dialogs and reasons is
// translated but what the user or the file named.
func TestRenameTranslated(t *testing.T) {
	// What is not a text of the interface, as it is between brackets.
	foreign := map[string]bool{"DIR": true, "Alpha": true, "Beta": true, "Gamma": true, "why": true, "D": true, ".txt": true,
		"a.txt": true, "b.txt": true, "keep.txt": true, "x.txt": true, "CON.txt": true, "a_.txt": true, "b_.txt": true,
		"1_a.txt": true, "2_b.txt": true, "a:1": true, "a:2": true, "a": true, "b": true, "x": true, "{name}{ext}": true}
	seen := 0
	for _, q := range renameTexts(t, i18n.PseudoTag) {
		if q.name == "pattern of a command" { // TestRenameReasonsEnglish
			continue
		}
		for _, s := range append([]string{q.dlg.Title, q.dlg.Text}, q.dlg.Buttons...) {
			for p := range strings.FieldsFuncSeq(untranslated(s), func(r rune) bool { return strings.ContainsRune("|\n>→\"(),", r) }) {
				p = strings.TrimSpace(p)
				if strings.IndexFunc(p, unicode.IsLetter) < 0 || foreign[p] || strings.Trim(p, "n") == "" ||
					q.name == "placeholders" && strings.HasPrefix(p, "{") {
					continue
				}
				if q.name == "conflicts" && len(p) == 1 { // a name
					continue
				}
				t.Errorf("%s: %q is not translated (%q)", q.name, p, s)
			}
			seen += strings.Count(s, "[")
		}
	}
	if seen < 500 {
		t.Errorf("only %d translated texts seen", seen)
	}
}

// TestRenamePresetFileLanguage: the same steps give the same file in each
// language.
func TestRenamePresetFileLanguage(t *testing.T) {
	files := map[string]string{}
	for _, tag := range []string{i18n.English, "de"} {
		d := renamePresetsDriver(t, somePresets, "a.txt")
		d.speak(tag)
		var ss []renameStep
		for _, s := range summarySteps() {
			if _, err := s.build(); err == nil {
				ss = append(ss, s)
			}
		}
		d.renamePanelWith(ss...)
		d.u.saveRenamePresetDialog()
		d.frame()
		d.key("A", key.ModShortcut)
		d.answer(i18n.T("Save as preset"), "Mine", 0)
		savedRenamePresets(t, d.u)
		dir, err := config.Dir()
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, renamePresetsFile))
		if err != nil {
			t.Fatal(err)
		}
		files[tag] = string(b)
	}
	if files["de"] != files[i18n.English] || !strings.Contains(files["de"], `"Mine"`) {
		t.Errorf("German:\n%s\nEnglish:\n%s", files["de"], files[i18n.English])
	}
}

// TestRenameReasonsEnglish: a mistake of a step is German in the panel, but
// all English about rename-presets.json, in the log and for a command line.
func TestRenameReasonsEnglish(t *testing.T) {
	for _, c := range []struct {
		step     obj
		de, file string
	}{
		{obj{"type": "number", "step": 0}, "Schritt 1: Schrittweite muss eine Zahl von", `preset "P", step 1: step must be a number from -1000000000 to 1000000000 other than 0`},
		{obj{"type": "pattern", "pattern": "{foo}"}, "Schritt 1: Spalte 1: unbekannter Platzhalter {foo}", `preset "P", step 1: column 1: unknown placeholder {foo}`},
		{obj{"type": "remove", "count": 999}, "Schritt 1: Anzahl muss eine Zahl von", `preset "P", step 1: count must be a number from 0 to 255`},
		{obj{"type": "replace", "find": "(", "regex": true, "matchCase": true}, "Schritt 1: Regex: schließende ) fehlt: `(`", "preset \"P\", step 1: regex: missing closing ): `(`"},
	} {
		d := renamePresetsDriver(t, somePresets, "a.txt")
		d.speak("de")
		log := captureLog(t)
		reloadRenamePresetsFile(t, d.u, renamePresetsWith(t, renamePresetOf("P", c.step)))
		err := d.u.renamePresetsErr
		if s := i18n.ErrText(err); s != c.file {
			t.Errorf("the file: %q, want %q", s, c.file)
		}
		if s := log.take(); !strings.Contains(s, c.file) {
			t.Errorf("the log: %q", s)
		}
	}

	d := renamePresetsDriver(t, somePresets, "a.txt", "b.txt")
	d.speak("de")
	d.renamePanelWith(patternStep("ab{foo}"))
	if s, bad := d.u.renamePanel.status(); s != "Schritt 1: Spalte 3: unbekannter Platzhalter {foo}" || !bad {
		t.Errorf("the panel: %q", s)
	}
	d.u.closeRenamePanel()
	d.settleFocus()
	x := cmdTarget{p: d.u.pane(d.u.ws.Active)}
	err := d.u.runCommandOn(d.gtx(), x, `Rename PATTERN="{foo}"`, nil)
	if s := i18n.ErrText(err); !strings.HasSuffix(s, "pattern column 1: unknown placeholder {foo}") {
		t.Errorf("the command line: %q", s)
	}
	d.u.lister().SelectNames(map[string]bool{"a.txt": true, "b.txt": true})
	const line = `Rename PATTERN="x"`
	if err := d.u.runCommandOn(d.gtx(), x, line, func(err error) { d.u.cmdError(x, line, err) }); !errors.Is(err, errPending) {
		t.Fatal(err)
	}
	d.waitFor("dialog", func() bool { return d.tq().IsOpen() })
	if q := d.tq(); q.Title != "Befehl fehlgeschlagen" || !strings.Contains(q.Text, "2 Namen kollidieren, nichts wurde umbenannt:\na.txt → x: „b.txt“ bekommt denselben Namen") {
		t.Errorf("conflicts: %q %q", q.Title, q.Text)
	}
}

// TestRenamePanelSwitch: another language takes effect at once in the open
// panel; what is typed, chosen and shown stays.
func TestRenamePanelSwitch(t *testing.T) {
	d := renamePresetsDriver(t, somePresets, "a.txt", "b.txt")
	d.u.lister().SelectNames(map[string]bool{"a.txt": true, "b.txt": true})
	d.renamePanelWith(newRenameStep(stepTrim), patternStep("x"))
	r := &d.u.renamePanel
	r.selectStep(1)
	d.waitFor("preview", r.previewed)
	d.frame()
	check := func(what, status, cell, kind, column string) {
		t.Helper()
		if s := statusOf(r); s != status {
			t.Errorf("%s: status %q, want %q", what, s, status)
		}
		if s := r.cellOf(d.u.th, 0, renameColStatus).Text; s != cell {
			t.Errorf("%s: cell %q, want %q", what, s, cell)
		}
		if s := r.stepCell(d.u.th, 0, stepColKind).Text; s != kind {
			t.Errorf("%s: kind %q, want %q", what, s, kind)
		}
		if s := r.list.Columns[renameColOld].Title; s != column {
			t.Errorf("%s: column %q, want %q", what, s, column)
		}
		if len(r.steps) != 2 || r.sel != 1 || r.fields[0].Text() != r.steps[1].texts[0] {
			t.Errorf("%s: %d steps, step %d, text %q", what, len(r.steps), r.sel, r.fields[0].Text())
		}
	}
	rev := r.rev
	d.speak("de")
	check("conflict", "2 Namen kollidieren – Umbenennen ist gesperrt", "„b.txt“ bekommt denselben Namen", "Leerraum entfernen", "Alter Name")
	d.speak(i18n.English)
	check("conflict", "2 names conflict – Rename is blocked", `"b.txt" gets the same name`, "Trim", "Old name")
	if r.rev != rev {
		t.Error("the preview was computed again")
	}
	r.reason = i18n.Errorf("%v – nothing was renamed", os.ErrPermission)
	d.speak("de")
	if s := statusOf(r); s != "Zugriff verweigert – nichts wurde umbenannt" {
		t.Errorf("reason %q", s)
	}
	d.setPattern("{foo}")
	check("mistake", "Schritt 2: Spalte 1: unbekannter Platzhalter {foo}", "", "Leerraum entfernen", "Alter Name")
	d.speak(i18n.English)
	check("mistake", "Step 2: column 1: unknown placeholder {foo}", "", "Trim", "Old name")
}

// TestRenameHintsLanguage: the placeholders of Rename PATTERN= are explained
// in the language of the interface, also after a switch.
func TestRenameHintsLanguage(t *testing.T) {
	const line = `Rename PATTERN="{par`
	for _, c := range [][2]string{{i18n.English, "{parent} – name of the folder"}, {"de", "{parent} – Name des Ordners"}, {i18n.English, "{parent} – name of the folder"}} {
		useLanguage(t, c[0])
		items := commands.Complete(line, len(line)).Items
		if len(items) != 1 || items[0].Text != "{parent}" || items[0].Label != c[1] {
			t.Errorf("%s: %+v", c[0], items)
		}
	}
}

// TestRenamePanelFits: no field, box, choice or button of the panel and no
// kind of step is cut off, neither at 1200 nor at 800 dp.
func TestRenamePanelFits(t *testing.T) {
	a := newRenameAsker(t, i18n.English, somePresets)
	d, r := a.d, a.r
	for _, tag := range []string{i18n.English, "de"} {
		d.speak(tag)
		for _, wider := range []int{200, -200} {
			d.wider = wider
			for _, k := range renameStepKinds {
				a.steps(newRenameStep(k))
				th, gtx := d.u.th, d.gtx()
				total := 1000 + wider
				rowH, pad := gtx.Dp(th.RowHeight), gtx.Dp(th.Pad)
				f := stepForms[k]
				where := tag + " " + stepTypes[k]
				if n := th.TextWidth(gtx, i18n.T(f.label)) + 2*pad; n > gtx.Dp(r.stepList.Columns[stepColKind].Width) {
					t.Errorf("%s: the kind takes %d", where, n)
				}
				var ctl []string
				ctl = append(ctl, texts(f.boxes)...)
				for _, g := range f.groups {
					ctl = append(ctl, texts(g.options)...)
				}
				drawn := d.drawn()
				for j, m := range f.texts {
					if n := th.TextWidth(gtx, i18n.T(m)); len(f.texts) > 1 && r.fields[j].LabelWidth < n {
						t.Errorf("%s: %q takes %d of %d", where, i18n.T(m), n, r.fields[j].LabelWidth)
					}
				}
				if len(ctl) > 0 {
					room := total - 2*pad
					if len(f.texts) > 0 {
						room = room/2 - gtx.Dp(6)
					}
					room = room/f.controlCols() - rowH
					for _, s := range ctl {
						if n := th.TextWidth(gtx, s); n > room {
							t.Errorf("%s at %d: %q takes %d of %d", where, total, s, n, room)
						}
						if !slices.ContainsFunc(drawn, func(x drawnText) bool { return x.text == s }) {
							t.Errorf("%s: %q is not drawn", where, s)
						}
					}
				}
				last := total
				for _, x := range drawn {
					if x.text == i18n.T("Presets ▾") {
						last = x.at.Max.X
					}
				}
				if last >= total {
					t.Errorf("%s: the buttons end at %d of %d", where, last, total)
				}
			}
		}
	}
}

// TestRenameTextsRest: the texts the recordings do not reach: dialogs whose
// preset or file changed while they were open and the reasons of commands.
func TestRenameTextsRest(t *testing.T) {
	d := renamePresetsDriver(t, somePresets, "a.txt", "b.txt")
	u := d.u
	d.speak("de")
	const cannotRead = "Die Umbenennen-Presets können nicht gelesen werden:\nwhy"
	old, broken := u.renamePresets, errors.New("why")
	shows := func(what, title, text string) {
		t.Helper()
		d.frame()
		if !u.dlg.IsOpen() || u.dlg.Title != title || u.dlg.Text != text {
			t.Errorf("%s: open %v, %q, %q; want %q, %q", what, u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text, title, text)
		}
		d.key(key.NameEscape, 0)
		d.frame()
		u.renamePresets, u.renamePresetsErr = old, nil
	}
	// answered opens a dialog, types name (if any), changes something with
	// meanwhile and presses the first button.
	answered := func(open func(), name string, meanwhile func()) {
		t.Helper()
		open()
		d.frame()
		if name != "" {
			d.key("A", key.ModShortcut)
			d.typeText(name)
			d.frame()
		}
		u.dlg.Validate = nil // the check comes too early to notice
		meanwhile()
		if name == "" { // Cancel has the focus
			d.key(key.NameLeftArrow, 0)
		}
		d.key(key.NameReturn, 0)
	}
	broke := func() { u.renamePresetsErr = broken }
	gone := func() { u.renamePresets = nil }
	rename := func() { u.renameRenamePresetDialog("Alpha") }
	remove := func() { u.deleteRenamePresetAsk("Alpha") }

	answered(u.saveRenamePresetDialog, "New", broke)
	shows("save, broken", "Als Preset speichern", "Die Umbenennen-Presets können nicht gelesen werden, das Preset wird daher nicht gespeichert:\nwhy")
	answered(rename, "New", broke)
	shows("rename, broken", "Preset umbenennen", cannotRead)
	answered(rename, "New", gone)
	shows("rename, gone", "Preset umbenennen", "Das Umbenennen-Preset „Alpha“ gibt es nicht mehr.")
	answered(rename, "beta", func() {})
	shows("rename, taken", "Preset umbenennen", "Ein Umbenennen-Preset „Beta“ gibt es schon.")
	answered(remove, "", gone)
	shows("delete, gone", "Preset löschen", "Das Umbenennen-Preset „Alpha“ gibt es nicht mehr.")
	broke()
	call, err := command.Parse("RenamePreset RENAME=Alpha")
	if err != nil {
		t.Fatal(err)
	}
	_, args, err := commands.Bind(nil, call)
	if err != nil {
		t.Fatal(err)
	}
	if err := runRenamePreset(&cmdCtx{u: u}, args); err != nil {
		t.Fatal(err)
	}
	shows("the command, broken", "Preset umbenennen", cannotRead)
	u.reloadRenamePresets(renamePresetsRead{exists: true, err: broken})
	shows("read again, broken", "Umbenennen-Presets", "rename-presets.json kann nicht gelesen werden:\nwhy\nDie Umbenennen-Presets bleiben, wie sie waren; Speichern, Umbenennen und Löschen sind aus, bis die Datei wieder lesbar ist.")

	for _, s := range badSteps() {
		if _, err := s.build(); err != nil && s.kind != stepPattern && s.kind != stepReplace { // these show what was typed
			if text, _ := s.summary(); text != i18n.ErrText(err) {
				t.Errorf("summary %q, want %q", text, i18n.ErrText(err))
			}
		}
	}
}

// TestRenameCommandReasons: why Rename PATTERN= renames nothing, in German.
func TestRenameCommandReasons(t *testing.T) {
	for _, c := range []struct {
		sel, line string
		moved     bool // the lister shows another folder when the answer comes
		want      string
	}{
		{"a.txt", `Rename PATTERN="x"`, true, "die Liste hat sich geändert, während die neuen Namen berechnet wurden; nichts wurde umbenannt"},
		{"empty", `Rename PATTERN="x" RECURSIVE`, true, "die Liste hat sich geändert, während die Unterordner gelesen wurden; nichts wurde umbenannt"},
		{"empty", `Rename PATTERN="x" RECURSIVE`, false, "nichts umzubenennen: In den ausgewählten Ordnern sind keine Dateien"},
		{"a.txt", `Rename PATTERN="{name}{ext}"`, false, "nichts umzubenennen: Alle Namen bleiben, wie sie sind"},
	} {
		d := newFileDriver(t, "a.txt")
		l := d.u.lister()
		mkdir(t, l.Join("empty"))
		d.waitFor("listed", func() bool { return l.IndexOf("empty") >= 0 })
		d.speak("de")
		l.SelectNames(map[string]bool{c.sel: true})
		var got error
		x := cmdTarget{p: d.u.pane(d.u.ws.Active)}
		if err := d.u.runCommandOn(d.gtx(), x, c.line, func(err error) { got = err }); !errors.Is(err, errPending) {
			t.Fatalf("%s: %v", c.line, err)
		}
		if c.moved {
			l.Path = t.TempDir() // before the answer comes in
		}
		d.waitFor("reason of "+c.line, func() bool { return got != nil })
		if s := i18n.ErrText(got); s != c.want {
			t.Errorf("%s: %q, want %q", c.line, s, c.want)
		}
	}

	d, l, root := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	d.speak("de")
	d.u.runReported(d.gtx(), d.u.toolbarTarget(), "Rename PATTERN=x{ext}")
	l.Path = root
	d.waitFor("dialog", d.tq().IsOpen)
	if s := d.tq().Text; !strings.Contains(s, "die Liste hat sich geändert, während die Ordner der Treffer gelesen wurden; nichts wurde umbenannt") {
		t.Errorf("dialog %q", s)
	}
}
