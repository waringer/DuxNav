package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
	"golang.org/x/text/language"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/autostart"
	"github.com/waringer/DuxNav/internal/platform/shellreg"
	"github.com/waringer/DuxNav/internal/thumbs"
)

// brokenAutostartReg and brokenExplorerReg fail to change anything.
type brokenAutostartReg struct{ fakeAutostartReg }

func (*brokenAutostartReg) Enable(string) error { return errWhy }
func (*brokenAutostartReg) Disable() error      { return errWhy }

type brokenExplorerReg struct{ fakeExplorerReg }

func (*brokenExplorerReg) Enable(string, string) error { return errWhy }
func (*brokenExplorerReg) Disable() error              { return errWhy }

// errWhy is a reason from elsewhere, as a system would give it.
var errWhy = errors.New("why")

// frameTexts are the texts of the panel "Settings" around its settings, in
// the language tag: the frame, the links of a search, the names in the
// long lists, the notes in each state and the dialogs.
func frameTexts(t *testing.T, tag string) []asked {
	d, file := setPanelDriver(t, "")
	d.taller = 3000
	d.speak(tag)
	u := d.u
	a := &asker{d: d}
	own, err := ownExe()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(file)
	var names []string // of this machine, and what stands for them
	name := func(real, as string) { names = append(names, real, as) }
	add := func(what string, lines ...string) {
		q := asked{name: what}
		q.dlg.Text = strings.Join(lines, "\n")
		a.all = append(a.all, q)
	}

	// The frame, and a search that finds nothing.
	d.openSettings()
	shown := func() []string {
		d.frame()
		d.frame()
		var out []string
		for _, x := range d.drawn() {
			out = append(out, x.text)
		}
		return out
	}
	u.setSettingsPage(d.gtx(), setPageTree)
	add("page Tree", shown()...)
	u.setSettingsPage(d.gtx(), setPageKeyboard)
	i := slices.IndexFunc(shown(), func(s string) bool { return strings.Contains(s, "keymap.json") })
	add("title of a page of keys", shown()[max(i, 0)])
	u.setSettingsPage(d.gtx(), setPageLister)
	u.setSearchText("no such thing")
	d.settle()
	add("no hit", shown()...)
	u.setSearchText("")
	d.settle()
	add("warning", textOf(warningTitle))

	var links []string
	for k := range linkPages {
		for _, n := range []int{0, 1, 2, 30} {
			var h setSearchHits
			h.links[k] = n
			links = append(links, h.linkLabel(k))
		}
	}
	add("links", links...)

	// The long lists.
	themes, fonts := customThemes, installedFonts
	t.Cleanup(func() { customThemes, installedFonts = themes, fonts })
	customThemes = []customTheme{{id: "mine", label: "My theme"}}
	installedFonts = []string{"Consolas"}
	odd := app.DefaultSettings()
	odd.Appearance.Theme, odd.Appearance.Font = "gone", "NoSuchFont"
	odd.Lister.SortLanguage = "sv-FI"
	_, labels := themeOptions(&odd)
	add("themes", labels...)
	_, labels = fontOptions(&odd)
	add("fonts", labels...)
	_, labels = sortLanguageOptions(&odd)
	sys := app.SystemSortLanguage()
	labels[0] = strings.Replace(labels[0], sortLanguageName(sys, i18n.Tag() == i18n.English)+", "+sys.String(), "SYSTEM", 1)
	add("languages", labels...)
	odd.Lister.SortLanguage = "zz-nothing"
	_, labels = sortLanguageOptions(&odd)
	add("no language", labels[len(labels)-1])

	// The notes.
	note := func(what string, f func(*Window) (string, bool)) {
		s, bad := f(u)
		add(what, s, fmt.Sprint(bad))
	}
	env := pprofEnvAddr
	t.Cleanup(func() { pprofEnvAddr = env })
	pprofEnvAddr = func() string { return "127.0.0.1:1" }
	note("server of the environment", pprofNote)
	pprofEnvAddr = func() string { return "" }
	note("no server", pprofNote)
	u.pprof.addr = "127.0.0.1:1"
	note("server", pprofNote)
	u.pprof.addr, u.pprof.err = "", errWhy
	note("server failed", pprofNote)
	u.pprof.err = nil

	tv := &u.thumbView
	d.waitFor("cache", func() bool { return tv.cache != nil && !tv.opening })
	note("cache", thumbDirNote)
	note("usage", thumbUsageNote)
	tv.opening, tv.clearing = true, true
	note("cache opening", thumbDirNote)
	note("cache clearing", thumbUsageNote)
	tv.opening, tv.clearing, tv.err = false, false, errWhy
	note("cache failed", thumbDirNote)
	tv.err = nil
	cache := tv.cache
	tv.cache = thumbs.Open("", 1)
	note("no cache", thumbUsageNote)
	tv.cache.Stop()
	tv.cache = cache

	as, ex := &u.autostart, &u.explorer
	const exe = `C:\in\a.exe`
	for _, c := range []struct {
		what string
		s    autostartState
	}{
		{"unread", autostartState{}},
		{"unreadable", autostartState{known: true, err: errWhy}},
		{"disabled", autostartState{known: true, state: autostart.Disabled, exe: exe}},
		{"on", autostartState{known: true, state: autostart.On, exe: exe}},
		{"off", autostartState{known: true}},
	} {
		*as = c.s
		note("autostart "+c.what, autostartNote)
	}
	for _, c := range []struct {
		what string
		s    explorerState
	}{
		{"unread", explorerState{}},
		{"unreadable", explorerState{known: true, err: errWhy}},
		{"partly", explorerState{known: true, state: shellreg.Partial}},
		{"partly with a program", explorerState{known: true, state: shellreg.Partial, exe: exe}},
		{"hooked", explorerState{known: true, state: shellreg.On, exe: exe, hooks: []string{`C:\a`, `C:\in`}}},
		{"on", explorerState{known: true, state: shellreg.On, exe: exe}},
		{"off", explorerState{known: true}},
	} {
		*ex = c.s
		note("explorer "+c.what, explorerNote)
	}
	note("folder for backups", backupDirSetting.note)
	note("backup", backupAction.note)

	// The dialogs.
	open := func(what string, f func()) {
		t.Helper()
		a.open(what, func() {
			f()
			d.waitFor(what, u.dlg.IsOpen)
		})
	}
	for _, on := range []bool{true, false} {
		*as, *ex = autostartState{reg: &brokenAutostartReg{}, known: true}, explorerState{reg: &brokenExplorerReg{}, known: true}
		open(fmt.Sprint("autostart fails ", on), func() { u.switchAutostart(on) })
		open(fmt.Sprint("explorer fails ", on), func() { u.switchExplorer(on) })
	}
	for _, c := range []struct{ what, ex, as string }{
		{"both", exe, exe}, {"both differ", exe, `C:\a`}, {"explorer", exe, ""}, {"autostart", "", `C:\a`},
	} {
		*as, *ex = autostartState{exe: c.as}, explorerState{exe: c.ex}
		if c.as != "" {
			as.state = autostart.On
		}
		if c.ex != "" {
			ex.state = shellreg.On
		}
		open("start check "+c.what, func() { u.checkStartExe(own) })
	}
	*as, *ex = autostartState{}, explorerState{}

	bad := filepath.Join(dir, "a-file")
	if err := os.WriteFile(bad, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	open("cache not kept", func() {
		u.settings.Thumbnails.CacheDir = bad
		applyThumbCache(u)
	})
	a.all[len(a.all)-1].dlg.Text = regexp.MustCompile(`(?m)^.*a-file.*$`).ReplaceAllString(a.all[len(a.all)-1].dlg.Text, "why")
	open("cache not cleared", func() { u.thumbsNotCleared(errWhy) })
	open("server cannot listen", func() {
		u.settings.Diagnostics.Pprof = true
		port := 1024
		u.settings.Diagnostics.PprofPort = &port
		u.pprofFailed("127.0.0.1:1", errWhy)
	})
	var dumped string
	open("dump", func() {
		if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Diagnostics DUMP", nil); !errors.Is(err, errPending) {
			t.Fatal(err)
		}
		d.waitFor("dump", u.dlg.IsOpen)
		if m, _ := filepath.Glob(filepath.Join(dir, "*goroutines*")); len(m) > 0 {
			dumped = filepath.Base(m[0])
		}
	})
	if dumped != "" {
		name(dumped, "DUMP")
	}
	name(dir, "DIR")
	name(own, "OWN")
	name(systemFont(), "SYSTEMFONT")
	r := strings.NewReplacer(names...)
	for i := range a.all {
		a.all[i].dlg.Text = r.Replace(a.all[i].dlg.Text)
	}
	return a.all
}

