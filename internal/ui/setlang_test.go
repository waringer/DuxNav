package ui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"image"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
)

// textOf returns a text of the definitions as the window shows it.
func textOf(x any) string {
	switch x := x.(type) {
	case nil:
		return ""
	case string:
		return x
	case i18n.Msg:
		if x == "" {
			return ""
		}
		return i18n.T(x)
	case error:
		return i18n.ErrText(x)
	}
	return fmt.Sprint(x)
}

// foreignOptions are the settings whose options are names from elsewhere:
// themes, fonts and languages.
var foreignOptions = []string{"appearance.theme", "appearance.font", "appearance.language", "lister.sortLanguage"}

// oddSettings have values that are none of the options in the panel.
func oddSettings() *app.Settings {
	s := app.DefaultSettings()
	n := func(v int) *int { return &v }
	s.Lister.SlowClick, s.Lister.RunEachAsk = n(200), n(17)
	s.Appearance.FontSize, s.Tabs.SearchMaxFileSize = n(17), n(7)
	s.Thumbnails.CacheSize, s.Viewer.TextLimit = n(77), n(77)
	return &s
}

// settingTexts are the texts of the settings and buttons of the panel.
func settingTexts() []asked {
	var out []asked
	add := func(name string, lines ...string) {
		var b strings.Builder
		for _, l := range lines {
			if l != "" {
				b.WriteString(l + "\n")
			}
		}
		a := asked{name: name}
		a.dlg.Text = b.String()
		out = append(out, a)
	}
	normal, one := app.DefaultSettings(), app.DefaultSettings()
	one.Lister.RunEachAsk = new(int)
	*one.Lister.RunEachAsk = 1
	for _, d := range settingDefs {
		lines := []string{textOf(d.section), textOf(d.label), textOf(d.help), textOf(d.warning), textOf(d.column), textOf(d.fieldHint)}
		if !d.isSwitch() && !d.field && !slices.Contains(foreignOptions, d.path) {
			_, labels := d.choices(&normal)
			lines = append(lines, labels...)
			if _, odd := d.choices(oddSettings()); len(odd) > len(labels) {
				lines = append(lines, odd[len(odd)-1])
			}
			if d.path == "lister.runEachAsk" {
				_, l := d.choices(&one)
				lines = append(lines, l[len(l)-1])
			}
		}
		add(d.path, lines...)
	}
	for k, a := range setActions {
		add(fmt.Sprintf("button %d", k), textOf(a.section), textOf(a.label), textOf(a.help), textOf(a.button))
	}
	for _, s := range setSections {
		add("section", textOf(s.name))
	}
	return out
}

// TestSettingTextsEnglish: the English texts of the settings, word for word.
func TestSettingTextsEnglish(t *testing.T) {
	checkGolden(t, "settings-en.txt", settingTexts())
}

// TestSettingTextsGerman: the same in German.
func TestSettingTextsGerman(t *testing.T) {
	useLanguage(t, "de")
	checkGolden(t, "settings-de.txt", settingTexts())
}

// TestSettingTextsTranslated: every text of the settings is translated,
// except sizes and the name of the file.
func TestSettingTextsTranslated(t *testing.T) {
	useLanguage(t, i18n.PseudoTag)
	size := regexp.MustCompile(`^\d+ (KB|MB|pt)$`)
	for _, a := range settingTexts() {
		for s := range strings.SplitSeq(a.dlg.Text, "\n") {
			s = strings.TrimSuffix(s, " ("+app.SettingsFile+")")
			if u := untranslated(s); u != "" && !size.MatchString(s) {
				t.Errorf("%s: %q of %q is not translated", a.name, u, s)
			}
		}
	}
}

