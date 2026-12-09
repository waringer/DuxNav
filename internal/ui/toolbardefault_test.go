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
