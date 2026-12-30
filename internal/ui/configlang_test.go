package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
)

// badConfig are configuration files with entries that are skipped.
var badConfig = map[string]string{
	keymapFile:      `{"version": 1, "nope": {}, "list": {"Foo+X": "Go UP"}, "tree": 5}`,
	toolbarsFile:    `{"version": 1, "nope": 1, "toolbars": [{"name": "T", "buttons": [{}]}]}`,
	contextMenuFile: `{"version": 1, "nope": 1, "entries": [{"separator": true, "folders": true}]}`,
}

// errText is the text of err as shown, "" for nil.
func errText(err error) string { return i18n.ErrText(err) }

// configDriver starts a window in language lang with the settings more and
// the other configuration files; root is its folder.
func configDriver(t *testing.T, lang, more string, files map[string]string) *uiDriver {
	t.Helper()
	resetLanguage(t)
	fakeSystemDark(t, true)
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	all := map[string]string{app.SettingsFile: `{"version": 1, "appearance": {"language": "` + lang + `"` + more + `}}`}
	for n, s := range files {
		all[n] = s
	}
	for n, s := range all {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Start(nil, t.TempDir())
	d.settle()
	return d
}

// brokenConfig are all files but settings.json, none of which can be read.
func brokenConfig() map[string]string {
	fs := map[string]string{}
	for _, n := range []string{sessionFile, app.FavoritesFile, tabGroupsFile, presetsFile, renamePresetsFile, filterPresetsFile, keymapFile, toolbarsFile, contextMenuFile} {
		fs[n] = `{`
	}
	return fs
}

// configMessages returns all messages about configuration files in the
// language lang.
func configMessages(t *testing.T, lang string) []asked {
	var all []asked
	start := func(name, more string, files map[string]string) *uiDriver {
		t.Helper()
		d := configDriver(t, lang, more, files)
		a := &asker{d: d}
		a.open(name, func() {})
		a.all[0].hint = errText(d.u.keymapState.locked)
		if s := errText(d.u.settingsLocked); s != "" {
			a.all[0].hint += s
		}
		all = append(all, a.all...)
		return d
	}
	start("start, unreadable", `, "theme": "none", "font": "NoSuchFont", "fontSize": 99`, brokenConfig())
	start("start, entries", "", badConfig)
	start("start, sort language", `}, "lister": {"sortLanguage": "not a tag"`, nil)
	start("start, theme file", `, "theme": "mine"`, map[string]string{themeFile("mine"): `{"version": 1, "base": "dark", "colors": {"nope": "#000000"}}`})
	start("start, theme unreadable", `, "theme": "mine"`, map[string]string{themeFile("mine"): `{`})

	d := configDriver(t, lang, "", nil)
	u, a := d.u, &asker{d: d}
	report := func(name string, f func()) {
		t.Helper()
		u.configErr = nil
		a.open(name, f)
	}
	for _, c := range []struct {
		file   string
		reload func()
	}{
		{app.SettingsFile, func() { u.reloadSettings(readSettings()) }},
		{app.FavoritesFile, func() { u.reloadFavorites(app.ReadFavorites()) }},
		{tabGroupsFile, func() { u.reloadTabGroups(readTabGroupsFile()) }},
		{presetsFile, func() { u.reloadPresets(readPresetsFile()) }},
		{renamePresetsFile, func() { u.reloadRenamePresets(readRenamePresetsFile()) }},
		{filterPresetsFile, func() { u.reloadFilterPresets(readFilterPresetsFile()) }},
		{keymapFile, func() { u.reloadKeymap(readKeymap()) }},
		{toolbarsFile, func() { u.reloadToolbars(readToolbars()) }},
		{contextMenuFile, func() { u.reloadContextMenu(readContextMenu()) }},
	} {
		if s, ok := badConfig[c.file]; ok {
			writeConfigFile(t, c.file, s)
			report(c.file+", entries", c.reload)
		}
		writeConfigFile(t, c.file, `{`)
		report(c.file+", unreadable", c.reload)
		m := &a.all[len(a.all)-1]
		switch c.file {
		case app.SettingsFile:
			m.hint = errText(u.settingsLocked)
			writeConfigFile(t, c.file, `{"version": 1, "appearance": {"language": "`+lang+`"}}`)
			u.reloadSettings(readSettings())
		case keymapFile:
			m.hint = errText(u.keymapState.locked)
		}
	}
	report("theme gone", func() {
		u.settings.Appearance.Theme = "none"
		applyTheme(u)
	})
	report("font gone", func() {
		u.settings.Appearance.Font = "NoSuchFont"
		applyFont(u)
	})
	report("font size", func() {
		u.settings.Appearance.FontSize = new(99)
		applyFontSize(u)
	})
	report("context menu waited", func() {
		r := readContextMenu()
		u.ctxMenuPending = &r
		u.takePendingCtxMenu()
	})
	report("toolbars changed", func() {
		u.toolbarsPending = &toolbarsRead{st: toolbarsState{exists: true}}
		u.takePendingToolbars()
	})
	report("context menu changed", func() {
		u.ctxMenuPending = &ctxMenuRead{st: ctxMenuState{exists: true}}
		u.takePendingCtxMenu()
	})
	report("favorites changed", func() {
		u.favoritesPending = &app.FavoritesRead{Exists: true}
		u.takePendingFavorites()
	})
	why := errors.New("why")
	for _, f := range []func(error){
		u.groupsSaver.failed, u.presetsSaver.failed, u.renamePresetsSaver.failed, u.filterPresetsSaver.failed, u.keymapSaver.failed,
		u.toolbarsSaver.failed, u.ctxMenuSaver.failed, u.settingsSaver.failed, u.favorites.OnSaveError,
	} {
		report(fmt.Sprint("not saved ", len(a.all)), func() {
			f(why)
			u.runPosted()
		})
	}
	return append(all, a.all...)
}

// TestConfigMessagesGerman: the messages about configuration files in
// German, word for word.
func TestConfigMessagesGerman(t *testing.T) {
	checkGolden(t, "config-de.txt", configMessages(t, "de"))
}

// TestConfigMessagesTranslated: every title and sentence is translated,
// only the reasons are not; the log has all of it in English.
func TestConfigMessagesTranslated(t *testing.T) {
	logged := captureLog(t)
	english := configMessages(t, "en")
	log1 := logged.take()
	qs := configMessages(t, i18n.PseudoTag)
	log2 := logged.take()
	for i, q := range qs {
		for _, s := range append([]string{q.dlg.Title}, q.dlg.Buttons...) {
			if !isPseudo(s) {
				t.Errorf("%s: %q is not translated", q.name, s)
			}
		}
		for s := range strings.SplitSeq(q.dlg.Text, "\n\n") {
			if rest := untranslated(s); rest != "" && !strings.HasPrefix(s, "colors.") {
				t.Errorf("%s: %q is not translated", q.name, rest)
			}
		}
		if (q.hint == "") != (english[i].hint == "") || q.hint != "" && !isPseudo(q.hint) {
			t.Errorf("%s: hint %q", q.name, q.hint)
		}
	}
	lines := func(s string) string {
		var out []string
		for l := range strings.SplitSeq(s, "\n") {
			if !strings.Contains(l, "language") {
				out = append(out, tempDir.ReplaceAllString(l, ""))
			}
		}
		return strings.Join(out, "\n")
	}
	if a, b := lines(log1), lines(log2); a != b || !strings.Contains(a, "The keys stay") && !strings.Contains(a, "The default keys are used") {
		t.Errorf("log in English:\n%s\nin the pseudo language:\n%s", a, b)
	}
}

var tempDir = regexp.MustCompile(`(?i)[A-Z]:[^ "]*Test[^ "]*`)

// TestConfigErrorCloses: the dialog about a file goes once it can be read,
// also if the language changed meanwhile; the file is not written, and the
// note in Settings follows the language.
func TestConfigErrorCloses(t *testing.T) {
	d := configDriver(t, "de", "", nil)
	u := d.u
	writeConfigFile(t, keymapFile, `{`)
	u.reloadKeymap(readKeymap())
	if !u.dlg.IsOpen() || u.dlg.Title != "Tasten" {
		t.Fatalf("dialog %q", u.dlg.Title)
	}
	if s := errText(u.keymapState.locked); !strings.Contains(s, "kann nicht gelesen werden") {
		t.Errorf("note %q", s)
	}
	d.speak("en")
	if s := errText(u.keymapState.locked); !strings.Contains(s, "cannot be read") {
		t.Errorf("note after the change %q", s)
	}
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, keymapFile)); string(b) != `{` {
		t.Errorf("the file was written: %s", b)
	}
	writeConfigFile(t, keymapFile, `{"version": 1}`)
	u.reloadKeymap(readKeymap())
	if u.dlg.IsOpen() || u.keymapState.locked != nil {
		t.Errorf("still %q, locked %v", u.dlg.Text, u.keymapState.locked)
	}
}

