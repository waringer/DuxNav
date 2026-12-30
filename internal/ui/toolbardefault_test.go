package ui

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// Every button and menu item of the default toolbars can be used, a button
// without a text has a tip, and the labels of a toolbar differ.
func TestDefaultToolbarsValid(t *testing.T) {
	for _, tb := range defaultToolbars() {
		seen := map[string]bool{}
		for _, b := range tb.Buttons {
			if err := checkToolButton(b); err != nil {
				t.Errorf("%s, %s: %v", tb.Name, b.label(), err)
			}
			if b.Separator {
				continue
			}
			if b.Icon == "" || b.Text == "" && b.Tip == "" {
				t.Errorf("%s, %s: icon %q, text %q, tip %q", tb.Name, b.label(), b.Icon, b.Text, b.Tip)
			}
			if seen[b.label()] {
				t.Errorf("%s: two buttons %q", tb.Name, b.label())
			}
			seen[b.label()] = true
		}
	}
}

// The "View" menu of the default View toolbar offers every view of Set VIEW.
func TestDefaultViewMenuComplete(t *testing.T) {
	var cmds []string
	for _, b := range defaultViewBar() {
		if b.Tip != "View" {
			continue
		}
		for _, it := range b.Menu {
			if c := it.Command.first(); strings.HasPrefix(c, "Set VIEW=") {
				cmds = append(cmds, c)
			}
		}
	}
	for _, v := range viewNames {
		if !slices.Contains(cmds, "Set VIEW="+v) {
			t.Errorf("no Set VIEW=%s in %q", v, cmds)
		}
	}
}

// The default toolbars saved and read again are the same.
func TestDefaultToolbarsRoundTrip(t *testing.T) {
	st := toolbarsState{bars: barsOf(defaultToolbars())}
	data, err := json.Marshal(st.doc())
	if err != nil {
		t.Fatal(err)
	}
	useToolbarsFile(t, string(data))
	tbs, _, msgs := loadToolbars()
	if len(msgs) != 0 || !reflect.DeepEqual(tbs, defaultToolbars()) {
		t.Fatalf("messages %q, toolbars %+v", msgs, tbs)
	}
}

// The default toolbars stand in one row, the last one at the right, and
// all buttons fit the window as it first opens (1200 dp).
func TestDefaultToolbarsFit(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	gtx := layout.Context{Ops: d.gtx().Ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1200, 600)), Source: d.router.Source()}
	x := d.u.toolbarTarget()
	items := make([][]widget.ToolButton, len(d.u.toolbars))
	var need int
	for i := range d.u.toolbars {
		items[i] = d.u.toolbarItems(i, x)
	}
	rs, top, bottom := d.u.toolbarRects(gtx, items, 1200, 600)
	for i := range d.u.toolbars {
		w := d.u.toolbars[i].bar.Width(gtx, d.u.th, items[i])
		need += w
		if rs[i].Min.Y != rs[0].Min.Y || rs[i].Dx() < w {
			t.Errorf("%s at %v, needs %d", d.u.toolbars[i].def.Name, rs[i], w)
		}
	}
	t.Logf("%d of 1200", need)
	if want := int(d.u.th.BarHeight) + 1; top != want || bottom != 0 {
		t.Errorf("heights %d and %d, want %d and 0", top, bottom, want)
	}
	if last := rs[len(rs)-1]; last.Max.X != 1200 || rs[0].Min.X != 0 {
		t.Errorf("toolbars from %d to %d", rs[0].Min.X, last.Max.X)
	}
	if got := rs[len(rs)-1].Dx(); got != d.u.toolbars[len(rs)-1].bar.Width(gtx, d.u.th, items[len(rs)-1]) {
		t.Errorf("the right toolbar is %d wide: not at the right", got)
	}
}

// openDefault opens the menu of the button with text as its arrow (or the
// menu button) does.
func (d *uiDriver) openDefault(text string) {
	d.t.Helper()
	j, k := d.toolAt(text)
	tv := &d.u.toolbars[j]
	r := tv.bar.Rect(k)
	if tv.def.Buttons[k].split() {
		r = tv.bar.ArrowRect(k)
	}
	if r.Empty() {
		d.t.Fatalf("%s not shown", text)
	}
	d.clickMods(widget.Center(r.Add(d.u.barRects[j].Min)), 0, false)
	d.frame()
	if !d.u.menu.IsOpen() {
		d.t.Fatalf("%s: no menu", text)
	}
}

