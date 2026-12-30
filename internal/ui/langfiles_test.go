package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// poFile is a file with translations: pairs of a text and its translation.
func poFile(pairs ...string) string {
	s := "msgid \"\"\nmsgstr \"Plural-Forms: nplurals=2; plural=(n > 1);\\n\"\n"
	for i := 0; i < len(pairs); i += 2 {
		s += fmt.Sprintf("\nmsgid %q\nmsgstr %q\n", pairs[i], pairs[i+1])
	}
	return s
}

// langDriver starts DuxNav with settings.json (data) and own translations by
// file name.
func langDriver(t *testing.T, data string, files map[string]string) (d *uiDriver, file string) {
	t.Helper()
	resetLanguage(t)
	t.Cleanup(func() { ownLanguages, langReport = nil, "" })
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	for name, s := range files {
		writeLang(t, name, s)
	}
	file = filepath.Join(dir, app.SettingsFile)
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	d = newDriver(t)
	d.u.Start(nil, t.TempDir())
	d.settle()
	t.Cleanup(d.u.settingsSaver.wait)
	return d, file
}

// writeLang writes a file of the folder lang; "" removes it.
func writeLang(t *testing.T, name, data string) {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, langDir, name)
	if data == "" {
		err = testtemp.Remove(path)
	} else if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
		err = os.WriteFile(path, []byte(data), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

const chooseFr = `{"version": 1, "appearance": {"language": "fr"}}`

// TestOwnLanguage: an own file is a language from the start and an option;
// what it lacks is English. One of a built-in language replaces single texts
// and is no option of its own.
func TestOwnLanguage(t *testing.T) {
	d, _ := langDriver(t, chooseFr, map[string]string{
		"fr.po": poFile("Refresh", "Actualiser"), "pt_BR.po": poFile("Refresh", "Atualizar"), "de.po": poFile("Refresh", "Neu lesen"), "en.po": poFile("Refresh", "Reload")})
	u := d.u
	first := func(want string) {
		t.Helper()
		if got := d.folderLabels()[0]; got != want || u.dlg.IsOpen() {
			t.Fatalf("menu %q, want %q; dialog %q", got, want, u.dlg.Text)
		}
	}
	first("Actualiser")
	if got := i18n.T("Settings"); got != "Settings" {
		t.Errorf("a missing text is %q", got)
	}
	values, labels := languageOptions(&u.settings)
	if !slices.Equal(values, []string{"", "en", "de", "fr", "pt-BR"}) ||
		!slices.Equal(labels[1:], []string{"English", "Deutsch", "français (lang/fr.po)", "português (lang/pt_BR.po)"}) {
		t.Errorf("options %q %q", values, labels)
	}
	d.runBar("Settings appearance.language=de")
	first("Neu lesen")
	if got := i18n.T("Settings"); got != "Einstellungen" {
		t.Errorf("a built-in text is %q", got)
	}
	d.runBar("Settings appearance.language=pt-BR")
	first("Atualizar")
	d.runBar("Settings appearance.language=en")
	first("Reload")

	old := systemLanguages
	t.Cleanup(func() { systemLanguages = old })
	systemLanguages = func() []string { return []string{"fr-CA", "de-DE"} }
	d.runBar("Settings appearance.language=")
	first("Actualiser")
	if _, labels := languageOptions(&u.settings); labels[0] != "System language (français)" {
		t.Errorf("system option %q", labels[0])
	}
}

// TestOwnLanguageMistakes: mistakes in the chosen language are in the start
// dialog, at most ten one by one, those of others are not.
func TestOwnLanguageMistakes(t *testing.T) {
	pairs := []string{"Refresh", "Actualiser"}
	for i := range 12 {
		pairs = append(pairs, fmt.Sprintf("text %d of %%d", i), "sans")
	}
	files := map[string]string{"fr.po": poFile(pairs...), "sv.po": "msgid \"broken"}
	d, _ := langDriver(t, chooseFr, files)
	text := d.u.dlg.Text
	if d.u.dlg.Title != "Configuration" || !strings.Contains(text, "These translations are left out:\nlang/fr.po:7: \"text 0 of %d\"") ||
		strings.Count(text, "lang/fr.po:") != 10 || !strings.HasSuffix(text, "… and 2 more") || strings.Contains(text, "sv.po") {
		t.Errorf("dialog %q %q", d.u.dlg.Title, text)
	}
	if got := d.folderLabels()[0]; got != "Actualiser" {
		t.Errorf("menu %q", got)
	}
	d, _ = langDriver(t, `{"version": 1}`, files)
	if d.u.dlg.IsOpen() {
		t.Errorf("dialog about a language not chosen: %q", d.u.dlg.Text)
	}
	// Both kinds in one dialog.
	d, _ = langDriver(t, `{"version": 1, "appearance": {"language": "pt-BR"}}`, map[string]string{"pt.po": "msgid \"broken", "pt-BR.po": poFile("a %d", "b")})
	if text := d.u.dlg.Text; !strings.Contains(text, "cannot be used, its texts are left out:\nlang/pt.po:1:") || !strings.Contains(text, "\n\nThese translations are left out:\nlang/pt-BR.po:4:") {
		t.Errorf("dialog %q", text)
	}
}

// watchLang starts the watcher of the folder lang until the test ends and
// waits until it is registered.
func (d *uiDriver) watchLang() {
	d.t.Helper()
	k := watchKey(filepath.Join(filepath.Dir(d.u.settingsPath), langDir))
	d.t.Cleanup(d.u.watchLang())
	d.waitFor("the watcher", func() bool {
		watched.mu.Lock()
		defer watched.mu.Unlock()
		return watched.n[k] > 0
	})
}

// TestLangWatch: files take effect while DuxNav runs: a changed text, a
// mistake (one dialog, which goes away), a broken file, a deleted, renamed
// and new one; one of another language changes nothing but the options.
func TestLangWatch(t *testing.T) {
	settle, gone := langSettle, configGoneRecheck
	langSettle, configGoneRecheck = 10*time.Millisecond, 30*time.Millisecond
	t.Cleanup(func() { langSettle, configGoneRecheck = settle, gone })
	good := poFile("Refresh", "Actualiser", "%d files", "%d fichiers")
	d, _ := langDriver(t, chooseFr, map[string]string{"fr.po": good})
	u := d.u
	d.watchLang()
	menu := func(what, want string, dialog bool) {
		t.Helper()
		d.waitFor(what, func() bool { return d.folderLabels()[0] == want && u.dlg.IsOpen() == dialog })
	}
	menu("start", "Actualiser", false)
	writeLang(t, "fr.po", poFile("Refresh", "Rafraîchir"))
	menu("changed", "Rafraîchir", false)

	writeLang(t, "fr.po", poFile("Refresh", "Relire", "%d files", "fichiers"))
	menu("a mistake", "Relire", true)
	if u.dlg.Title != "Language" || !strings.Contains(u.dlg.Text, `lang/fr.po:7: "%d files"`) {
		t.Fatalf("dialog %q %q", u.dlg.Title, u.dlg.Text)
	}
	u.dlg.Close()
	u.nextDialog()
	writeLang(t, "fr.po", poFile("Refresh", "Encore", "%d files", "fichiers"))
	menu("the same mistake, reported once", "Encore", false)
	writeLang(t, "fr.po", good)
	menu("repaired", "Actualiser", false)
	writeLang(t, "fr.po", "msgid \"broken")
	menu("broken", "Refresh", true)
	writeLang(t, "fr.po", good)
	menu("repaired, the dialog goes away", "Actualiser", false)

	writeLang(t, "fr.po", "")
	menu("deleted", "Refresh", true)
	if !strings.Contains(u.dlg.Text, "appearance.language") {
		t.Fatalf("dialog %q", u.dlg.Text)
	}
	writeLang(t, "fr_FR.po", good) // more special than fr: not for it
	d.waitFor("an option", func() bool { v, _ := languageOptions(&u.settings); return slices.Contains(v, "fr-FR") })
	menu("another language", "Refresh", true)
	dir := filepath.Join(filepath.Dir(u.settingsPath), langDir)
	if err := testtemp.Rename(filepath.Join(dir, "fr_FR.po"), filepath.Join(dir, "fr.po")); err != nil {
		t.Fatal(err)
	}
	menu("renamed", "Actualiser", false)

	// An open menu stays: nothing of the chosen language changed.
	u.folderAreaMenuForTest(t)
	writeLang(t, "sv.po", "msgid \"broken")
	d.waitFor("another option", func() bool { v, _ := languageOptions(&u.settings); return slices.Contains(v, "sv") })
	if !u.menu.IsOpen() || u.dlg.IsOpen() {
		t.Errorf("menu open %v, dialog %q", u.menu.IsOpen(), u.dlg.Text)
	}
}

// folderAreaMenuForTest opens a menu that a change of the language closes.
func (u *Window) folderAreaMenuForTest(t *testing.T) {
	t.Helper()
	u.tabMenu(0, 0, image.Pt(5, 5))
	if !u.menu.IsOpen() {
		t.Fatal("no menu")
	}
}

// TestLangTemplate: the template is written once and again only if it is
// another one.
func TestLangTemplate(t *testing.T) {
	langDriver(t, `{"version": 1}`, nil)
	dir, _ := config.Dir()
	path := filepath.Join(dir, langDir, i18n.TemplateFile)
	writeLangTemplate()
	want, err := i18n.Template()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(want) {
		t.Fatalf("%d bytes, %v", len(got), err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	writeLangTemplate()
	if fi, err := os.Stat(path); err != nil || !fi.ModTime().Equal(old) {
		t.Errorf("written again: %v", err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeLangTemplate()
	if got, err := os.ReadFile(path); err != nil || string(got) != string(want) {
		t.Errorf("not repaired: %d bytes, %v", len(got), err)
	}
}

// TestLangFolderButton: the button closes the panel and shows the folder in a
// new tab, the cursor on the template.
func TestLangFolderButton(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	writeLangTemplate()
	writeLang(t, "de.po", poFile("Refresh", "Neu lesen")) // the first in the list
	k := slices.IndexFunc(setActions[:], func(a setAction) bool { return a.label == "Own translations" })
	d.openSettings()
	d.search("own translations") // alone in the form, so it is in sight
	d.clickAction(k)
	d.waitFor("the template", func() bool {
		e, ok := u.lister().CursorEntry()
		return ok && e.Name == i18n.TemplateFile
	})
	if want := filepath.Join(filepath.Dir(file), langDir); u.setPanel.show || !app.SamePath(u.lister().Path, want) || len(u.ws.Panes[u.ws.Active].Tabs) != 2 {
		t.Errorf("panel %v, folder %q", u.setPanel.show, u.lister().Path)
	}
}

// TestOwnLanguageTitle: a translation with a zero in it, which Windows takes in
// no title, is left out with a dialog; the others of the file count.
func TestOwnLanguageTitle(t *testing.T) {
	d, _ := langDriver(t, `{"version": 1, "appearance": {"language": "de"}}`, map[string]string{
		"de.po": poFile("Refresh", "Neu lesen") + "\nmsgid \"This PC\"\nmsgstr \"Dieser\000 PC\"\n"})
	if text := d.u.dlg.Text; !strings.Contains(text, "lang/de.po:7: \"This PC\": the control character U+0000 is not allowed") {
		t.Errorf("dialog %q", text)
	}
	d.u.lister().Navigate(app.ThisPC)
	d.settle()
	if d.u.title != "DuxNav – Dieser PC" {
		t.Errorf("title %q", d.u.title)
	}
	if got := d.folderLabels()[0]; got != "Neu lesen" {
		t.Errorf("menu %q", got)
	}
}