// TestSettingsFrameEnglish: the English texts around the settings, word for
// word.
func TestSettingsFrameEnglish(t *testing.T) {
	checkGolden(t, "setframe-en.txt", frameTexts(t, i18n.English))
}

// TestSettingsFrameGerman: the same in German.
func TestSettingsFrameGerman(t *testing.T) {
	checkGolden(t, "setframe-de.txt", frameTexts(t, "de"))
}

// TestSettingsFrameTranslated: every text around the settings is translated,
// except names from elsewhere, reasons, paths and numbers.
func TestSettingsFrameTranslated(t *testing.T) {
	foreign := regexp.MustCompile(`^(true|false|\d*|DIR\\.*|My theme .*|Consolas|sv-FI \(settings\.json\)|why|x)$`)
	for _, a := range frameTexts(t, i18n.PseudoTag) {
		for _, s := range append(append([]string{a.dlg.Title}, a.dlg.Buttons...), a.dlg.Text) {
			if a.name == "languages" {
				continue // names from elsewhere; the variants are below
			}
			if s != a.dlg.Text {
				if s != "" && !isPseudo(s) {
					t.Errorf("%s: %q is not translated", a.name, s)
				}
				continue
			}
			for l := range strings.SplitSeq(strings.ReplaceAll(s, "]\n", "]\x00"), "\x00") {
				for _, l := range outside(l) {
					if !foreign.MatchString(l) {
						t.Errorf("%s: %q is not translated", a.name, l)
					}
				}
			}
		}
	}
	useLanguage(t, i18n.PseudoTag)
	for co, v := range sortLanguageVariants {
		tag := language.Make("de-u-co-" + co)
		if s := sortLanguageName(tag, false); !strings.HasSuffix(s, ", "+i18n.T(v)) {
			t.Errorf("%s: %q", co, s)
		}
	}
	if s := sortLanguageName(language.Und, false); !isPseudo(s) {
		t.Errorf("neutral: %q", s)
	}
}

