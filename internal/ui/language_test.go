package ui

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// resetLanguage makes the interface English again after t: the language is
// that of the whole process.
func resetLanguage(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { i18n.Use(nil) })
}

// fakeSystemTexts makes the texts of system errors the same on every machine
// until t ends: Windows has German ones only with its German language files.
func fakeSystemTexts(t *testing.T) {
	t.Helper()
	i18n.SetSystemText(func(code uint32, _ string) string { return fmt.Sprint("Systemfehler ", code) })
	t.Cleanup(func() { i18n.SetSystemText(platform.ErrorText) })
}

// folderLabels returns the labels of the menu of the free area.
func (d *uiDriver) folderLabels() []string {
	var b menuBuilder
	d.u.folderMenu(&b, d.u.pane(0))
	return itemLabels(b.items)
}

// itemLabels returns the labels of items, separators left out.
func itemLabels(items []widget.MenuItem) []string {
	var out []string
	for _, it := range items {
		if !it.Separator {
			out = append(out, it.Label)
		}
	}
	return out
}

// TestSettingsLanguage: the language chosen on the page Appearance takes
// effect at once and is saved; settings.json changed outside sets it too
// and closes an open menu.
func TestSettingsLanguage(t *testing.T) {
	resetLanguage(t)
	d, file := setPanelDriver(t, `{"version": 1}`, "a.txt")
	u := d.u
	i := defIndex(t, "appearance.language")
	values, labels := languageOptions(&u.settings)
	if !slices.Equal(values, []string{"", "en", "de"}) || !slices.Equal(labels, []string{"System language (English)", "English", "Deutsch"}) {
		t.Fatalf("options %q %q", values, labels)
	}
	saved := func() any { return savedSettings(t, u, file)["appearance"].(map[string]any)["language"] }
	want := func(what, label string) {
		t.Helper()
		if got := d.folderLabels(); got[0] != label {
			t.Fatalf("%s: menu %q, want %q first", what, got, label)
		}
	}
	want("start", "Refresh")
	d.runBar("Settings PAGE=appearance")
	for n := 0; !u.setPanel.groups[i].Focused(); n++ { // Tab scrolls to it
		if n > 20 {
			t.Fatal("Tab does not reach Language")
		}
		d.key(key.NameTab, 0)
		d.settleFocus()
	}
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	want("Deutsch chosen", "Aktualisieren")
	if saved() != "de" {
		t.Fatalf("saved %v", saved())
	}
	if _, labels := languageOptions(&u.settings); !slices.Equal(labels, []string{"Systemsprache (English)", "English", "Deutsch"}) {
		t.Fatalf("labels in German %q", labels)
	}
	d.key(key.NameUpArrow, 0)
	want("English chosen", "Refresh")
	if saved() != "en" {
		t.Fatalf("saved %v", saved())
	}
	u.settingsSaver.wait() // see TestSettingsFontSize

	u.openMenu(&menuBuilder{items: []widget.MenuItem{{Label: "x"}}, acts: nil}, image.Pt(5, 5))
	d.frame()
	if !u.menu.IsOpen() {
		t.Fatal("no menu")
	}
	writeSettings(t, file, `{"version": 1, "appearance": {"language": "de"}}`)
	u.reloadSettings(readSettings())
	if u.menu.IsOpen() {
		t.Error("the menu in English stays open")
	}
	want("de from outside", "Aktualisieren")
	writeSettings(t, file, `{"version": 1}`)
	u.reloadSettings(readSettings())
	want("no value", "Refresh")
}

