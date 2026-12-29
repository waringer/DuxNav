package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// mineTheme is a light theme with red folder names and an entry left out.
const mineTheme = `{"name": "Mine", "base": "light", "colors": {"fgDir": "#c00000", "nope": "#000000"}}`

// mineColors are the colors of mineTheme.
func mineColors() theme.Colors {
	c := theme.LightColors()
	c.FgDir = color.NRGBA{R: 0xc0, A: 0xff}
	return c
}

// writeTheme writes themes/<id>/theme.json in the configuration folder of
// the test; data "" deletes the folder.
func writeTheme(t *testing.T, id, data string) {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	td := filepath.Join(dir, themesDir, id)
	if data == "" {
		if err := testtemp.RemoveAll(td); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll(td, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(td, theme.FileName), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// themeDriver starts a window with settings.json data and the own themes
// of themes (id: theme.json).
func themeDriver(t *testing.T, data string, themes map[string]string) (*uiDriver, string) {
	t.Helper()
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	for id, th := range themes {
		writeTheme(t, id, th)
	}
	file := filepath.Join(dir, app.SettingsFile)
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Start(nil, t.TempDir())
	d.u.toolbarOff = true
	d.settle()
	t.Cleanup(d.u.settingsSaver.wait)
	return d, file
}

// TestThemeStart: an own theme chosen in settings.json colors the windows
// from the start; entries left out are named in the start dialog. The
// folder themes is created.
func TestThemeStart(t *testing.T) {
	d, _ := themeDriver(t, `{"version": 1, "appearance": {"theme": "mine"}}`, map[string]string{"mine": mineTheme})
	u := d.u
	wantTheme(t, u, "mine", mineColors())
	if !u.dlg.IsOpen() || u.dlg.Title != "Configuration" || !strings.Contains(u.dlg.Text, "themes/mine/theme.json") || !strings.Contains(u.dlg.Text, "colors.nope") {
		t.Fatalf("dialog %v %q %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text)
	}
	// Reported at the start: not again on reading the list again.
	u.dlg.Close()
	u.nextDialog()
	u.applyThemeList(readThemeList())
	if u.dlg.IsOpen() || len(u.dlgQueue) != 0 {
		t.Fatalf("reported again: %q", u.dlg.Text)
	}

	d, _ = setPanelDriver(t, `{"version": 1}`)
	dir, _ := config.Dir()
	if fi, err := os.Stat(filepath.Join(dir, themesDir)); err != nil || !fi.IsDir() {
		t.Fatalf("themes not created: %v", err)
	}
	if d.u.dlg.IsOpen() || len(customThemes) != 0 {
		t.Fatalf("dialog %q, themes %v", d.u.dlg.Text, customThemes)
	}
}

// TestThemeStartMissing: an own theme without its file, or one that cannot
// be read, gives the colors of System at start and a dialog; the choice
// stays.
func TestThemeStartMissing(t *testing.T) {
	fakeSystemDark(t, false)
	for _, c := range []struct{ name, theme, want string }{
		{"missing", "", "has no file themes/gone/theme.json"},
		{"broken", `{`, "themes/gone/theme.json cannot be used"},
	} {
		themes := map[string]string{}
		if c.theme != "" {
			themes["gone"] = c.theme
		}
		d, _ := themeDriver(t, `{"version": 1, "appearance": {"theme": "gone"}}`, themes)
		u := d.u
		wantTheme(t, u, c.name, theme.LightColors())
		if u.dlg.Title != "Configuration" || !strings.Contains(u.dlg.Text, c.want) || !strings.Contains(u.dlg.Text, "light or dark mode") {
			t.Fatalf("%s: dialog %q %q", c.name, u.dlg.Title, u.dlg.Text)
		}
		if got := themeName(&u.settings); got != "gone" {
			t.Fatalf("%s: chosen %q", c.name, got)
		}
	}
}

// TestThemePanel: the page Appearance offers the own themes after the
// built-in ones; a click colors the windows and saves the folder's name;
// choosing another theme takes its dialog away.
func TestThemePanel(t *testing.T) {
	// Dark is a built-in choice: the folder is left out.
	d, file := themeDriver(t, `{"version": 1}`, map[string]string{"mine": mineTheme, "b": `{}`, "Dark": `{}`})
	u := d.u
	i := defIndex(t, "appearance.theme")
	values, labels := themeOptions(&u.settings)
	if !slices.Equal(values, []string{"system", "dark", "light", "b", "mine"}) || labels[4] != "Mine (themes/mine/theme.json)" || labels[3] != "b (themes/b/theme.json)" {
		t.Fatalf("options %q %q", values, labels)
	}
	d.runBar("Settings PAGE=appearance")
	d.click(d.optionPoint(i, 4))
	wantTheme(t, u, "mine chosen", mineColors())
	if m := savedSettings(t, u, file); m["appearance"].(map[string]any)["theme"] != "mine" {
		t.Fatalf("saved %v", m)
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Theme" || !strings.Contains(u.dlg.Text, "colors.nope") {
		t.Fatalf("dialog %v %q %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text)
	}
	u.settings.Appearance.Theme = app.ThemeDark
	applyTheme(u)
	if u.dlg.IsOpen() {
		t.Fatalf("dialog stays: %q", u.dlg.Text)
	}
	wantTheme(t, u, "dark", theme.DarkColors())
}

// TestThemeSchema: the schema of theme files names every token with a
// pattern and the dark color as example; a theme file points at it two
// folders up.
func TestThemeSchema(t *testing.T) {
	s := configSchemas[theme.FileName]()
	colors := s.Properties["colors"]
	if colors == nil || len(colors.Properties) != len(theme.Tokens()) || colors.AdditionalProperties != false || s.AdditionalProperties != false {
		t.Fatalf("colors %+v", colors)
	}
	bg := colors.Properties["bg"]
	if bg.Pattern == "" || bg.Description != theme.TokenHelp["bg"] || len(bg.Examples) != 1 || bg.Examples[0] != theme.FormatColor(theme.DarkColors().Bg) {
		t.Fatalf("bg %+v", bg)
	}
	icons := s.Properties["icons"]
	if icons == nil || len(icons.Properties) != len(uiicons.All) || icons.AdditionalProperties != false {
		t.Fatalf("icons %+v", icons)
	}
	if fav := icons.Properties[uiicons.NavFavorite]; fav.Pattern == "" || len(fav.Examples) != 1 || fav.Examples[0] != "tabler:star" {
		t.Fatalf("nav.favorite %+v", fav)
	}
	if !slices.Equal(s.Properties["base"].Enum, []any{theme.Dark, theme.Light}) {
		t.Fatalf("base %+v", s.Properties["base"])
	}
	if themeSchemaRef != "../../schemas/theme.schema.json" || !strings.Contains(s.Properties["$schema"].Description, themeSchemaRef) {
		t.Fatalf("ref %q", themeSchemaRef)
	}
	if s := settingsSchema().Properties["appearance"].Properties["theme"]; s.Enum != nil || s.Type != "string" {
		t.Fatalf("appearance.theme %+v", s)
	}
}

// watchThemes starts the watchers of the folder themes, with the theme mine
// in it, until the test ends and waits until they are registered.
func (d *uiDriver) watchThemes() {
	d.t.Helper()
	themes := filepath.Join(filepath.Dir(d.u.settingsPath), themesDir)
	d.t.Cleanup(d.u.watchThemes())
	d.waitFor("the watchers", func() bool {
		watched.mu.Lock()
		defer watched.mu.Unlock()
		return watched.n[watchKey(themes)] > 0 && watched.n[watchKey(filepath.Join(themes, "mine"))] > 0
	})
}

// TestThemeWatch: changes of the folder themes take effect while DuxNav
// runs: a changed file, a broken one (the colors stay, with a dialog), a
// new folder, and the chosen one deleted.
func TestThemeWatch(t *testing.T) {
	old := themesSettle
	themesSettle = 10 * time.Millisecond
	t.Cleanup(func() { themesSettle = old })
	ok := `{"base": "light", "colors": {"fgDir": "#c00000"}}`
	d, _ := themeDriver(t, `{"version": 1, "appearance": {"theme": "mine"}}`, map[string]string{"mine": ok})
	u := d.u
	d.watchThemes()
	d.settle()
	wantTheme(t, u, "start", mineColors())
	if u.dlg.IsOpen() {
		t.Fatalf("dialog %q", u.dlg.Text)
	}

	writeTheme(t, "mine", `{"base": "light", "colors": {"fgDir": "#00c000"}}`)
	green := theme.LightColors()
	green.FgDir = color.NRGBA{G: 0xc0, A: 0xff}
	d.waitFor("changed colors", func() bool { return u.th.Colors == green })
	wantTheme(t, u, "changed", green)

	writeTheme(t, "mine", `{"base": "light", "colors": {"fgDir": "#00c000"`)
	d.waitFor("dialog of the broken file", func() bool { return u.dlg.IsOpen() })
	if u.dlg.Title != "Theme" || !strings.Contains(u.dlg.Text, "cannot be used") || !strings.Contains(u.dlg.Text, "stay as they were") {
		t.Fatalf("dialog %q %q", u.dlg.Title, u.dlg.Text)
	}
	wantTheme(t, u, "broken", green)
	writeTheme(t, "mine", ok)
	d.waitFor("repaired", func() bool { return !u.dlg.IsOpen() && u.th.Colors == mineColors() })

	writeTheme(t, "other", `{"name": "Other"}`)
	d.waitFor("new folder", func() bool { _, ok := findTheme(customThemes, "other"); return ok })

	writeTheme(t, "mine", "")
	d.waitFor("dialog of the deleted theme", func() bool { return u.dlg.IsOpen() })
	if !strings.Contains(u.dlg.Text, "has no file themes/mine/theme.json") {
		t.Fatalf("dialog %q", u.dlg.Text)
	}
	wantTheme(t, u, "deleted", mineColors())
	if values, labels := themeOptions(&u.settings); values[len(values)-1] != "mine" || labels[len(labels)-1] != "mine (settings.json, missing)" {
		t.Fatalf("options %q %q", values, labels)
	}
	writeTheme(t, "mine", ok)
	d.waitFor("back", func() bool { return !u.dlg.IsOpen() })
}