// TestSettingsStayEnglish: the schema and the error of the command Settings
// are the same in every language, and so is what an option saves.
func TestSettingsStayEnglish(t *testing.T) {
	kept := func() []string {
		data, err := json.Marshal(settingsSchema())
		if err != nil {
			t.Fatal(err)
		}
		out := []string{string(data)}
		_, err = settingItems(settingDefs[defIndex(t, "diagnostics.pprofPort")], nil, "80")
		out = append(out, i18n.ErrText(err))
		for _, d := range settingDefs {
			if !d.isSwitch() {
				values, labels := d.choices(oddSettings())
				if len(values) != len(labels) {
					t.Errorf("%s: %d values, %d labels", d.path, len(values), len(labels))
				}
				if d.path == "lister.sortLanguage" {
					slices.Sort(values) // by name in each language: TestSortLanguageList
				}
				out = append(out, d.path+": "+strings.Join(values, ","))
			}
		}
		return out
	}
	want := kept()
	for _, tag := range []string{"de", i18n.PseudoTag} {
		useLanguage(t, tag)
		for i, s := range kept() {
			if s != want[i] {
				t.Errorf("%s: %.300q, want %.300q", tag, s, want[i])
			}
		}
	}
}

// drawn returns the texts of the last frame and where they were drawn.
func (d *uiDriver) drawn() []drawnText {
	var out []drawnText
	for _, n := range d.router.AppendSemantics(nil) {
		if n.Desc.Label != "" {
			out = append(out, drawnText{n.Desc.Label, n.Desc.Bounds})
		}
	}
	return out
}

// TestSettingsFormFits: on every page of settings, in each language and at a
// narrow and a wide form, the help is there as a whole and nothing overlaps
// it; at the default width no name or option is cut off.
func TestSettingsFormFits(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	d.taller = 5000 // no scrolling
	u, p, th := d.u, &d.u.setPanel, d.u.th
	d.openSettings()
	line := wrapText(d.gtx(), th, 1000, "x", th.Fg)
	for _, tag := range []string{i18n.English, "de", i18n.PseudoTag} {
		d.speak(tag)
		for _, wider := range []int{-500, 0, 900} {
			d.wider = wider
			wrapped := 0
			for page := setPageLister; page <= setPageBackup; page++ {
				u.setSettingsPage(d.gtx(), page)
				d.frame()
				d.frame()
				texts := d.drawn()
				find := func(s string) *drawnText {
					if i := slices.IndexFunc(texts, func(x drawnText) bool { return x.text == s }); i >= 0 {
						return &texts[i]
					}
					t.Errorf("%s %d, page %d: %q is not drawn", tag, wider, page, s)
					return nil
				}
				var helps, short []string
				switch page {
				case setPageTree:
					helps = append(helps, i18n.T(treeGroupsHelp), i18n.T(userFoldersHelp))
					short = append(short, i18n.T(treeGroupsLabel), i18n.T(userFoldersLabel))
				case setPageBackup:
					helps = append(helps, i18n.T(backupListHelp))
					short = append(short, i18n.T(backupListLabel), i18n.T(backupListButton))
				}
				for _, i := range p.formItems() {
					switch {
					case isActionItem(i):
						a := setActions[actionOf(i)]
						if a.help != "" {
							helps = append(helps, i18n.T(a.help))
						}
						if title := cmp.Or(a.section, a.label); title != "" {
							short = append(short, i18n.T(title))
						}
						if a.buttonFor == nil {
							short = append(short, i18n.T(a.button))
						}
					case i >= 0:
						s := settingDefs[i]
						if !s.inline {
							helps = append(helps, i18n.T(s.help))
						}
						if s.warning != "" {
							helps = append(helps, i18n.T(s.warning))
						}
						if s.section != "" {
							short = append(short, i18n.T(s.section))
						}
						if s.section == "" || s.isSwitch() {
							short = append(short, i18n.T(s.label))
						}
						if !s.isSwitch() && !s.field && !s.list {
							_, labels := s.choices(&u.settings)
							short = append(short, labels...)
						}
						if s.inline || s.field || s.across {
							short = append(short, i18n.T(s.column))
						}
					}
				}
				for _, h := range helps {
					x := find(h)
					if x == nil {
						continue
					}
					w := x.at.Dx()
					if one := th.TextWidth(d.gtx(), h) - 2*int(th.Pad); one > w {
						wrapped++
						if x.at.Dy() <= line {
							t.Errorf("%s %d: %q is %d high, a line %d", tag, wider, h, x.at.Dy(), line)
						}
					}
					for _, y := range texts {
						// The box of a field's label ends a little below its row.
						if at := y.at; y != *x && image.Rect(at.Min.X, at.Min.Y, at.Max.X, at.Max.Y-4).Overlaps(x.at) {
							t.Errorf("%s %d: %q %v overlaps %q %v", tag, wider, h, x.at, y.text, y.at)
						}
					}
				}
				if wider != 0 {
					continue
				}
				for _, s := range short {
					if x := find(s); x != nil {
						if w := th.TextWidth(d.gtx(), s) - 2*int(th.Pad); w > x.at.Dx() || x.at.Max.X > 1000 {
							t.Errorf("%s: %q needs %d, has %v", tag, s, w, x.at)
						}
					}
				}
			}
			if wrapped == 0 && wider < 900 {
				t.Errorf("%s %d: no help is wrapped", tag, wider)
			}
		}
	}
}

