package ui

import (
	"strings"
	"testing"

	"gioui.org/unit"
)

// wantFontSize fails unless the window and its job windows have the text
// size sp and the heights that go with it.
func wantFontSize(t *testing.T, u *Window, what string, sp unit.Sp, row, bar unit.Dp) {
	t.Helper()
	if u.th.TextSize != sp || u.th.RowHeight != row || u.th.BarHeight != bar || u.th.Theme.TextSize != sp || u.jobTextSize() != sp {
		t.Fatalf("%s: text %v, row %v, bar %v, material %v, job windows %v; want %v %v %v",
			what, u.th.TextSize, u.th.RowHeight, u.th.BarHeight, u.th.Theme.TextSize, u.jobTextSize(), sp, row, bar)
	}
}

// TestSettingsFontSize: the size chosen on the page Appearance takes effect
// at once and is saved as a number; settings.json changed outside sets it
// too, a size between the steps is an option of its own, and one outside
// the limits is the default with a dialog that goes once it is fixed.
func TestSettingsFontSize(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	wantFontSize(t, u, "start", 13, 22, 28)
	i := defIndex(t, "appearance.fontSize")
	values, labels := fontSizeOptions(&u.settings)
	if len(values) != 10 || values[3] != "13" || labels[7] != "18 pt" {
		t.Fatalf("options %q %q", values, labels)
	}
	d.runBar("Settings PAGE=appearance")
	d.click(d.optionPoint(i, 7))
	wantFontSize(t, u, "18 chosen", 18, 30, 39)
	if m := savedSettings(t, u, file); m["appearance"].(map[string]any)["fontSize"] != float64(18) {
		t.Fatalf("saved %v", m)
	}
	d.click(d.optionPoint(i, 3))
	wantFontSize(t, u, "back to 13", 13, 22, 28)
	// The save of 13 runs in the background: landing between the write
	// below and its reading, it would be taken for the file (and ignored as
	// our own), as on the slow ARM runner.
	u.settingsSaver.wait()

	writeSettings(t, file, `{"version": 1, "appearance": {"fontSize": 17}}`)
	u.reloadSettings(readSettings())
	wantFontSize(t, u, "17 from outside", 17, 29, 37)
	if values, labels := fontSizeOptions(&u.settings); values[len(values)-1] != "17" || labels[len(labels)-1] != "17 pt (settings.json)" {
		t.Fatalf("options %q %q", values, labels)
	}

	writeSettings(t, file, `{"version": 1, "appearance": {"fontSize": 99}}`)
	u.reloadSettings(readSettings())
	wantFontSize(t, u, "99", 13, 22, 28)
	if !u.dlg.IsOpen() || u.dlg.Title != "Settings" || !strings.Contains(u.dlg.Text, "appearance.fontSize: 99") {
		t.Fatalf("dialog %v %q %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text)
	}
	if got := settingValue(settingDefs[i], &u.settings); got != "13" {
		t.Fatalf("panel shows %q", got)
	}
	writeSettings(t, file, `{"version": 1, "appearance": {"fontSize": 13}}`)
	u.reloadSettings(readSettings())
	if u.dlg.IsOpen() {
		t.Fatalf("dialog stays: %q", u.dlg.Text)
	}
}

// TestSettingsFontSizeStart: the size of settings.json is there from the
// first frame; one outside the limits is the default and is named in the
// start dialog, once.
func TestSettingsFontSizeStart(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1, "appearance": {"fontSize": 20}}`)
	wantFontSize(t, d.u, "20", 20, 34, 43)

	d, file := setPanelDriver(t, `{"version": 1, "appearance": {"fontSize": 7}}`)
	u := d.u
	wantFontSize(t, u, "7", 13, 22, 28)
	if u.dlg.Title != "Configuration" || !strings.Contains(u.dlg.Text, "appearance.fontSize: 7 is not between 8 and 32") {
		t.Fatalf("dialog %q %q", u.dlg.Title, u.dlg.Text)
	}
	u.dlg.Close()
	u.nextDialog()
	writeSettings(t, file, `{"version": 1, "appearance": {"fontSize": 7}, "tabs": {"wheelDown": "right"}}`)
	u.reloadSettings(readSettings())
	if u.dlg.IsOpen() || len(u.dlgQueue) != 0 {
		t.Fatalf("reported again: %q", u.dlg.Text)
	}
	writeSettings(t, file, `{"version": 1, "appearance": {"fontSize": 6}}`)
	u.reloadSettings(readSettings())
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Text, "appearance.fontSize: 6 is") {
		t.Fatalf("another size: dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
}