// TestSettingsLanguageSystem: without a value the language of the system
// counts, from the start and without a dialog, one chosen goes before it. The
// option for it saves null and takes effect at once, as the empty value of
// the command Settings does.
func TestSettingsLanguageSystem(t *testing.T) {
	resetLanguage(t)
	old := systemLanguages
	t.Cleanup(func() { systemLanguages = old })
	systemLanguages = func() []string { return []string{"fr-FR", "de-AT", "en-US"} }

	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	want := func(what, label string) {
		t.Helper()
		if got := d.folderLabels()[0]; got != label || u.dlg.IsOpen() {
			t.Fatalf("%s: menu %q, want %q; dialog %q", what, got, label, u.dlg.Text)
		}
	}
	saved := func() any {
		t.Helper()
		v, ok := savedSettings(t, u, file)["appearance"].(map[string]any)["language"]
		if !ok {
			t.Fatal("no language saved")
		}
		return v
	}
	want("start", "Aktualisieren")
	def := settingDefs[defIndex(t, "appearance.language")]
	if _, labels := languageOptions(&u.settings); labels[0] != "Systemsprache (Deutsch)" || def.valueIndex(&u.settings) != 0 {
		t.Fatalf("options %q, chosen %d", labels, def.valueIndex(&u.settings))
	}
	d.runBar("Settings appearance.language=en")
	want("English chosen", "Refresh")
	if v := saved(); v != "en" {
		t.Fatalf("saved %v", v)
	}
	if _, labels := languageOptions(&u.settings); labels[0] != "System language (Deutsch)" {
		t.Fatalf("options %q", labels)
	}
	d.runBar("Settings appearance.language=")
	want("system chosen", "Aktualisieren")
	if v := saved(); v != nil {
		t.Fatalf("saved %v", v)
	}
	u.settingsSaver.wait()
	for _, c := range []struct{ appearance, label string }{
		{`{"language": "en"}`, "Refresh"},
		{`{"language": null}`, "Aktualisieren"},
		{`{"language": "en"}`, "Refresh"},
		{`{}`, "Aktualisieren"},
	} {
		writeSettings(t, file, `{"version": 1, "appearance": `+c.appearance+`}`)
		u.reloadSettings(readSettings())
		want(c.appearance, c.label)
	}

	d, _ = setPanelDriver(t, `{"version": 1, "appearance": {"language": "en"}}`)
	u = d.u
	want("start with en", "Refresh")
}

// TestSettingsLanguageOther: a language of the file that is no option
// works if it has translations, else a dialog names it until it is fixed.
func TestSettingsLanguageOther(t *testing.T) {
	resetLanguage(t)
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	for _, c := range []struct{ tag, value, label, first, issue string }{
		{"de-AT", "de-AT", "de-AT (settings.json)", "Aktualisieren", ""},
		{"tlh", "tlh", "tlh (settings.json)", "Refresh", "appearance.language"},
		{"DE", "de", "Deutsch", "Aktualisieren", ""},
		{"not a tag", "not a tag", "not a tag (settings.json)", "Refresh", "appearance.language"},
		{i18n.PseudoTag, i18n.PseudoTag, "x-pseudo (settings.json)", "[Réfréšh···]", ""},
	} {
		writeSettings(t, file, `{"version": 1, "appearance": {"language": "`+c.tag+`"}}`)
		u.reloadSettings(readSettings())
		values, labels := languageOptions(&u.settings)
		k := settingDefs[defIndex(t, "appearance.language")].valueIndex(&u.settings)
		if values[k] != c.value || labels[k] != c.label {
			t.Errorf("%s: option %q %q", c.tag, values[k], labels[k])
		}
		if got := d.folderLabels()[0]; got != c.first {
			t.Errorf("%s: menu %q, want %q", c.tag, got, c.first)
		}
		if open := u.dlg.IsOpen(); open != (c.issue != "") || open && !strings.Contains(u.dlg.Text, c.issue) {
			t.Errorf("%s: dialog %v %q", c.tag, open, u.dlg.Text)
		}
	}
}