// outside returns the lines of s that the pseudo language did not make.
func outside(s string) []string {
	if untranslated(s) == "" {
		return nil
	}
	return strings.Split(untranslated(s), "\n")
}

// TestSettingsFrameFits: at the default width no page, search field or
// button of the frame is cut off in any language, not even with the dot of
// an update and the number of the hits.
func TestSettingsFrameFits(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	d.taller = 3000
	u, th := d.u, d.u.th
	d.openSettings()
	for _, tag := range []string{i18n.English, "de", i18n.PseudoTag} {
		d.speak(tag)
		if tag == i18n.PseudoTag { // longer than any language: only the buttons
			u.setSettingsPage(d.gtx(), setPageTree)
			d.frame()
			d.frame()
			for _, x := range d.drawn() {
				if x.text == i18n.T("Move up") || x.text == i18n.T("Move down") {
					if w := th.TextWidth(d.gtx(), x.text) - 2*int(th.Pad); w > x.at.Dx() {
						t.Errorf("%q needs %d, has %v", x.text, w, x.at)
					}
				}
			}
			continue
		}
		u.setSettingsPage(d.gtx(), setPageLister)
		u.setSearchText("e") // hits on every page, a link to each
		d.settle()
		d.frame()
		texts := d.drawn()
		fits := func(s string, spare int) {
			t.Helper()
			i := slices.IndexFunc(texts, func(x drawnText) bool { return x.text == s })
			if i < 0 {
				t.Errorf("%s: %q is not drawn", tag, s)
				return
			}
			if w := th.TextWidth(d.gtx(), s) - 2*int(th.Pad) + spare; w > texts[i].at.Dx() {
				t.Errorf("%s: %q needs %d, has %v", tag, s, w, texts[i].at)
			}
		}
		for i, s := range setPageLabels() {
			spare := 0
			if i == setPageUpdates {
				spare = 16 // the dot
			}
			fits(s, spare)
		}
		label := th.TextWidth(d.gtx(), i18n.T("Search:")) + th.TextWidth(d.gtx(), "100") + 4*int(th.Pad)
		if label+40 > setSideDefaultWidth {
			t.Errorf("%s: the label of the search leaves %d for the text", tag, setSideDefaultWidth-label)
		}
		for k := range linkPages {
			if !u.setPanel.hits.linked(k) {
				t.Errorf("%s: no link to page %d", tag, setPageKeyboard+k)
				continue
			}
			fits(u.setPanel.hits.linkLabel(k), 0)
		}
		u.setSearchText("")
		d.settle()
		u.setSettingsPage(d.gtx(), setPageTree)
		d.frame()
		d.frame()
		texts = d.drawn()
		fits(i18n.T("Move up"), 0)
		fits(i18n.T("Move down"), 0)
	}
}