// Near the right edge of the window a menu ends where its button does,
// below it (at the bottom above it); elsewhere it begins there. So does
// the menu of the more button.
func TestToolbarMenuRightEdge(t *testing.T) {
	const bars = `{"version": 1, "toolbars": [
		{"buttons": [{"text": "A button that moves the next one to the right", "command": "Go UP"}, {"text": "L", "menu": [{"text": "A", "command": "Go REFRESH"}]}]},
		{"row": "same", "align": "right", "buttons": [{"text": "R", "menu": [{"text": "A", "command": "Go REFRESH"}]}]},
		{"position": "bottom", "align": "right", "buttons": [{"text": "B", "command": "Go UP", "menu": [{"text": "A", "command": "Go REFRESH"}]}]}
	]}`
	d := toolbarDriver(t, bars, "a.txt")
	for _, c := range []struct {
		text       string
		end, above bool
	}{{"L", false, false}, {"R", true, false}, {"B", true, true}} {
		j, k := d.toolAt(c.text)
		r := d.u.toolbars[j].bar.Rect(k).Add(d.u.barRects[j].Min)
		d.openDefault(c.text)
		m := d.u.menu.Rect(0)
		if c.end && m.Max.X != r.Max.X || !c.end && m.Min.X != r.Min.X {
			t.Errorf("%s: menu at %v, button %v", c.text, m, r)
		}
		if c.above && m.Max.Y != r.Min.Y || !c.above && m.Min.Y != r.Max.Y {
			t.Errorf("%s: menu at %v, button %v", c.text, m, r)
		}
		d.closeMenu()
	}

	d = toolbarDriver(t, "", "a.txt")
	d.wider = -300
	d.frame()
	for j := range d.u.toolbars {
		tv := &d.u.toolbars[j]
		r := tv.bar.MoreRect().Add(d.u.barRects[j].Min)
		if tv.bar.MoreRect().Empty() {
			continue
		}
		d.clickMods(widget.Center(r), 0, false)
		d.frame()
		if m := d.u.menu.Rect(0); m.Min.Y != r.Max.Y || m.Min.X != r.Min.X && m.Max.X != r.Max.X {
			t.Errorf("more of %s: menu at %v, button %v", tv.def.Name, m, r)
		}
		if j == len(d.u.toolbars)-1 && d.u.menu.Rect(0).Max.X != r.Max.X {
			t.Errorf("the last more menu does not end at its button")
		}
		d.closeMenu()
	}
}