// TestSettingsLanguageStart: the language is there from the start; one
// without translations is English and named in the start dialog, once.
func TestSettingsLanguageStart(t *testing.T) {
	resetLanguage(t)
	d, _ := setPanelDriver(t, `{"version": 1, "appearance": {"language": "de"}}`)
	if got := d.folderLabels()[0]; got != "Aktualisieren" || d.u.dlg.IsOpen() {
		t.Fatalf("de: %q, dialog %q", got, d.u.dlg.Text)
	}
	d, file := setPanelDriver(t, `{"version": 1, "appearance": {"language": "tlh"}}`)
	u := d.u
	if got := d.folderLabels()[0]; got != "Refresh" {
		t.Fatalf("tlh: %q", got)
	}
	if u.dlg.Title != "Configuration" || !strings.Contains(u.dlg.Text, "appearance.language") {
		t.Fatalf("dialog %q %q", u.dlg.Title, u.dlg.Text)
	}
	u.dlg.Close()
	u.nextDialog()
	writeSettings(t, file, `{"version": 1, "appearance": {"language": "tlh"}, "tabs": {"wheelDown": "right"}}`)
	u.reloadSettings(readSettings())
	if u.dlg.IsOpen() || len(u.dlgQueue) != 0 {
		t.Fatalf("reported again: %q", u.dlg.Text)
	}
}

// TestMenusTranslated: all texts of menus.go are translated: in the
// language for tests only the parts of other files (I1d) and names of the
// user have no brackets.
func TestMenusTranslated(t *testing.T) {
	resetLanguage(t)
	d := ctxMenuDriver(t, `{"version": 1, "entries": [{"text": "Own entry", "folders": true, "command": "Go UP"}]}`, "a.txt", "b.txt")
	u := d.u
	u.ws.Dual = true
	l := u.lister()
	u.ws.Panes[1].Lister().Navigate(t.TempDir())
	d.settle()
	testClip(t).WriteFiles([]string{l.Join("a.txt")}, false) // "Paste into folder" shows
	useLanguage(t, i18n.PseudoTag)
	seen := 0
	check := func(what string, items []widget.MenuItem, names ...string) {
		t.Helper()
		seen += checkPseudo(t, what, items, names...)
	}
	// ctxMenuOn waits for nothing: the entries of the shell are not there.
	menu := func(names ...string) []widget.MenuItem {
		t.Helper()
		d.ctxMenuOn(names...)
		items := slices.Clone(u.menu.Menu(0).Items)
		d.closeCtxMenu()
		return items
	}
	check("file", menu("a.txt"), "Own entry")
	check("files", menu("a.txt", "b.txt"), "Own entry")
	check("folder", menu("d"), "Own entry")
	u.presets, u.groups = []viewPreset{{Name: "vp"}}, []TabGroup{{Name: "tg"}}
	for _, err := range []error{nil, errors.New("bad")} {
		u.presetsErr, u.groupsErr = err, err
		var b menuBuilder
		u.folderMenu(&b, u.pane(0))
		check("free area", b.items, "vp")
		for _, tab := range []int{-1, 0} {
			u.tabMenu(0, tab, image.Pt(5, 5))
			check("tab", u.menu.Menu(0).Items, "vp", "tg")
			u.menu.Close()
		}
	}
	u.presetsErr, u.groupsErr = nil, nil
	u.favorites.Items = append(u.favorites.Items, app.Favorite{Name: "Mine", Path: l.Path})
	for range 2 { // Remove this folder, then Add this folder
		u.favoritesMenu(u.pane(0), image.Pt(5, 5))
		check("favorites", u.menu.Menu(0).Items, "Mine")
		u.menu.Close()
		u.favorites.Items = nil
	}
	if seen < 200 {
		t.Errorf("only %d items looked at", seen)
	}

	searchHere(t, d, "Search NAME=a.txt")
	check("hit", menu(d.u.lister().Entry(0).Name), "Own entry")
}

// TestBinMenuTranslated: the menus of the recycle bin are in German.
func TestBinMenuTranslated(t *testing.T) {
	resetLanguage(t)
	d, items, _, _ := binOther(t, `C:\docs\a.txt`)
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
	got := d.ctxMenuOn(items[0])
	for _, want := range []string{"Wiederherstellen", "Im anderen Lister wiederherstellen", "Endgültig löschen", "Pfad kopieren"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	d.closeCtxMenu()
	if got := d.folderLabels(); !slices.Contains(got, "Papierkorb leeren") {
		t.Errorf("free area %q", got)
	}
}