// TestSortLanguageList: each language of the interface has the same options,
// by name with ä beside a, and the schema keeps the order of English.
func TestSortLanguageList(t *testing.T) {
	en, de := sortLanguageList(i18n.English), func() *sortLanguages { useLanguage(t, "de"); return sortLanguageList("de") }()
	a, b := slices.Sorted(slices.Values(en.values)), slices.Sorted(slices.Values(de.values))
	if !slices.Equal(a, b) || slices.Equal(en.values, de.values) {
		t.Errorf("values %q and %q", en.values, de.values)
	}
	for i, v := range de.values {
		if !strings.HasSuffix(de.labels[i], " ("+v+")") {
			t.Errorf("%q is the label of %q", de.labels[i], v)
		}
	}
	at := func(v string) int { return slices.Index(de.values, v) }
	if de.values[0] != "und" || at("da") > at("de") || at("da") < at("zh") || de.names["sv"] != "Schwedisch (sv)" {
		t.Errorf("order %q", de.labels)
	}
	schema := settingsSchema().Properties["lister"].Properties["sortLanguage"].Examples
	for i, v := range en.values {
		if schema[i] != v {
			t.Fatalf("schema: %v at %d, want %s", schema[i], i, v)
		}
	}
	if s := sortLanguageEnglish("sv"); s != "Swedish (sv)" {
		t.Errorf("English name %q", s)
	}
}

