package ui

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/font"
)

// wantFont fails unless the window and its job windows use the font face.
func wantFont(t *testing.T, u *Window, what, face string) {
	t.Helper()
	if u.th.Theme.Face != font.Typeface(face+", Go") || u.jobFace() != face {
		t.Fatalf("%s: face %q, job windows %q; want %q", what, u.th.Theme.Face, u.jobFace(), face)
	}
}

// TestSettingsFont: the font chosen in the list of the page Appearance takes
// effect at once and is saved by its name, the system default as null; a
// font of settings.json changed outside is used whatever its case, and one
// that is not installed is the font of the system, with a dialog that goes
// once it is fixed and an option of its own.
func TestSettingsFont(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	d.settle() // the names of the fonts, read in a goroutine
	wantFont(t, u, "start", systemFont())
	i := defIndex(t, "appearance.font")
	values, labels := fontOptions(&u.settings)
	if want := append([]string{"", "Go"}, fakeFonts...); !slices.Equal(values, want) ||
		labels[0] != "System default ("+systemFont()+")" || labels[1] != "Go (built-in)" {
		t.Fatalf("options %q %q", values, labels)
	}
	saved := func() (any, bool) {
		v, ok := savedSettings(t, u, file)["appearance"].(map[string]any)["font"]
		return v, ok
	}
	d.runBar("Settings PAGE=appearance")
	th := u.th // the wheel over the form scrolls the list into view
	d.wheel(f32.Pt(float32(th.Pad)+160+6+40, float32(th.Pad+th.BarHeight)+6+20), 2000, 0)
	d.click(d.langRowPoint(i, 2))
	d.settle()
	wantFont(t, u, "Consolas chosen", "Consolas")
	if v, _ := saved(); v != "Consolas" {
		t.Fatalf("saved %v", v)
	}
	d.click(d.langRowPoint(i, 0))
	d.settle()
	wantFont(t, u, "system chosen", systemFont())
	if v, ok := saved(); v != nil || !ok {
		t.Fatalf("system: saved %v (%v)", v, ok)
	}

	writeSettings(t, file, `{"version": 1, "appearance": {"font": "georgia"}}`)
	u.reloadSettings(readSettings())
	wantFont(t, u, "georgia from outside", "georgia")
	if got := settingValue(settingDefs[i], &u.settings); got != "Georgia" {
		t.Fatalf("panel shows %q", got)
	}

	writeSettings(t, file, `{"version": 1, "appearance": {"font": "NoSuchFont"}}`)
	u.reloadSettings(readSettings())
	wantFont(t, u, "not installed", systemFont())
	if !u.dlg.IsOpen() || u.dlg.Title != "Settings" || !strings.Contains(u.dlg.Text, `appearance.font: "NoSuchFont" is not installed`) {
		t.Fatalf("dialog %v %q %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text)
	}
	if values, labels := fontOptions(&u.settings); values[len(values)-1] != "NoSuchFont" || labels[len(labels)-1] != "NoSuchFont (not installed)" {
		t.Fatalf("options %q %q", values, labels)
	}
	writeSettings(t, file, `{"version": 1, "appearance": {"font": "Verdana"}}`)
	u.reloadSettings(readSettings())
	wantFont(t, u, "Verdana", "Verdana")
	if u.dlg.IsOpen() {
		t.Fatalf("dialog stays: %q", u.dlg.Text)
	}
}

// TestSettingsFontStart: the font of settings.json is there from the first
// frame; one that is not installed is the font of the system and is named
// in the start dialog.
func TestSettingsFontStart(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1, "appearance": {"font": "Consolas"}}`)
	wantFont(t, d.u, "Consolas", "Consolas")

	d, _ = setPanelDriver(t, `{"version": 1, "appearance": {"font": "NoSuchFont"}}`)
	wantFont(t, d.u, "not installed", systemFont())
	if d.u.dlg.Title != "Configuration" || !strings.Contains(d.u.dlg.Text, `appearance.font: "NoSuchFont" is not installed`) {
		t.Fatalf("dialog %q %q", d.u.dlg.Title, d.u.dlg.Text)
	}
}
