package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// wantTheme fails unless the window and its job windows have the colors c.
func wantTheme(t *testing.T, u *Window, what string, c theme.Colors) {
	t.Helper()
	if u.th.Colors != c || u.th.Theme.Bg != c.Bg || u.jobColors() != c {
		t.Fatalf("%s: window bg %v, job windows bg %v, want %v", what, u.th.Bg, u.jobColors().Bg, c.Bg)
	}
}

// fakeSystemDark makes the system report dark (or light) mode for the
// rest of the test.
func fakeSystemDark(t *testing.T, dark bool) {
	t.Helper()
	old := systemDarkMode
	systemDarkMode = func() (bool, bool) { return dark, true }
	t.Cleanup(func() { systemDarkMode = old })
}

// TestSettingsTheme: the theme chosen on the page Appearance colors the
// windows at once and is saved; settings.json changed outside switches it
// too; an unknown name keeps the colors, with a dialog, and the panel
// shows it.
func TestSettingsTheme(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	wantTheme(t, u, "start (system, dark)", theme.DarkColors())
	i := defIndex(t, "appearance.theme")
	d.runBar("Settings PAGE=appearance")
	if !u.setPanel.show || u.setPanel.pages.Value != setPageAppearance {
		t.Fatalf("Settings PAGE=appearance: shown %v, page %d", u.setPanel.show, u.setPanel.pages.Value)
	}
	if got := settingValue(settingDefs[i], &u.settings); got != app.ThemeSystem {
		t.Fatalf("panel shows %q without a theme", got)
	}
	d.click(d.optionPoint(i, 2))
	wantTheme(t, u, "light chosen", theme.LightColors())
	if m := savedSettings(t, u, file); m["appearance"].(map[string]any)["theme"] != app.ThemeLight {
		t.Fatalf("saved %v", m)
	}
	d.click(d.optionPoint(i, 1))
	wantTheme(t, u, "dark chosen", theme.DarkColors())
	u.settingsSaver.wait() // see TestSettingsFontSize

	writeSettings(t, file, `{"version": 1, "appearance": {"theme": "light"}}`)
	u.reloadSettings(readSettings())
	wantTheme(t, u, "light from outside", theme.LightColors())
	writeSettings(t, file, `{"version": 1, "appearance": {"theme": "neon"}}`)
	u.reloadSettings(readSettings())
	wantTheme(t, u, "unknown (colors stay)", theme.LightColors())
	if got := settingValue(settingDefs[i], &u.settings); got != "neon" {
		t.Fatalf("panel shows %q for an unknown theme", got)
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Theme" || !strings.Contains(u.dlg.Text, `"neon"`) {
		t.Fatalf("dialog %v %q %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text)
	}
}

// TestSettingsThemeStart: the theme of settings.json is there from the
// first frame; System with the system's mode at start.
func TestSettingsThemeStart(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1, "appearance": {"theme": "light"}}`)
	wantTheme(t, d.u, "light", theme.LightColors())

	d, _ = setPanelDriver(t, `{"version": 1, "appearance": {"theme": "system"}}`)
	wantTheme(t, d.u, "system, dark", theme.DarkColors())
	fakeSystemDark(t, false)
	d, _ = setPanelDriver(t, `{"version": 1, "appearance": {"theme": "system"}}`)
	wantTheme(t, d.u, "system, light", theme.LightColors())
}

// TestSettingsThemeSystem: System follows a change of the system's mode,
// reported by the watcher; Dark and Light do not.
func TestSettingsThemeSystem(t *testing.T) {
	changed := make(chan func(), 1)
	old := watchSystemDarkMode
	watchSystemDarkMode = func(ctx context.Context, f func()) error {
		changed <- f
		<-ctx.Done()
		return nil
	}
	t.Cleanup(func() { watchSystemDarkMode = old })
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	t.Cleanup(u.watchSystemTheme())
	notify := <-changed

	fakeSystemDark(t, false)
	notify()
	d.settle()
	wantTheme(t, u, "system turned light", theme.LightColors())

	writeSettings(t, file, `{"version": 1, "appearance": {"theme": "dark"}}`)
	u.reloadSettings(readSettings())
	wantTheme(t, u, "dark chosen", theme.DarkColors())
	fakeSystemDark(t, true)
	notify()
	d.settle()
	fakeSystemDark(t, false)
	notify()
	d.settle()
	wantTheme(t, u, "dark, system light", theme.DarkColors())

	writeSettings(t, file, `{"version": 1, "appearance": {"theme": "system"}}`)
	u.reloadSettings(readSettings())
	wantTheme(t, u, "back to system (light)", theme.LightColors())
}

// TestReadSystemDark: a system that does not say counts as dark.
func TestReadSystemDark(t *testing.T) {
	old := systemDarkMode
	t.Cleanup(func() { systemDarkMode = old })
	for _, c := range []struct{ dark, ok, want bool }{{true, true, true}, {false, true, false}, {false, false, true}} {
		systemDarkMode = func() (bool, bool) { return c.dark, c.ok }
		if got := readSystemDark(); got != c.want {
			t.Errorf("dark %v, ok %v: %v", c.dark, c.ok, got)
		}
	}
}