// TestSettingsListLanguageChange: the filter of the long list finds a
// language by its name shown and by the English one; when the language of
// the interface changes, the cursor and the choice stay on their languages.
func TestSettingsListLanguageChange(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1, "lister": {"sortLanguage": "bn"}}`)
	d.taller = 3000
	u, p := d.u, &d.u.setPanel
	def := defIndex(t, "lister.sortLanguage")
	d.openSettings()
	u.setSettingsPage(d.gtx(), setPageLister)
	d.settle()
	l := &p.lists[def]
	gtx := d.gtx()
	gtx.Execute(key.FocusCmd{Tag: l.list.Tag()})
	d.settleFocus()
	value := func(i int) string {
		values, _ := settingDefs[def].choices(&u.settings)
		return values[i]
	}
	if v := value(l.Current()); v != "bn" {
		t.Fatalf("the cursor starts at %q", v)
	}
	d.key(key.NameDownArrow, 0) // Belarusian, in German far down as Weißrussisch
	cur := value(l.Current())
	for _, tag := range []string{"de", i18n.English, "de"} {
		d.speak(tag)
		d.frame()
		if a, b := value(l.Current()), value(l.value); a != cur || b != "bn" {
			t.Errorf("%s: cursor at %q, want %q; chosen %q", tag, a, cur, b)
		}
		texts := d.drawn()
		for _, s := range []string{sortLanguageList(tag).names[cur], i18n.Tf("%d of %d", len(l.shown), len(l.shown))} {
			if !slices.ContainsFunc(texts, func(x drawnText) bool { return x.text == s }) {
				t.Errorf("%s: %q is not in view", tag, s)
			}
		}
	}
	// Enter in the field in the frame after the change takes the option of
	// the cursor.
	gtx = d.gtx()
	gtx.Execute(key.FocusCmd{Tag: l.filter.Tag()})
	d.settleFocus()
	d.speak(i18n.English)
	u.settings.Appearance.Language = "de"
	if p := u.setLanguage(); p.err != nil {
		t.Fatal(p.err)
	}
	d.key(key.NameReturn, 0)
	if got := u.settings.Lister.SortLanguage; got != cur {
		t.Errorf("Enter chose %q, want %q", got, cur)
	}
	for _, q := range []string{"schwed", "swedish"} {
		l.filter.Set(q)
		d.frame()
		if len(l.shown) == 0 || value(l.shown[0]) != "sv" {
			t.Errorf("filter %q shows %v", q, l.shown)
		}
	}
	for _, q := range []string{"isländisch", "icelandic"} {
		if !u.searchHits(q).defs[def] {
			t.Errorf("the search does not find %q", q)
		}
	}
}

// TestSettingsFrameSearch: names of pages, the lists of page Tree and their
// rows are found by the text shown and by the English one.
func TestSettingsFrameSearch(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	u := d.u
	d.openSettings()
	d.speak("de")
	for _, c := range [][2]string{
		{"darstellung", "appearance"}, {"diagnose", "diagnostics"}, {"baum", "tree"},
		{"gruppen", "groups"}, {"netzwerk", "network"}, {"persönlicher ordner", "home"},
		{"tastatur", "keyboard"}, {"maus", "mouse"}, {"kontextmenü", "context menu"}, {"favoriten", "favorites"},
	} {
		a, b := u.searchHits(c[0]), u.searchHits(c[1])
		switch c[0] {
		case "darstellung", "diagnose":
			for i, s := range settingDefs {
				if english(setPageNames[s.page]) == strings.ToUpper(c[1][:1])+c[1][1:] && (!a.defs[i] || !b.defs[i]) {
					t.Errorf("%q: %s is found %v and %v", c, s.path, a.defs[i], b.defs[i])
				}
			}
		case "baum", "gruppen", "netzwerk":
			if !a.lists[listGroups] || !b.lists[listGroups] {
				t.Errorf("%q: the groups are found %v and %v", c, a.lists, b.lists)
			}
		case "persönlicher ordner":
			if !a.lists[listUserFolders] || !b.lists[listUserFolders] {
				t.Errorf("%q: the user folders are found %v and %v", c, a.lists, b.lists)
			}
		default:
			if a.linkPage != b.linkPage || a.linkPage == [linkPages]bool{} {
				t.Errorf("%q: links %v and %v", c, a.linkPage, b.linkPage)
			}
		}
	}
	for i, a := range setActions {
		if q := i18n.T(setPageNames[a.page]); !u.searchHits(searchQuery(q)).actions[i] {
			t.Errorf("%q does not find button %d", q, i)
		}
	}
	if !u.searchHits("backup").backups {
		t.Error("the list of the backups is not found by its page")
	}
}

// TestSettingsFrameChange: the frame of the open panel changes with the
// language; the page and the text of the search stay.
func TestSettingsFrameChange(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	d.taller = 3000
	u, p := d.u, &d.u.setPanel
	d.openSettings()
	u.setSettingsPage(d.gtx(), setPageDiagnostics)
	for _, c := range []struct {
		tag   string
		texts []string
	}{
		{"de", []string{"Einstellungen", "Suchen:", "Darstellung", "Läuft nicht."}},
		{i18n.English, []string{"Settings", "Search:", "Appearance", "Not running."}},
	} {
		d.speak(c.tag)
		texts := d.drawn()
		for _, s := range c.texts {
			if !slices.ContainsFunc(texts, func(x drawnText) bool { return x.text == s }) {
				t.Errorf("%s: %q is not drawn", c.tag, s)
			}
		}
		if p.pages.Value != setPageDiagnostics {
			t.Errorf("%s: page %d", c.tag, p.pages.Value)
		}
	}
	// The title of a warning, and the page above its hits.
	d.speak("de")
	u.setSearchText("ungeschützt")
	d.settle()
	d.frame()
	for _, s := range []string{"Sicherheitsrisiko", "Lister"} {
		if !slices.ContainsFunc(d.drawn(), func(x drawnText) bool { return x.text == s }) {
			t.Errorf("search: %q is not drawn", s)
		}
	}
	u.setSearchText("schriftgröße")
	d.settle()
	d.frame()
	n := 0
	for _, x := range d.drawn() {
		if x.text == "Darstellung" {
			n++ // in the list of pages and as a heading
		}
	}
	if n != 2 {
		t.Errorf("search: Darstellung is drawn %d times", n)
	}
	d.speak(i18n.English)
	if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Diagnostics PPROF", nil); err == nil || !strings.Contains(err.Error(), "the profiling server is not running") {
		t.Errorf("Diagnostics PPROF: %v", err)
	} else if useLanguage(t, "de"); !strings.Contains(i18n.ErrText(err), "Der Profiling-Server läuft nicht") {
		t.Errorf("in German: %q", i18n.ErrText(err))
	}
}

// failingAutostartReg and failingExplorerReg fail with an error of DuxNav.
type failingAutostartReg struct{ fakeAutostartReg }

func (*failingAutostartReg) Enable(string) error { return i18n.Errorf("Enter a name.") }

type failingExplorerReg struct{ fakeExplorerReg }

func (*failingExplorerReg) Enable(string, string) error { return i18n.Errorf("Enter a name.") }

// TestSystemErrorsGerman: the reason of a failed switch of the page System is
// shown in the language of the interface.
func TestSystemErrorsGerman(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	d.speak("de")
	u := d.u
	u.autostart.reg, u.explorer.reg = &failingAutostartReg{}, &failingExplorerReg{}
	for name, f := range map[string]func(bool){"autostart": u.switchAutostart, "explorer": u.switchExplorer} {
		f(true)
		d.waitFor(name, u.dlg.IsOpen)
		if u.dlg.Text != "Einen Namen eingeben." {
			t.Errorf("%s: %q", name, u.dlg.Text)
		}
		u.dlg.Close()
		u.dlgDone = nil
	}
}