// The PowerShell button and its menu start the programs of Windows, by
// full path (the shell takes a bare name from the working folder first),
// in the folder of the lister, which is no parameter; without a folder
// (Notepad: an item) nothing starts and a dialog tells why, except for the
// elevated ones.
func TestDefaultToolbarsPrograms(t *testing.T) {
	d := toolbarDriver(t, "")
	d.wider = 200
	u := d.u
	calls := holdRun(t, nil)
	dir := mkdir(t, filepath.Join(u.lister().Path, "a, b;c"))
	if err := os.WriteFile(filepath.Join(dir, "x y.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	empty := mkdir(t, filepath.Join(u.lister().Path, "empty"))
	u.Open(dir)
	d.settle()

	sys := func(elem ...string) string {
		return filepath.Join(append([]string{os.Getenv("SystemRoot")}, elem...)...)
	}
	powershell := sys("System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := sys("System32", "cmd.exe")
	for i, c := range []struct {
		item string // "": the button
		want runCall
	}{
		{"", runCall{file: powershell, dir: dir}},
		{"Windows Terminal", runCall{file: "wt.exe", args: []string{"-d", "."}, dir: dir, direct: true}},
		{"Command Prompt", runCall{file: cmd, dir: dir}},
		{"PowerShell as administrator", runCall{file: powershell, dir: dir, admin: true}},
		{"Command Prompt as administrator", runCall{file: cmd, dir: dir, admin: true}},
		{"Explorer", runCall{file: sys("explorer.exe"), args: []string{"."}, dir: dir}},
		{"Notepad", runCall{file: sys("System32", "notepad.exe"), args: []string{filepath.Join(dir, "x y.txt")}, dir: dir}},
	} {
		if c.item == "" {
			d.click(d.toolPoint("PowerShell here"))
		} else {
			d.openDefault("PowerShell here")
			d.choose(0, c.item)
		}
		d.waitFor(c.item, func() bool { return len(calls()) == i+1 })
		got := calls()[i]
		if !strings.EqualFold(got.file, c.want.file) || !slices.Equal(got.args, c.want.args) ||
			!app.SamePath(got.dir, c.want.dir) || got.admin != c.want.admin || got.direct != c.want.direct {
			t.Errorf("%q: %+v, want %+v", c.item, got, c.want)
		}
		if !got.direct && !filepath.IsAbs(got.file) {
			t.Errorf("%q: %s is searched in the folder", c.item, got.file)
		}
		d.settle()
	}

	n := len(calls())
	for _, c := range []struct{ path, item, text string }{
		{empty, "Notepad", "no file for {file}"},
		{app.ThisPC, "", "no folder for {source}"},
		{app.ThisPC, "Windows Terminal", "no folder for {source}"},
		{app.ThisPC, "Command Prompt", "no folder for {source}"},
		{app.ThisPC, "Explorer", "no folder for {source}"},
	} {
		u.lister().Navigate(c.path)
		d.settle()
		if c.item == "" {
			d.click(d.toolPoint("PowerShell here"))
		} else {
			d.openDefault("PowerShell here")
			d.choose(0, c.item)
		}
		d.waitFor("dialog", func() bool { return d.tq().IsOpen() })
		if !strings.Contains(d.tq().Text, c.text) {
			t.Errorf("%q at %q: dialog %q", c.item, c.path, d.tq().Text)
		}
		d.key(key.NameEscape, 0)
		d.settle()
	}
	if got := calls()[n:]; len(got) != 0 {
		t.Errorf("started without a folder: %+v", got)
	}

	// The elevated ones need no folder (Windows starts them in System32).
	for i, item := range []string{"PowerShell as administrator", "Command Prompt as administrator"} {
		d.openDefault("PowerShell here")
		d.choose(0, item)
		d.waitFor(item, func() bool { return len(calls()) == n+i+1 })
		if got := calls()[n+i]; !got.admin || got.dir != "" || d.tq().IsOpen() {
			t.Errorf("%s at This PC: %+v, dialog %q", item, got, d.tq().Text)
		}
		d.settle()
	}
}

// Buttons and menu items of the three default toolbars work in the active
// lister.
func TestDefaultToolbarsWork(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt", "b.txt")
	d.wider = 200
	u := d.u
	d.run("Set DUAL=on")
	root := u.lister().Path
	other := mkdir(t, filepath.Join(root, "other"))
	d.run("Go PATH=" + other + " OTHER")
	d.run("Go REFRESH")

	// Files
	d.openDefault("Rename")
	d.choose(0, "Rename panel…")
	d.settleFocus()
	if !u.renamePanel.show {
		t.Error("Rename panel… did not open the panel")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	// View
	d.openDefault("Select")
	d.choose(0, "All")
	if got := len(u.lister().SelectedNames()); got != 3 { // a.txt, b.txt, other
		t.Errorf("Select, All: %d selected", got)
	}
	d.openDefault("View")
	d.choose(0, "Sort by")
	d.waitFor("submenu", func() bool { return u.menu.Levels() == 2 })
	d.choose(1, "Reverse order")
	if !u.lister().Sort.Desc {
		t.Error("Reverse order did not reverse it")
	}
	d.openDefault("Second lister")
	d.choose(0, "This folder in other lister")
	d.waitFor("other lister", func() bool { return u.ws.Other().Path == root })
	d.click(d.toolPoint("Second lister"))
	d.settle()
	if u.ws.Dual {
		t.Error("Second lister did not close it")
	}
	d.click(d.toolPoint("Viewer"))
	d.settle()
	if !u.viewer.show {
		t.Error("Viewer did not open it")
	}
	d.openDefault("Second lister")
	d.choose(0, "Viewer position")
	d.waitFor("submenu", func() bool { return u.menu.Levels() == 2 })
	if got := d.menuLabels(1); !slices.Equal(got, englishTexts(viewerPositionLabels)) {
		t.Errorf("Viewer position: %q", got)
	}
	for i, it := range u.menu.Menu(1).Items { // the default place, bottom, is checked
		if it.Checked != (i == 0) {
			t.Errorf("Viewer position: %q checked %v", it.Label, it.Checked)
		}
	}
	d.choose(1, "Right of the lists")
	d.settle()
	if got := u.viewerPosition(); got != app.ViewerRight {
		t.Errorf("Right of the lists: %q", got)
	}
	d.click(d.toolPoint("Viewer"))
	d.settle()
	if u.viewer.show {
		t.Error("Viewer did not close it")
	}

	// Tools
	d.openDefault("Go to")
	if got := d.menuLabels(0); !slices.Contains(got, "AppData") {
		t.Errorf("Go to: %q", got)
	}
	t.Setenv("TEMP", other)
	d.choose(0, "Temp")
	d.waitFor("Temp", func() bool { return u.lister().Path == other })
	d.openDefault("Settings")
	d.choose(0, "About")
	if !u.dlg.IsOpen() {
		t.Error("About did not open")
	}
}

// TestToolbarMenuChecks: the items of the default menus show a check mark
// where what they set holds; the switch buttons are drawn on while on.
func TestToolbarMenuChecks(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	d.wider = 200
	u := d.u
	sub := func(button, item string) {
		t.Helper()
		d.openDefault(button)
		d.choose(0, item)
		d.waitFor("submenu", func() bool { return u.menu.Levels() == 2 })
	}
	checked := func(li int, want ...string) {
		t.Helper()
		var got []string
		for _, it := range u.menu.Menu(li).Items {
			if it.Checked {
				got = append(got, it.Label)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("checked %q, want %q", got, want)
		}
		u.menu.Close()
		d.frame()
	}
	d.run("Set VIEW=details")
	d.run("Set HIDDEN=off")
	d.openDefault("View")
	checked(0, "Details")
	d.run("Set VIEW=list")
	d.run("Set HIDDEN=on")
	d.openDefault("View")
	checked(0, "List", "Show hidden files")
	d.run("Set VIEW=details")

	sub("View", "Sort by")
	checked(1, "Name")
	d.run("Set SORTORDER=desc")
	sub("View", "Sort by")
	checked(1, "Name", "Reverse order")

	sub("View", "Columns")
	before := u.menu.Menu(1).Items
	if it := before[slices.IndexFunc(before, func(it widget.MenuItem) bool { return it.Label == "Size" })]; !it.Checked {
		t.Error("Columns: Size not checked")
	}
	u.menu.Close()
	d.run("Column HIDE=size")
	sub("View", "Columns")
	if d.menuItem(1, "Size").Checked {
		t.Error("Columns: hidden Size checked")
	}
	u.menu.Close()
	d.frame()

	sub("Tabs", "Lock")
	checked(1, "Off")

	d.run("Set DUAL=on")
	d.run("Set HORIZONTAL=on")
	d.openDefault("Second lister")
	checked(0, "Stacked")

	on := func(tip string) bool {
		t.Helper()
		j, k := d.toolAt(tip)
		return u.toolbars[j].on[k]
	}
	d.run("Set TREE=off")
	d.run("Set VIEWER=on")
	d.frame()
	if on("Folder tree") || !on("Second lister") || !on("Viewer") {
		t.Errorf("on: tree %v, dual %v, viewer %v", on("Folder tree"), on("Second lister"), on("Viewer"))
	}
	d.key(key.NameF8, 0)
	d.key(key.NameF9, 0)
	d.frame()
	if !on("Folder tree") || on("Second lister") || on("Copy") {
		t.Errorf("after F8, F9: tree %v, dual %v, copy %v", on("Folder tree"), on("Second lister"), on("Copy"))
	}
}

// TestSetViewLockCycle: Set VIEW=cycle and Tab LOCK=cycle step through the
// views and lock modes and wrap around; neither has a check mark. next is
// no value there (it would not wrap around in Settings).
func TestSetViewLockCycle(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	u := d.u
	x := u.toolbarTarget()
	l := u.lister()
	d.run("Set VIEW=details")
	for _, want := range []string{"power", "list", "medium", "large", "xlarge", "huge", "details"} {
		d.run("Set VIEW=cycle")
		if got := viewName(l.View); got != want {
			t.Fatalf("VIEW=cycle: %q, want %q", got, want)
		}
	}
	if u.linesChecked(x, cmdLines{"Set VIEW=cycle"}) {
		t.Error("VIEW=cycle checked")
	}
	d.run("Tab LOCK=off")
	for _, want := range []app.LockMode{app.LockHard, app.LockSoft, app.LockOff} {
		d.run("Tab LOCK=cycle")
		if l.Lock != want {
			t.Fatalf("LOCK=cycle: %v, want %v", l.Lock, want)
		}
	}
	if u.linesChecked(x, cmdLines{"Tab LOCK=cycle"}) {
		t.Error("LOCK=cycle checked")
	}
	for _, line := range []string{"Set VIEW=next", "Set VIEWERMODE=next", "Tab LOCK=next"} {
		if commands.Validate(line) == nil {
			t.Errorf("%s accepted", line)
		}
	}
}