// TestSettingsHelpRow: help of one line takes the row it always took.
func TestSettingsHelpRow(t *testing.T) {
	d := newDriver(t)
	th, gtx := d.u.th, d.gtx()
	row := int(th.RowHeight)
	line := wrapText(d.gtx(), th, 500, "x\nx", th.Fg) - wrapText(d.gtx(), th, 500, "x", th.Fg)
	if h := layoutHelp(gtx, th, 0, 0, 500, "Short."); h != row {
		t.Errorf("one line is %d high, want %d", h, row)
	}
	if h := layoutHelp(gtx, th, 0, 0, 500, "One\ntwo\nthree"); h != row+2*line {
		t.Errorf("three lines are %d high, want %d", h, row+2*line)
	}
}

// TestSettingsFocusScrollsWrapped: with wrapped help each setting comes into
// view as a whole with Tab, if it is not higher than the form.
func TestSettingsFocusScrollsWrapped(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	p := &d.u.setPanel
	d.wider = -350
	d.openSettings()
	d.speak("de")
	view := 600 - 2*int(d.u.th.Pad) - int(d.u.th.BarHeight) - 6 - 2
	for range len(p.focusStops()) - 2 {
		d.key(key.NameTab, 0)
		d.settleFocus()
		d.frame()
		r := p.stopY[p.focusStops()[p.focusedStop()]]
		if off := p.form.Position.Offset; r[1]-r[0] <= view && (r[0] < off || r[1] > off+view) {
			t.Errorf("stop %d is at %v, in view are %d to %d", p.focusedStop(), r, off, off+view)
		}
	}
}

// TestSettingsSearchLanguages: a search finds settings and buttons by the
// text shown and by the English one.
func TestSettingsSearchLanguages(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	d.openSettings()
	d.speak("de")
	recycle, mark := defIndex(t, "lister.confirmRecycle"), defIndex(t, "lister.markBlanks")
	admin, ask := defIndex(t, "lister.adminCopies"), defIndex(t, "lister.runEachAsk")
	for _, c := range []struct {
		q   string
		def int
	}{
		{"Verschieben in den Papierkorb", recycle}, {"moving to the recycle bin", recycle},
		{"nicht kennzeichnen", mark}, {"do not mark", mark}, // options
		{"ungeschützt", admin}, {"unprotected", admin}, // the warning
		{"ab 25 dateien", ask},
		{"miniaturansichten", defIndex(t, "thumbnails.show")}, {"thumbnails", defIndex(t, "thumbnails.show")},
	} {
		if h := d.u.searchHits(searchQuery(c.q)); !h.defs[c.def] || h.defs[defIndex(t, "tabs.wheelDown")] {
			t.Errorf("%q: %v", c.q, h.defs)
		}
	}
	for _, q := range []string{"cache leeren", "clear cache"} {
		if h := d.u.searchHits(q); !h.actions[buttonOf(t, "Clear cache")] {
			t.Errorf("%q does not find the button", q)
		}
	}
}

