package ui

import (
	"errors"
	"reflect"
	"slices"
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

// TestSettingCommand: Settings with paths changes settings of settings.json as the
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

	must("Settings appearance.theme=light")
	if u.settings.Appearance.Theme != "light" || u.jobColors() != theme.LightColors() || saved("appearance", "theme") != "light" {
		t.Fatalf("light: %q, saved %v", u.settings.Appearance.Theme, saved("appearance", "theme"))
	}
	for _, want := range []string{"dark", "light", "dark"} {
		must("Settings appearance.theme=dark,light")
		if u.settings.Appearance.Theme != want || u.jobColors() != theme.Named(want) {
			t.Fatalf("list: %q, want %q", u.settings.Appearance.Theme, want)
		}
	}
	must("Settings appearance.theme=System")
	must("Settings appearance.theme=light,dark")
	if u.settings.Appearance.Theme != "light" {
		t.Fatalf("list from system: %q", u.settings.Appearance.Theme)
	}

	size := func(want int) {
		t.Helper()
		if n, _ := u.settings.Appearance.FontSizeOf(); n != want || int(u.th.TextSize) != want || u.jobTextSize() != u.th.TextSize {
			t.Fatalf("font size %d (text %v), want %d", n, u.th.TextSize, want)
		}
	}
	must("Settings appearance.fontSize=next")
	size(14)
	must("Settings appearance.fontSize=prev")
	size(13)
	must("Settings appearance.fontSize=17")
	size(17)
	if saved("appearance", "fontSize") != float64(17) {
		t.Fatalf("saved %v", saved("appearance", "fontSize"))
	}
	must("Settings appearance.fontSize=next")
	size(18)
	must("Settings appearance.fontSize=24")
	if !u.commandDisabled(x, "Settings appearance.fontSize=next") || u.commandDisabled(x, "Settings appearance.fontSize=prev") {
		t.Fatal("next not grey at 24, or prev grey")
	}
	must("Settings appearance.fontSize=10")
	if !u.commandDisabled(x, "Settings appearance.fontSize=PREV") {
		t.Fatal("prev not grey at 10")
	}

	must("Settings appearance.font=Go")
	must("Settings appearance.font=")
	if u.settings.Appearance.Font != "" {
		t.Fatalf("font %q, want the system's", u.settings.Appearance.Font)
	}

	hidden := u.settings.Tree.ShowHidden
	must("Settings tree.showHidden=toggle")
	if u.settings.Tree.ShowHidden == hidden || saved("tree", "showHidden") != !hidden {
		t.Fatalf("toggle: %v, saved %v", u.settings.Tree.ShowHidden, saved("tree", "showHidden"))
	}

	// A value that cannot be used: an error, and nothing changes, also not
	// the settings before it in the line.
	for _, line := range []string{
		"Settings appearance.fontSize=20 appearance.font=NoSuchFontXyz",
		"Settings appearance.fontSize=20 appearance.theme=nope",
		"Settings appearance.fontSize=99",
		"Settings foo.bar=1",
		"Settings appearance.theme=dark PAGE=tree",
	} {
		if err := run(line); err == nil || isDisabled(err) {
			t.Errorf("%s: %v", line, err)
		}
	}
	size(10)

	// The same value again does not write the file.
	u.settingsSaver.wait()
	u.settingsDoc["marker"] = true
	must("Settings appearance.fontSize=10 tree.showHidden=" + map[bool]string{true: "on", false: "off"}[!hidden])
	if _, ok := savedSettings(t, u, file)["marker"]; ok {
		t.Fatal("saved without a change")
	}
	delete(u.settingsDoc, "marker")

	must("Settings lister.fullRowSelect=false")
	if !u.commandDisabled(x, "Settings lister.rowRightClick=name") {
		t.Fatal("rowRightClick not grey without the whole row")
	}

	doc := u.settingsDoc
	u.settingsDoc = nil
	if err := run("Settings appearance.fontSize=12"); !errors.Is(err, errSettingsLocked) {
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
	if got := labels("Settings appearance.f"); !reflect.DeepEqual(got, []string{"appearance.fontSize=<text>", "appearance.font=<text>"}) {
		t.Errorf("paths %q", got)
	}
	if got := labels("Settings tree.follow=t"); !reflect.DeepEqual(got, []string{"toggle"}) {
		t.Errorf("values %q", got)
	}
}

// TestSettingValidate: a line of keymap.json or toolbars.json with Settings
// is checked when it is read: the paths and the values of switches; the
// other values only when it runs.
func TestSettingValidate(t *testing.T) {
	for line, bad := range map[string]string{
		"Settings LISTER.TYPEAHEAD=next":          "",
		"Settings tree.follow=toggle":             "",
		"Settings tree.follow=maybe":              `tree.follow: "maybe" is not one of`,
		"Settings appearance.fontSize={prompt:N}": "",
		"Settings nope.nope=1":                    "unknown argument",
		"Settings tree.follow=on SEARCH=x":        "cannot go with",
		"Setting tree.follow=on":                  "unknown command",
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

// TestSettingButtonValues: cycle steps through the options and wraps
// around, next stays grey at the end; the settings of true and false take
// on, off and toggle, with a check mark as a switch.
func TestSettingButtonValues(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	x := u.toolbarTarget()
	must := func(line string) {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), x, line, nil); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		d.settle()
	}

	must("Settings diagnostics.logLevel=debug")
	if !u.commandDisabled(x, "Settings diagnostics.logLevel=next") {
		t.Fatal("next not grey at the end")
	}
	if u.commandDisabled(x, "Settings diagnostics.logLevel=cycle") || u.linesChecked(x, cmdLines{"Settings diagnostics.logLevel=cycle"}) {
		t.Fatal("cycle grey or checked at the end")
	}
	for _, want := range []string{"errors", "normal", "debug", "errors"} {
		must("Settings diagnostics.logLevel=CYCLE")
		if got := u.settings.Diagnostics.LogLevel; got != want {
			t.Fatalf("cycle: %q, want %q", got, want)
		}
	}
	u.settings.Appearance.Theme = "nosuch"
	must("Settings appearance.theme=cycle")
	if got := u.settings.Appearance.Theme; got != "system" {
		t.Fatalf("cycle from an unknown value: %q", got)
	}

	saved := func() any {
		t.Helper()
		s, _ := savedSettings(t, u, file)["lister"].(map[string]any)
		return s["relativeDates"]
	}
	checked := func(line string) bool { return u.linesChecked(x, cmdLines{line}) }
	must("Settings lister.relativeDates=on")
	if !u.settings.Lister.RelativeDates || saved() != true || !checked("Settings lister.relativeDates=toggle") || checked("Settings lister.relativeDates=off") {
		t.Fatalf("on: %v, saved %v", u.settings.Lister.RelativeDates, saved())
	}
	must("Settings lister.relativeDates=toggle")
	if u.settings.Lister.RelativeDates || saved() != false || checked("Settings lister.relativeDates=toggle") || !checked("Settings lister.relativeDates=OFF") {
		t.Fatalf("toggle: %v, saved %v", u.settings.Lister.RelativeDates, saved())
	}
	must("Settings lister.relativeDates=toggle")
	must("Settings lister.relativeDates=off")
	if u.settings.Lister.RelativeDates {
		t.Fatal("off")
	}
	for _, line := range []string{"Settings lister.relativeDates=toggle,on", "Settings diagnostics.logLevel=toggle", "Settings diagnostics.logLevel=cycle,next"} {
		if err := u.runCommandOn(d.gtx(), x, line, nil); err == nil {
			t.Errorf("%s: no error", line)
		}
	}
}

// TestSettingsAllButtonable: every setting that is not a free field takes a
// value for a button: toggle for a switch, else cycle.
func TestSettingsAllButtonable(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1, "lister": {"fullRowSelect": true}}`)
	u := d.u
	x := u.toolbarTarget()
	for _, def := range settingDefs {
		if def.field || def.external() { // external: TestExplorerSetting
			continue
		}
		v := settingCycle
		if def.isSwitch() || def.isBool() {
			v = "toggle"
		}
		line := "Settings " + def.path + "=" + v
		if def.enabled != nil && !def.enabled(&u.settings) || def.greyWhen != nil && def.greyWhen(u) {
			continue // grey here: TestAutostartSetting
		}
		if err := commands.Check(&cmdCtx{cmdTarget: x, u: u}, line); err != nil {
			t.Errorf("%s: %v", line, err)
			continue
		}
		if _, err := settingTarget(u, def, v); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
}

// TestSettingsMerged: Settings without a path opens the panel, with paths
// it changes the settings without opening it; both in one line is an
// error, and Setting is no command any more.
func TestSettingsMerged(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	x := u.toolbarTarget()
	run := func(line string) error {
		t.Helper()
		err := u.runCommandOn(d.gtx(), x, line, nil)
		d.settle()
		return err
	}
	if u.setPanel.show {
		t.Fatal("panel open at the start")
	}
	if err := run("Settings appearance.theme=light"); err != nil || u.settings.Appearance.Theme != "light" || u.setPanel.show {
		t.Fatalf("path: %v, theme %q, panel %v", err, u.settings.Appearance.Theme, u.setPanel.show)
	}
	if u.commandDisabled(x, "Settings") || u.commandDisabled(x, "Settings appearance.theme=cycle") || u.linesChecked(x, cmdLines{"Settings"}) {
		t.Fatal("Settings grey or checked")
	}
	for _, line := range []string{"Settings appearance.theme=dark PAGE=tree", "Settings tree.showHidden=on CLOSE", "Setting appearance.theme=dark"} {
		if err := run(line); err == nil {
			t.Errorf("%s: no error", line)
		}
	}
	if u.settings.Appearance.Theme != "light" || u.setPanel.show {
		t.Fatalf("after errors: theme %q, panel %v", u.settings.Appearance.Theme, u.setPanel.show)
	}
	if err := run("Settings PAGE=tree"); err != nil || !u.setPanel.show || u.setPanel.pages.Value != setPageTree {
		t.Fatalf("PAGE: %v, panel %v, page %v", err, u.setPanel.show, u.setPanel.pages.Value)
	}
	var got []string
	for _, c := range commands.Complete("Settings P", len("Settings P")).Items {
		got = append(got, c.Label)
	}
	if !slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "PAGE") }) {
		t.Errorf("completion %q", got)
	}
}
