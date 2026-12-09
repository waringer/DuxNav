package ui

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// TestStepOrder: next and prev go through the options as the panel lists
// them, a number of the file among the other numbers.
func TestStepOrder(t *testing.T) {
	for _, tc := range []struct{ in, want []string }{
		{[]string{"10", "13", "24", "17"}, []string{"10", "13", "17", "24"}},
		{[]string{"0", "1000", "5000", "nolimit", "3000"}, []string{"0", "1000", "3000", "5000", "nolimit"}},
		{[]string{"0", "1000", "nolimit", "9000"}, []string{"0", "1000", "9000", "nolimit"}},
		{[]string{"system", "dark", "light"}, []string{"system", "dark", "light"}},
	} {
		if got := stepOrder(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestSettingCommand: Setting changes settings of settings.json as the
// panel does (at once, saved): fixed values, a list to step through, next
// and prev, toggle; nothing changes if a value cannot be used.
func TestSettingCommand(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	x := u.toolbarTarget()
	run := func(line string) error {
		t.Helper()
		err := u.runCommandOn(d.gtx(), x, line, nil)
		d.settle()
		return err
	}
	must := func(line string) {
		t.Helper()
		if err := run(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
	saved := func(section, key string) any {
		t.Helper()
		s, _ := savedSettings(t, u, file)[section].(map[string]any)
		return s[key]
	}

	must("Setting appearance.theme=light")
	if u.settings.Appearance.Theme != "light" || u.jobColors() != theme.LightColors() || saved("appearance", "theme") != "light" {
		t.Fatalf("light: %q, saved %v", u.settings.Appearance.Theme, saved("appearance", "theme"))
	}
	for _, want := range []string{"dark", "light", "dark"} {
		must("Setting appearance.theme=dark,light")
		if u.settings.Appearance.Theme != want || u.jobColors() != theme.Named(want) {
			t.Fatalf("list: %q, want %q", u.settings.Appearance.Theme, want)
		}
	}
	must("Setting appearance.theme=System")
	must("Setting appearance.theme=light,dark")
	if u.settings.Appearance.Theme != "light" {
		t.Fatalf("list from system: %q", u.settings.Appearance.Theme)
	}

	size := func(want int) {
		t.Helper()
		if n, _ := u.settings.Appearance.FontSizeOf(); n != want || int(u.th.TextSize) != want || u.jobTextSize() != u.th.TextSize {
			t.Fatalf("font size %d (text %v), want %d", n, u.th.TextSize, want)
		}
	}
	must("Setting appearance.fontSize=next")
	size(14)
	must("Setting appearance.fontSize=prev")
	size(13)
	must("Setting appearance.fontSize=17")
	size(17)
	if saved("appearance", "fontSize") != float64(17) {
		t.Fatalf("saved %v", saved("appearance", "fontSize"))
	}
	must("Setting appearance.fontSize=next")
	size(18)
	must("Setting appearance.fontSize=24")
	if !u.commandDisabled(x, "Setting appearance.fontSize=next") || u.commandDisabled(x, "Setting appearance.fontSize=prev") {
		t.Fatal("next not grey at 24, or prev grey")
	}
	must("Setting appearance.fontSize=10")
	if !u.commandDisabled(x, "Setting appearance.fontSize=PREV") {
		t.Fatal("prev not grey at 10")
	}

	must("Setting appearance.font=Go")
	must("Setting appearance.font=")
	if u.settings.Appearance.Font != "" {
		t.Fatalf("font %q, want the system's", u.settings.Appearance.Font)
	}

	hidden := u.settings.Tree.ShowHidden
	must("Setting tree.showHidden=toggle")
	if u.settings.Tree.ShowHidden == hidden || saved("tree", "showHidden") != !hidden {
		t.Fatalf("toggle: %v, saved %v", u.settings.Tree.ShowHidden, saved("tree", "showHidden"))
	}

	// A value that cannot be used: an error, and nothing changes, also not
	// the settings before it in the line.
	for _, line := range []string{
		"Setting appearance.fontSize=20 appearance.font=NoSuchFontXyz",
		"Setting appearance.fontSize=20 appearance.theme=nope",
		"Setting appearance.fontSize=99",
		"Setting foo.bar=1",
		"Setting",
	} {
		if err := run(line); err == nil || isDisabled(err) {
			t.Errorf("%s: %v", line, err)
		}
	}
	size(10)

	// The same value again does not write the file.
	u.settingsSaver.wait()
	u.settingsDoc["marker"] = true
	must("Setting appearance.fontSize=10 tree.showHidden=" + map[bool]string{true: "on", false: "off"}[!hidden])
	if _, ok := savedSettings(t, u, file)["marker"]; ok {
		t.Fatal("saved without a change")
	}
	delete(u.settingsDoc, "marker")

	must("Setting lister.fullRowSelect=false")
	if !u.commandDisabled(x, "Setting lister.rowRightClick=name") {
		t.Fatal("rowRightClick not grey without the whole row")
	}

	doc := u.settingsDoc
	u.settingsDoc = nil
	if err := run("Setting appearance.fontSize=12"); !errors.Is(err, errSettingsLocked) {
		t.Fatalf("locked: %v", err)
	}
	u.settingsDoc = doc
	size(10)
}

// TestSettingComplete: the command bar offers the paths, and the values of
// a switch after its path.
func TestSettingComplete(t *testing.T) {
	labels := func(line string) []string {
		var out []string
		for _, c := range commands.Complete(line, len(line)).Items {
			out = append(out, c.Label)
		}
		return out
	}
	if got := labels("Setting appearance.f"); !reflect.DeepEqual(got, []string{"appearance.fontSize=<text>", "appearance.font=<text>"}) {
		t.Errorf("paths %q", got)
	}
	if got := labels("Setting tree.follow=t"); !reflect.DeepEqual(got, []string{"toggle"}) {
		t.Errorf("values %q", got)
	}
}

// TestSettingValidate: a line of keymap.json or toolbars.json with Setting
// is checked when it is read: the paths and the values of switches; the
// other values only when it runs.
func TestSettingValidate(t *testing.T) {
	for line, bad := range map[string]string{
		"Setting LISTER.TYPEAHEAD=next":          "",
		"Setting tree.follow=toggle":             "",
		"Setting tree.follow=maybe":              `tree.follow: "maybe" is not one of`,
		"Setting appearance.fontSize={prompt:N}": "",
		"Setting nope.nope=1":                    "unknown argument",
		"Setting":                                "a setting is missing",
	} {
		err := commands.Validate(line)
		switch {
		case bad == "" && err != nil:
			t.Errorf("%s: %v", line, err)
		case bad != "" && (err == nil || !strings.Contains(err.Error(), bad)):
			t.Errorf("%s: %v, want %q", line, err, bad)
		}
	}
}