// TestSettingsLanguageChange: with the panel open, the form changes with the
// language; the page, the hits of a search, the focus, text typed into a
// field and its hint stay, the hint in the new language.
func TestSettingsLanguageChange(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	u, p := d.u, &d.u.setPanel
	d.taller = 3000
	d.speak("de")
	d.diagnosticsPage()
	f := &p.fields[defIndex(t, "diagnostics.pprofPort")]
	d.key(key.NameTab, 0) // the switch
	d.key(key.NameTab, 0) // the field
	d.settleFocus()
	d.key("A", key.ModShortcut)
	d.typeText("80")
	d.key(key.NameReturn, 0)
	has := func(s string) bool {
		return slices.ContainsFunc(d.drawn(), func(x drawnText) bool { return x.text == s })
	}
	const de, en = "Gib eine ganze Zahl von 1024 bis 65535 ein.", "Enter a whole number from 1024 to 65535."
	if !has(de) || !has("Protokoll öffnen") || !has("Stufe:") {
		t.Fatalf("German: hint %v, text %q, focused %v, hint %v, log %v, level %v", f.hint, f.edit.Text(), f.focused, has(de), has("Protokoll öffnen"), has("Stufe:"))
	}
	d.speak(i18n.English)
	if !has(en) || has(de) || !has("Open log") || f.edit.Text() != "80" || !f.focused || p.pages.Value != setPageDiagnostics {
		t.Errorf("English: hint %v, text %q, focused %v, page %d", f.hint, f.edit.Text(), f.focused, p.pages.Value)
	}
	d.key(key.NameEscape, 0)
	d.speak("de")
	if f.edit.Label != "Port:" {
		t.Errorf("label %q", f.edit.Label)
	}

	// The titles of a field and of a long list.
	u.setSettingsPage(d.gtx(), setPageLister)
	d.settleFocus()
	d.frame()
	if !has("Ordner:") || !has("Sprache") {
		t.Error("German: no label Ordner: or no title Sprache")
	}
	d.speak(i18n.English)
	if !has("Folder:") || !has("Language") || has("Ordner:") {
		t.Error("English: no label Folder: or no title Language")
	}

	// A search stays as it is until its text changes.
	d.speak("de")
	d.search("sprache")
	lang := defIndex(t, "appearance.language")
	hits := slices.Clone(p.hits.defs)
	if !hits[lang] {
		t.Fatal("sprache does not find the language")
	}
	gtx := d.gtx()
	gtx.Execute(key.FocusCmd{Tag: p.groups[lang].Tag()})
	d.settleFocus()
	d.speak(i18n.English)
	d.frame()
	if !slices.Equal(hits, p.hits.defs) || !p.groups[lang].Focused() || !has("Toolbar icon size") && !has("Sort names by language") {
		t.Errorf("hits %v, want %v; focused %v", p.hits.defs, hits, p.groups[lang].Focused())
	}
}

// TestSettingsLockedLanguage: the reason why the settings cannot be changed
// stands in the panel in the language shown.
func TestSettingsLockedLanguage(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	d.openSettings()
	d.speak("de")
	d.u.settingsLocked = i18n.Errorf("Enter a name.")
	d.frame()
	if !slices.ContainsFunc(d.drawn(), func(x drawnText) bool { return x.text == "Einen Namen eingeben." }) {
		t.Error("the reason is not drawn in German")
	}
}

// TestAdminCopiesHintGerman: the hint names the setting as the panel does.
func TestAdminCopiesHintGerman(t *testing.T) {
	useLanguage(t, "de")
	if s := copiesOffHint(); !strings.Contains(s, "„Kopien von als Admin geöffneten Dateien anbieten“") {
		t.Error(s)
	}
}
