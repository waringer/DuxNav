package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// badCriteria are texts with each mistake one can type for a criterion.
var badCriteria = []struct {
	key   string
	texts []string
}{
	{"NAME", []string{"re:(", "re:[b-a]", "re:a**"}},
	{"EXT", []string{"a:b"}},
	{"SIZE", []string{"abc", "<0", "..", "2MB..1MB", ">", "-1"}},
	{"ATTR", []string{"r", "+x"}},
	{"MODIFIED", []string{"abc", "..", "7d", "7d..30d", ">", "=7d"}},
}

// reasonOf is why text is not valid for the criterion key, as the field of
// the panel shows it.
func reasonOf(t *testing.T, key, text string) string {
	t.Helper()
	for j, f := range searchFields {
		if f.key == key {
			return i18n.ErrText(check(j, text))
		}
	}
	t.Fatalf("no field for %s", key)
	return ""
}

// filterTexts returns what the panels "Filter" and "Search", the named
// filters, the banner and searches show in the language tag.
func filterTexts(t *testing.T, tag string) []asked {
	d := filterPresetsDriver(t, filtersExample)
	u, l := d.u, d.u.lister()
	root := l.Path
	d.speak(tag)
	a := &pageAsker{asker: asker{d: d}, hide: []string{root, "DIR", filepath.Base(root), "BASE"}}
	panel := func(what string) {
		top := u.pane(0).pv.advTop + u.paneOrigin[0].Y
		bottom := max(d.adv().rects[len(advFields)-1].Max.Y, d.searchPanelOf().rects[searchFieldCount-1].Max.Y) + d.gtx().Dp(u.th.BarHeight)
		a.add(what, a.texts(image.Rect(0, top, farAway, top+bottom))...)
	}
	run := func(line string) {
		t.Helper()
		if err := d.runOn(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		d.settle()
		d.settleFocus()
	}

	run("Filter PANEL")
	for j := range advFields {
		d.click(d.advField(0, j))
		d.settleFocus()
		panel("filter " + advFields[j].key)
	}
	for _, b := range badCriteria {
		for _, s := range b.texts {
			a.add("bad "+b.key+" "+s, reasonOf(t, b.key, s))
		}
	}
	run("Filter SIZE=>1MB EXT=png SHOW=files")
	a.add("status bar", u.filterStatus(l.AdvFilter()))
	filterMenu := func() { u.filterMenu(u.pane(0), image.Pt(100, 400)) }
	presetsMenu := func() {
		d.adv().presetsOpen = true
		d.frame()
	}
	a.menu("menu of the status bar", filterMenu)
	a.menu("menu Filters", presetsMenu)
	run("Filter PRESET=Photos")
	a.add("status bar, named", u.filterStatus(l.AdvFilter()))

	input := func(what string, open func(), texts ...string) {
		var hints []string
		a.open(what, func() {
			open()
			for _, s := range texts {
				hints = append(hints, u.dlg.Validate(&u.dlg, dwidget.DialogResult{Text: s}))
			}
		})
		a.add(what+": hints", hints...)
	}
	preset := func(args string) func() {
		return func() {
			call, err := command.Parse("FilterPreset " + args)
			if err != nil {
				t.Fatal(err)
			}
			_, ca, err := commands.Bind(nil, call)
			if err != nil {
				t.Fatal(err)
			}
			if err := runFilterPreset(&cmdCtx{u: u, p: u.pane(0)}, ca); err != nil {
				t.Fatal(err)
			}
		}
	}
	input("save", preset("SAVE"), "", "photos", "New")
	input("rename", preset("RENAME=Photos"), "", "this week", "New")
	a.open("delete", preset("DELETE=Photos"))
	a.open("rename a missing one", preset("RENAME=Nope"))
	a.open("missing", func() { u.filterPresetMissing("Nope") })
	run("Filter CLEAR")
	a.open("save without a filter", preset("SAVE"))
	old := u.filterPresets
	u.filterPresets = nil
	a.menu("menu Filters, none", presetsMenu)
	u.filterPresets, u.filterPresetsErr = old, errors.New("why")
	a.menu("menu Filters, broken", presetsMenu)
	a.open("missing, broken", func() { u.filterPresetMissing("Nope") })
	a.open("change, broken", preset("RENAME=Photos"))
	u.filterPresetsErr = nil

	run("Search PANEL")
	for j := range searchFields {
		d.click(d.searchField(j))
		d.settleFocus()
		panel("search " + searchFields[j].key)
	}
	s := d.searchPanelOf()
	s.fields[searchContains0].Set("x")
	d.frame()
	d.tabTo(s.matchCase.Tag())
	panel("search CASE")
	s.fields[searchContains0].Set("")
	from := func(what, text string) {
		t.Helper()
		s.fields[searchFrom0].Set(text)
		s.fields[searchFrom0].Hint = ""
		d.frame()
		u.submitSearch(d.gtx(), u.pane(0), viaKey)
		d.waitFor(what, func() bool { d.frame(); return s.fields[searchFrom0].Hint != "" })
		a.add("from "+what, s.fields[searchFrom0].Hint)
	}
	from("not full", `D:x\y`)
	from("not a folder", filepath.Join(root, "a.txt"))
	from("missing", filepath.Join(root, "gone"))
	from("pseudo", "::x")
	s.fields[searchFrom0].Set("")

	run("Search PANEL CLOSE")
	for _, line := range []string{"Search *.txt", "Search *.txt CONTAINS=foo", "Search CONTAINS=foo", "Search SIZE=>1MB EXT=png", "Search"} {
		run(line + " HERE")
		a.add("name of "+line, app.VirtualName(l.Path), app.SearchTitle(l.Path), u.title)
		run("Go BACK")
	}
	a.add("name of a bad search", app.SearchLabel(app.SearchRoot+`\x`), app.SearchTitle(app.SearchRoot+`\x`))
	run("Search * HERE")
	run("Filter EXT=png")
	top := u.paneOrigin[0].Y + u.pane(0).pv.listRect.Min.Y
	a.add("banner", append(a.texts(image.Rect(0, top-d.gtx().Dp(u.th.BarHeight), farAway, top)), d.tv().banner.text)...)
	run("Filter CLEAR")
	l.Navigate(app.ThisPC)
	d.settle()
	run("Search PANEL")
	from("none", "")
	for _, c := range [][2]int{{1, 0}, {2, 0}, {1, 1}, {3, 1}, {3, 3}} {
		a.add("skipped", skippedText(c[0], c[1]))
	}
	return a.done()
}

// TestFilterEnglish: the English texts are those from before there were
// translations.
func TestFilterEnglish(t *testing.T) {
	checkGolden(t, "filter-en.txt", filterTexts(t, i18n.English))
}

// TestSkippedEnglish: the dialog about folders and files a search skipped.
func TestSkippedEnglish(t *testing.T) {
	checkGolden(t, "skipped-en.txt", skippedTexts(t, i18n.English))
}

// skipFS denies the folders and the files called deny….
type skipFS struct{ local.FS }

func denied(path string) error {
	if strings.HasPrefix(filepath.Base(path), "deny") {
		return &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
	}
	return nil
}

func (f skipFS) Open(path string) (io.ReadCloser, error) {
	if err := denied(path); err != nil {
		return nil, err
	}
	return f.FS.Open(path)
}

func (f skipFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if err := denied(dir); err != nil {
		return err
	}
	return f.FS.List(ctx, dir, out)
}

// skippedTexts returns the dialogs about what searches could not read in
// the language tag: folders, files, both, and more than it names.
func skippedTexts(t *testing.T, tag string) []asked {
	old := localFS
	localFS = func() vfs.Provider { return skipFS{} }
	t.Cleanup(func() { localFS = old })
	root := t.TempDir()
	for _, s := range []string{`one\denyD`, `files`, `both\denyD`, `many`} {
		if err := os.MkdirAll(filepath.Join(root, s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{`files\deny.txt`, `both\deny.txt`} {
		writeFile(t, filepath.Join(root, s), "x")
	}
	for i := range 52 {
		if err := os.MkdirAll(filepath.Join(root, "many", fmt.Sprintf("deny%02d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := searchDriver(t, root)
	d.speak(tag)
	a := &pageAsker{asker: asker{d: d}, hide: []string{root, "DIR"}}
	for _, s := range []string{"one", "files", "both", "many"} {
		if err := d.runOn("Search CONTAINS=x HERE FROM=" + command.Quote(filepath.Join(root, s))); err != nil {
			t.Fatal(err)
		}
		d.settle()
		a.open("skipped "+s, func() { d.u.showSkipped(d.u.lister()) })
	}
	qs := a.done()
	lines := strings.Split(qs[len(qs)-1].dlg.Text, "\n")
	qs[len(qs)-1].dlg.Text = lines[0] + "\n" + lines[len(lines)-1] // the order differs
	return qs
}

func TestFilterGerman(t *testing.T) {
	checkGolden(t, "filter-de.txt", append(filterTexts(t, "de"), skippedTexts(t, "de")...))
}

// TestFilterTranslated: every text of the panels, the named filters, the
// banner and searches is translated but what the user or the file named.
func TestFilterTranslated(t *testing.T) {
	foreign := map[string]bool{"DIR": true, "Photos": true, "This week": true, "Nope": true, "why": true, "foo": true, "filters.json": true, "DuxNav –": true, "++F": true}
	var examples []string
	for _, f := range advFields {
		examples = append(examples, f.examples, "")
	}
	drop := strings.NewReplacer(examples...)
	criterion := regexp.MustCompile(`^(SIZE|EXT|SHOW)=\S+$`)
	seen := 0
	for _, q := range append(filterTexts(t, i18n.PseudoTag), skippedTexts(t, i18n.PseudoTag)...) {
		if q.name == "banner" { // the list below it
			q.dlg.Text = q.dlg.Text[:strings.Index(q.dlg.Text, "\n")]
		}
		for _, s := range append([]string{q.dlg.Title, q.dlg.Text}, q.dlg.Buttons...) {
			for p := range strings.FieldsFuncSeq(untranslated(drop.Replace(s)), func(r rune) bool { return strings.ContainsRune("|\n>", r) }) {
				p = strings.Trim(p, " :,")
				if strings.IndexFunc(p, unicode.IsLetter) < 0 || foreign[p] || criterion.MatchString(p) {
					continue
				}
				if _, ok := strings.CutPrefix(p, "DIR"); ok {
					continue
				}
				t.Errorf("%s: %q is not translated (%q)", q.name, p, s)
			}
			seen += strings.Count(s, "[")
		}
	}
	if seen < 250 {
		t.Errorf("only %d translated texts seen", seen)
	}
}

// hintOf leaves the focused field with Tab and returns its hint.
func (d *uiDriver) hintOf(f *dwidget.InputBar) string {
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.frame()
	return f.Hint
}

// TestFilterPanelSize: the size takes and shows the decimals of the
// language, the filter always has a point.
func TestFilterPanelSize(t *testing.T) {
	const size = 2 // of advFields
	for _, c := range []struct{ tag, typed, filter, shown, hint string }{
		{"de", ">1,5MB", ">1.5MB", ">1,5MB", ""},
		{"de", ">1.5MB", ">1.5MB", ">1.5MB", ""},
		{"de", "1,5MB..2,5MB", "1.5MB..2.5MB", "1,5MB..2,5MB", ""},
		{"de", "1,x", "", "1,x", "ungültige Größe „1,x“"},
		{i18n.English, ">1.5MB", ">1.5MB", ">1.5MB", ""},
		{i18n.English, ">1,5MB", "", ">1,5MB", `invalid size "1,5MB"`},
	} {
		d := filterPresetsDriver(t, "")
		d.speak(c.tag)
		a := d.openAdv()
		d.click(d.advField(0, size))
		d.settleFocus()
		d.typeText(c.typed)
		d.frame()
		if f := d.u.lister().AdvFilter(); f.Get("SIZE") != c.filter || a.fields[size].Text() != c.shown {
			t.Errorf("%s %q: filter %q, shown %q", c.tag, c.typed, f.Get("SIZE"), a.fields[size].Text())
		}
		if s := d.hintOf(&a.fields[size]); s != c.hint {
			t.Errorf("%s %q: hint %q, want %q", c.tag, c.typed, s, c.hint)
		}
	}

	d := filterPresetsDriver(t, "")
	d.speak("de")
	if err := d.runOn("Filter SIZE=>1,5MB"); err == nil || !strings.Contains(i18n.ErrText(err), `SIZE: invalid size "1,5MB"`) {
		t.Errorf("the command: %v", err)
	}
	if err := d.runOn("Filter SIZE=>1.5MB"); err != nil {
		t.Fatal(err)
	}
	if s := d.openAdv().fields[size].Text(); s != ">1,5MB" {
		t.Errorf("a filter of a command is shown as %q", s)
	}
	if s := d.u.filterStatus(d.u.lister().AdvFilter()); s != "Filter: SIZE=>1.5MB ▾" {
		t.Errorf("status bar %q", s)
	}
}

// TestFilterFileLanguage: filters.json and the location of a search are the
// same in every language.
func TestFilterFileLanguage(t *testing.T) {
	files := map[string]string{}
	for tag, typed := range map[string]string{i18n.English: ">1.5MB", "de": ">1,5MB"} {
		d := filterPresetsDriver(t, "")
		u, root := d.u, d.u.lister().Path
		d.speak(tag)
		d.openAdv()
		d.click(d.advField(0, 2))
		d.settleFocus()
		d.typeText(typed)
		u.saveFilterPresetDialog(u.lister().AdvFilter())
		d.frame()
		d.answer(i18n.T("Save as named filter"), "Mine", 0)
		savedFilterPresets(t, u)
		dir, err := config.Dir()
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, filterPresetsFile))
		if err != nil {
			t.Fatal(err)
		}
		if err := d.runOn("Filter CLEAR"); err != nil {
			t.Fatal(err)
		}
		d.openSearchPanel()
		d.enterField(searchCrit0+2, typed)
		d.key(key.NameReturn, 0)
		d.waitFor("the search", func() bool { return app.IsSearch(u.lister().Path) && !searching(u.lister()) })
		d.frame()
		if s := d.searchPanelOf().fields[searchCrit0+2].Text(); s != typed {
			t.Errorf("%s: the panel of the results shows %q", tag, s)
		}
		files[tag] = string(b) + strings.ReplaceAll(u.lister().Path, root, "DIR")
	}
	if files["de"] != files[i18n.English] || !strings.Contains(files["de"], `1.5MB`) || strings.Contains(files["de"], "1,5") {
		t.Errorf("German:\n%s\nEnglish:\n%s", files["de"], files[i18n.English])
	}
}

// TestFilterReasonsEnglish: a mistake of a criterion is German in the
// panels, but all English about filters.json, in the log and for a command.
func TestFilterReasonsEnglish(t *testing.T) {
	d := filterPresetsDriver(t, filtersExample)
	d.speak("de")
	for _, c := range []struct{ key, text, de, en string }{
		{"SIZE", "abc", "ungültige Größe „abc“", `invalid size "abc"`},
		{"NAME", "re:(", "ungültiger regulärer Ausdruck: schließende ) fehlt: `(?i)(`", "invalid regular expression: error parsing regexp: missing closing ): `(?i)(`"},
	} {
		if s := reasonOf(t, c.key, c.text); s != c.de {
			t.Errorf("the panel: %q, want %q", s, c.de)
		}
		log := captureLog(t)
		want := `filter "P": ` + c.key + ": " + c.en
		reloadFilters(t, d.u, filtersWith(t, filterOf("P", c.key, c.text)))
		if s := i18n.ErrText(d.u.filterPresetsErr); s != want {
			t.Errorf("the file: %q, want %q", s, want)
		}
		if s := log.take(); !strings.Contains(s, want) {
			t.Errorf("the log: %q", s)
		}
		for _, cmd := range []string{"Filter", "Search"} {
			if err := d.runOn(cmd + " " + c.key + "=" + c.text); err == nil || !strings.HasSuffix(i18n.ErrText(err), c.key+": "+c.en) {
				t.Errorf("%s: %q", cmd, i18n.ErrText(err))
			}
		}
	}
}

// TestFilterPanelSwitch: another language takes effect at once in the open
// panels and the names of a search; what is typed and filtered stays.
func TestFilterPanelSwitch(t *testing.T) {
	d := filterPresetsDriver(t, "")
	d.speak("de")
	a := d.openAdv()
	d.click(d.advField(0, 2))
	d.settleFocus()
	d.typeText(">1,5MB")
	d.click(d.advField(0, 0))
	d.settleFocus()
	d.typeText("re:(")
	if s := d.hintOf(&a.fields[0]); !strings.HasPrefix(s, "ungültiger") {
		t.Fatalf("hint %q", s)
	}
	check := func(what, size, hint string) {
		t.Helper()
		if s := a.fields[2].Text(); s != size {
			t.Errorf("%s: size %q, want %q", what, s, size)
		}
		if s := a.fields[0].Hint; !strings.HasPrefix(s, hint) {
			t.Errorf("%s: hint %q, want %q", what, s, hint)
		}
		if f := d.u.lister().AdvFilter(); f.Get("SIZE") != ">1.5MB" || a.fields[0].Text() != "re:(" {
			t.Errorf("%s: filter %q, name %q", what, f.Get("SIZE"), a.fields[0].Text())
		}
	}
	d.speak(i18n.English)
	check("English", ">1.5MB", "invalid regular")
	d.speak("de")
	check("German", ">1,5MB", "ungültiger regulärer")

	d = filterPresetsDriver(t, "")
	d.speak("de")
	s := d.openSearchPanel()
	d.enterField(searchFrom0, "nope")
	d.enterField(searchCrit0+2, ">1,5MB")
	d.key(key.NameReturn, 0)
	d.waitFor("not found", func() bool { return s.fields[searchFrom0].Hint == "Nicht gefunden" })
	d.speak(i18n.English)
	if h, size := s.fields[searchFrom0].Hint, s.fields[searchCrit0+2].Text(); h != "Not found" || size != ">1.5MB" || s.fields[searchFrom0].Text() != "nope" {
		t.Errorf("English: hint %q, size %q", h, size)
	}
	d.speak("de")
	if h, size := s.fields[searchFrom0].Hint, s.fields[searchCrit0+2].Text(); h != "Nicht gefunden" || size != ">1,5MB" {
		t.Errorf("German: hint %q, size %q", h, size)
	}
	d.enterField(searchFrom0, "")
	d.key(key.NameReturn, 0)
	l := d.u.lister()
	d.waitFor("the search", func() bool { l = d.u.lister(); return app.IsSearch(l.Path) && !searching(l) })
	for _, c := range [][2]string{{"de", "Suche"}, {i18n.English, "Search"}} {
		d.speak(c[0])
		d.frame()
		if s := app.VirtualName(l.Path); s != c[1]+": SIZE=>1.5MB" || !strings.HasPrefix(d.u.title, "DuxNav – "+c[1]+" SIZE") {
			t.Errorf("tab %q, title %q", s, d.u.title)
		}
	}
}

// TestFilterPanelsFit: no label, choice or button of the panels is cut off,
// in one and in two columns.
func TestFilterPanelsFit(t *testing.T) {
	d := filterPresetsDriver(t, "")
	for _, open := range []string{"Filter PANEL", "Search PANEL"} {
		if err := d.runOn(open); err != nil {
			t.Fatal(err)
		}
		d.settleFocus()
		for _, tag := range []string{i18n.English, "de", i18n.PseudoTag} {
			d.speak(tag)
			for _, wider := range []int{200, -200} {
				d.wider = wider
				d.frame()
				d.frame()
				th, gtx := d.u.th, d.gtx()
				where := fmt.Sprintf("%s, %s, %d", open, tag, wider)
				fields, width := advFields[:], d.adv().fields[0].LabelWidth
				words := append(texts(advShowLabels), i18n.T(panelShow), i18n.T(panelClear))
				if open == "Search PANEL" {
					fields, width = searchFields, d.searchPanelOf().fields[0].LabelWidth
					words = append(words, i18n.T(searchRun), i18n.T(matchCaseLabel))
				} else {
					words = append(words, i18n.T("Filters ▾"))
				}
				for _, f := range fields {
					words = append(words, i18n.T(f.label))
					if n := th.TextWidth(gtx, i18n.T(f.label)); n > width {
						t.Errorf("%s: %q takes %d of %d", where, i18n.T(f.label), n, width)
					}
				}
				right := map[string]int{}
				for _, x := range d.drawn() {
					if x.at.Min.Y >= d.u.paneOrigin[0].Y+d.u.pane(0).pv.advTop { // not the heads of the list
						right[x.text] = max(right[x.text], x.at.Max.X)
					}
				}
				for _, s := range words {
					if right[s] == 0 || right[s] > 1000+wider {
						t.Errorf("%s: %q ends at %d", where, s, right[s])
					}
				}
			}
		}
	}
}

// TestSearchPanelRest: the hint of a field one leaves, the button while a
// search runs and the buttons of the banner, which take their whole text.
func TestSearchPanelRest(t *testing.T) {
	root := searchRoot(t)
	gateListing(t, filepath.Join(root, "sub"))
	d := searchDriver(t, root)
	u := d.u
	d.speak("de")
	if err := d.runOn("Search *.txt HERE"); err != nil {
		t.Fatal(err)
	}
	l := u.lister()
	d.waitFor("a.txt", func() bool { d.frame(); return l.Len() == 1 })
	s := d.openSearchPanel()
	d.enterField(searchCrit0+2, "abc")
	if h := d.hintOf(&s.fields[searchCrit0+2]); h != "ungültige Größe „abc“" {
		t.Errorf("hint %q", h)
	}
	if err := d.runOn("Filter EXT=txt"); err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"de", i18n.PseudoTag} {
		d.speak(tag)
		if !searching(l) {
			t.Fatal("not searching")
		}
		th, gtx := u.th, d.gtx()
		for _, m := range []i18n.Msg{searchStop, "Clear filter", "Edit filter…"} {
			text, found := i18n.T(m), false
			for _, x := range d.drawn() {
				found = found || x.text == text && x.at.Dx() >= th.TextWidth(gtx, text)-2*gtx.Dp(th.Pad)
			}
			if !found {
				t.Errorf("%s: %q is not drawn or cut off", tag, text)
			}
		}
		for _, r := range []struct {
			label i18n.Msg
			w     int
		}{{"Clear filter", d.tv().banner.clearRect.Dx()}, {"Edit filter…", d.tv().banner.editRect.Dx()}} {
			if want := dwidget.ButtonsWidth(gtx, th, []string{i18n.T(r.label)}); r.w != want {
				t.Errorf("%s: %q has %d, want %d", tag, i18n.T(r.label), r.w, want)
			}
		}
	}
	if err := d.runOn("Search STOP"); err != nil {
		t.Fatal(err)
	}
	d.settle()
}

// TestFilterDialogsRest: the dialogs whose named filter or file changed
// while they were open.
func TestFilterDialogsRest(t *testing.T) {
	d := filterPresetsDriver(t, filtersExample)
	u := d.u
	d.speak("de")
	if err := d.runOn("Filter EXT=png"); err != nil {
		t.Fatal(err)
	}
	old, broken := u.filterPresets, errors.New("why")
	const cannotRead = "Die benannten Filter können nicht gelesen werden:\nwhy"
	broke := func() { u.filterPresetsErr = broken }
	gone := func() { u.filterPresets = nil }
	save := func() { u.saveFilterPresetDialog(u.lister().AdvFilter()) }
	rename := func() { u.renameFilterPresetDialog("Photos") }
	remove := func() { u.deleteFilterPresetAsk("Photos") }
	for _, c := range []struct {
		open        func()
		name        string
		meanwhile   func()
		title, text string
	}{
		{save, "New", broke, "Als benannten Filter speichern", "Die benannten Filter können nicht gelesen werden, der Filter wird daher nicht gespeichert:\nwhy"},
		{rename, "New", broke, "Benannten Filter umbenennen", cannotRead},
		{rename, "New", gone, "Benannten Filter umbenennen", "Den benannten Filter „Photos“ gibt es nicht mehr."},
		{rename, "this week", func() {}, "Benannten Filter umbenennen", "Einen benannten Filter „This week“ gibt es schon."},
		{remove, "", gone, "Benannten Filter löschen", "Den benannten Filter „Photos“ gibt es nicht mehr."},
	} {
		c.open()
		d.frame()
		if c.name != "" {
			d.key("A", key.ModShortcut)
			d.typeText(c.name)
			d.frame()
		}
		u.dlg.Validate = nil // the check comes too early to notice
		c.meanwhile()
		if c.name == "" { // Cancel has the focus
			d.key(key.NameLeftArrow, 0)
		}
		d.key(key.NameReturn, 0)
		d.frame()
		if !u.dlg.IsOpen() || u.dlg.Title != c.title || u.dlg.Text != c.text {
			t.Errorf("open %v, %q, %q; want %q, %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text, c.title, c.text)
		}
		d.key(key.NameEscape, 0)
		d.frame()
		u.filterPresets, u.filterPresetsErr = old, nil
	}
	u.reloadFilterPresets(filterPresetsRead{exists: true, err: broken})
	d.frame()
	if !strings.Contains(u.dlg.Text, "filters.json kann nicht gelesen werden:\nwhy\n") {
		t.Errorf("read again, broken: %q", u.dlg.Text)
	}
}