// TestConfigMessagesEnglish: the messages about configuration files in
// English, word for word.
func TestConfigMessagesEnglish(t *testing.T) {
	checkGolden(t, "config-en.txt", configMessages(t, "en"))
}

// TestConfigStartGerman: what is said at the start if settings.json cannot
// be read, once the language is known, and if session.json cannot be set
// aside; the note about the keys on the page "Keyboard".
func TestConfigStartGerman(t *testing.T) {
	files := map[string]string{sessionFile: `{`, keymapFile: `{`, sessionFile + ".bad": ""}
	for n := 2; n <= 99; n++ {
		files[fmt.Sprintf("%s.%d.bad", sessionFile, n)] = ""
	}
	d := configDriver(t, "de", "", files)
	u := d.u
	if s := u.dlg.Text; !strings.Contains(s, "Die Datei ließ sich nicht beiseitelegen (") {
		t.Errorf("session: %q", s)
	}
	if hs := u.keyPanelHints(); len(hs) != 1 || !strings.Contains(hs[0].text, "kann nicht gelesen werden") {
		t.Errorf("keys: %+v", hs)
	}
	writeConfigFile(t, app.SettingsFile, `{`)
	ps := u.loadSettings()
	useLanguage(t, "de")
	if len(ps) == 0 || !strings.Contains(errText(ps[0]), "Es gelten die Standardeinstellungen; die Datei") {
		t.Errorf("settings: %v", ps)
	}
	if s := errText(u.settingsLocked); !strings.Contains(s, "Es gelten die Standardeinstellungen; Ändern ist aus.") {
		t.Errorf("settings locked: %q", s)
	}
}
