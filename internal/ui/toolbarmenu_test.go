package ui

import (
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// menuToolbars has a menu button with a submenu, a sequence and a greyed
// item, a split button and a split button greyed in its main part.
const menuToolbars = `{"version": 1, "toolbars": [{"buttons": [
	{"text": "Go", "menu": [
		{"text": "Here", "tip": "Make m", "command": "CreateFolder NAME=m"},
		{"separator": true},
		{"text": "More", "icon": "tabler:folder", "menu": [{"text": "Deep", "command": "CreateFolder NAME=deep"}]},
		{"text": "Seq", "command": ["CreateFolder NAME=s1", "CreateFolder NAME=s2"]},
		{"text": "Off", "command": "Undo"}
	]},
	{"text": "Split", "tip": "Split tip", "command": "CreateFolder NAME=main", "menu": [{"text": "Var", "command": "CreateFolder NAME=var"}]},
	{"text": "Grey", "command": "Undo", "menu": [{"text": "Var2", "command": "CreateFolder NAME=var2"}]}
]}]}`

// menuItem returns the item of open menu level li labelled label.
func (d *uiDriver) menuItem(li int, label string) widget.MenuItem {
	d.t.Helper()
	m := d.u.menu.Menu(li)
	if m == nil {
		d.t.Fatalf("menu level %d not open", li)
	}
	k := slices.IndexFunc(m.Items, func(it widget.MenuItem) bool { return it.Label == label })
	if k < 0 {
		d.t.Fatalf("menu level %d lacks %q", li, label)
	}
	return m.Items[k]
}

// choose clicks the item of open menu level li labelled label.
func (d *uiDriver) choose(li int, label string) {
	d.t.Helper()
	d.menuItem(li, label)
	k := slices.IndexFunc(d.u.menu.Menu(li).Items, func(it widget.MenuItem) bool { return it.Label == label })
	d.clickMods(widget.Center(d.u.menu.ItemRect(li, k)), 0, false)
	d.settle()
}

// menuLabels returns the labels of open menu level li, "-" for separators.
func (d *uiDriver) menuLabels(li int) []string {
	var ls []string
	for _, it := range d.u.menu.Menu(li).Items {
		if it.Separator {
			ls = append(ls, "-")
			continue
		}
		ls = append(ls, it.Label)
	}
	return ls
}

// A menu button opens its menu below itself; its items run, a submenu
// opens, an item with several lines runs as a sequence, an item with
// nothing to do is greyed. The button itself is never greyed.
func TestToolbarMenuButton(t *testing.T) {
	d := toolbarDriver(t, menuToolbars, "a.txt")
	root := d.u.lister().Path
	if d.greyed("Go") {
		t.Fatal("menu button greyed")
	}
	open := func() {
		t.Helper()
		d.click(d.toolPoint("Go"))
		d.frame()
		if !d.u.menu.IsOpen() {
			t.Fatal("menu not open")
		}
	}
	open()
	r := d.u.toolbars[0].bar.Rect(d.toolIndex("Go"))
	if !d.menuAt(image.Pt(r.Min.X, r.Max.Y)) {
		t.Errorf("menu at %v, want below %v", d.u.menu.Rect(0), r)
	}
	if got := d.menuLabels(0); !slices.Equal(got, []string{"Here", "-", "More", "Seq", "Off"}) {
		t.Fatalf("items %q", got)
	}
	if !d.menuItem(0, "Off").Disabled || d.menuItem(0, "Here").Disabled || d.menuItem(0, "More").Image == nil {
		t.Fatal("Off not greyed, Here greyed or More without icon")
	}
	d.choose(0, "Here")
	d.waitFor("m", func() bool { return isDir(filepath.Join(root, "m")) })

	open()
	d.choose(0, "More")
	d.waitFor("submenu", func() bool { return d.u.menu.Levels() == 2 })
	d.choose(1, "Deep")
	d.waitFor("deep", func() bool { return isDir(filepath.Join(root, "deep")) })

	open()
	d.choose(0, "Seq")
	d.waitFor("s2", func() bool { return isDir(filepath.Join(root, "s2")) })
	d.waitFor("sequence ended", func() bool { return len(d.u.seqs) == 0 })
	if !isDir(filepath.Join(root, "s1")) {
		t.Fatal("no s1")
	}
}

// hoverAt moves the pointer to p without a button.
func (d *uiDriver) hoverAt(p f32.Point) {
	d.now += 50 * time.Millisecond
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now})
	d.frame()
}

// The tip of a menu item shows below its row once the pointer rested on
// it; a highlight moved by the keyboard and an item without a tip show
// none.
func TestToolbarMenuTip(t *testing.T) {
	d := toolbarDriver(t, menuToolbars, "a.txt")
	d.click(d.toolPoint("Go"))
	d.frame()
	tipAfter := func(wait time.Duration) (string, int) {
		d.skew += wait
		d.frame()
		return d.u.menu.TipDrawn()
	}
	here := d.u.menu.ItemRect(0, 0)
	d.hoverAt(widget.Center(here))
	if tip, _ := tipAfter(0); tip != "" {
		t.Fatalf("shown at once: %q", tip)
	}
	if tip, y := tipAfter(time.Second); tip != "Make m" || y != here.Max.Y {
		t.Fatalf("tip %q at %d, want below %v", tip, y, here)
	}
	d.key(key.NameDownArrow, 0)
	d.key(key.NameUpArrow, 0) // back on Here, by the keyboard
	if tip, _ := tipAfter(time.Second); tip != "" {
		t.Fatalf("keyboard highlight shows %q", tip)
	}
	d.hoverAt(widget.Center(d.u.menu.ItemRect(0, 3)))
	if tip, _ := tipAfter(time.Second); tip != "" {
		t.Fatalf("Seq shows %q", tip)
	}
	d.hoverAt(widget.Center(here))
	if tip, _ := tipAfter(time.Second); tip != "Make m" {
		t.Fatalf("back on Here: %q", tip)
	}
}

// The main part of a split button runs its command, the arrow opens its
// menu below the button; a greyed main part leaves the arrow working.
func TestToolbarSplitButton(t *testing.T) {
	d := toolbarDriver(t, menuToolbars, "a.txt")
	root := d.u.lister().Path
	bar := &d.u.toolbars[0].bar
	g := d.toolIndex("Grey") // before Split: its folder makes Undo work
	if !d.greyed("Grey") {
		t.Fatal("Grey not greyed by Undo")
	}
	gr := bar.Rect(g)
	d.click(widget.Center(image.Rect(gr.Min.X, gr.Min.Y, gr.Min.X+8, gr.Max.Y)))
	d.frame()
	if d.u.menu.IsOpen() {
		t.Fatal("greyed main part opened the menu")
	}
	d.click(widget.Center(bar.ArrowRect(g)))
	d.frame()
	if !d.u.menu.IsOpen() || !slices.Equal(d.menuLabels(0), []string{"Var2"}) {
		t.Fatalf("arrow of the greyed button: menu open %v", d.u.menu.IsOpen())
	}
	d.closeMenu()

	k := d.toolIndex("Split")
	r := bar.Rect(k)
	d.click(widget.Center(image.Rect(r.Min.X, r.Min.Y, r.Min.X+8, r.Max.Y)))
	d.waitFor("main", func() bool { return isDir(filepath.Join(root, "main")) })
	if d.u.menu.IsOpen() {
		t.Fatal("main part opened the menu")
	}
	d.click(widget.Center(bar.ArrowRect(k)))
	d.frame()
	if !d.u.menu.IsOpen() || !slices.Equal(d.menuLabels(0), []string{"Var"}) {
		t.Fatalf("arrow: menu open %v", d.u.menu.IsOpen())
	}
	if !d.menuAt(image.Pt(r.Min.X, r.Max.Y)) {
		t.Errorf("menu at %v, want below %v", d.u.menu.Rect(0), r)
	}
}

// The menu of a button in a lower toolbar opens below that button, not
// below the same place in the first toolbar.
func TestToolbarMenuLowerBar(t *testing.T) {
	d := toolbarDriver(t, `{"version": 1, "toolbars": [
		{"buttons": [{"text": "Top", "command": "Go REFRESH"}]},
		{"buttons": [{"text": "Go", "menu": [
			{"text": "A", "command": "Go REFRESH"}, {"text": "B", "command": "Go REFRESH"}, {"text": "C", "command": "Go REFRESH"}
		]}]}
	]}`, "a.txt") // several items: the menu is not as high as a bar
	top := d.u.toolbars[0].bar.Height(d.gtx(), d.u.th) + 1 // the bar and its line
	r := d.u.toolbars[1].bar.Rect(0).Add(image.Pt(0, top))
	d.click(widget.Center(r))
	d.frame()
	if !d.u.menu.IsOpen() || !d.menuAt(image.Pt(r.Min.X, r.Max.Y)) {
		t.Fatalf("menu open %v at %v, want below %v", d.u.menu.IsOpen(), d.u.menu.Rect(0), r)
	}
}

// In the more menu a menu button is a submenu; a split button is a
// submenu with its own command first, then a separator and its menu.
func TestToolbarMoreMenus(t *testing.T) {
	var bs []string
	for i := range 20 {
		bs = append(bs, `{"text": "Select all `+strings.Repeat("x", i)+`", "command": "Select ALL"}`)
	}
	data := strings.Replace(menuToolbars, `"buttons": [`, `"buttons": [`+strings.Join(bs, ",")+",", 1)
	d := toolbarDriver(t, data, "a.txt")
	root := d.u.lister().Path
	tv := &d.u.toolbars[0]
	if tv.bar.Hidden() > d.toolIndex("Go") {
		t.Fatalf("Go shown, first hidden %d", tv.bar.Hidden())
	}
	d.click(widget.Center(tv.bar.MoreRect()))
	d.frame()
	if d.menuItem(0, "Go").Sub == nil || d.menuItem(0, "Split").Sub == nil {
		t.Fatal("Go or Split not a submenu")
	}
	d.choose(0, "Split")
	d.waitFor("submenu", func() bool { return d.u.menu.Levels() == 2 })
	if got := d.menuLabels(1); !slices.Equal(got, []string{"Split", "-", "Var"}) {
		t.Fatalf("Split submenu %q", got)
	}
	if got := d.menuItem(1, "Split").Tip; got != "Split tip" {
		t.Fatalf("tip of Split's own command %q", got)
	}
	d.choose(1, "Split")
	d.waitFor("main", func() bool { return isDir(filepath.Join(root, "main")) })

	d.click(widget.Center(tv.bar.MoreRect()))
	d.frame()
	d.choose(0, "Go")
	d.waitFor("submenu", func() bool { return d.u.menu.Levels() == 2 })
	if got := d.menuLabels(1); !slices.Equal(got, []string{"Here", "-", "More", "Seq", "Off"}) {
		t.Fatalf("Go submenu %q", got)
	}
	if got := d.menuItem(1, "Here").Tip; got != "Make m" {
		t.Fatalf("tip of Here %q", got)
	}
}

// Menus in toolbars.json are checked item by item, also in submenus; the
// message names the path to the bad item.
func TestLoadToolbarsMenu(t *testing.T) {
	useToolbarsFile(t, `{"version": 1, "toolbars": [{"name": "Main", "buttons": [
		{"text": "Good", "command": "Copy", "menu": [{"text": "Up", "command": "Go UP"}]},
		{"text": "Bare"},
		{"text": "Tip", "menu": [{"text": "T", "tip": "x", "menu": [{"text": "U", "command": "Go UP"}]}]},
		{"text": "Deep", "menu": [{"text": "A", "command": "Go UP"}, {"text": "B", "menu": [{"text": "C", "command": "Foo"}]}]},
		{"separator": true, "menu": [{"text": "A", "command": "Go UP"}]},
		{"text": "Empty", "menu": []},
		{"text": "NoText", "menu": [{"icon": "tabler:copy", "command": "Go UP"}]},
		{"text": "Both", "menu": [{"text": "A", "command": "Go UP", "menu": [{"text": "B", "command": "Go UP"}]}]},
		{"text": "None", "menu": [{"text": "A"}]},
		{"text": "Icon", "menu": [{"text": "A", "icon": "tabler:no-such", "command": "Go UP"}]},
		{"text": "Menu", "icon": "tabler:copy", "menu": [{"text": "A", "command": ["Go UP", "Go BACK"]}, {"separator": true}]}
	]}]}`)
	tbs, _, ps := loadToolbars()
	if len(tbs) != 1 || !slices.Equal(labels(tbs[0].Buttons), []string{"Good", "Menu"}) {
		t.Fatalf("toolbars %+v", tbs)
	}
	for _, want := range []string{
		`button 2 (Bare): no command or menu`,
		`button 3 (Tip): item 1 (T): a submenu has no tip`,
		`button 4 (Deep): item 2 (B): item 1 (C): unknown command "Foo"`,
		`button 5 (menu): a separator has no other fields`,
		`button 6 (Empty): empty menu`,
		`button 7 (NoText): item 1 (Go UP): needs a text`,
		`button 8 (Both): item 1 (A): a command or a menu, not both`,
		`button 9 (None): item 1 (A): no command or menu`,
		`button 10 (Icon): item 1 (A): unknown icon "tabler:no-such"`,
	} {
		if len(ps) != 1 || !strings.Contains(errText(ps[0]), want) {
			t.Errorf("message lacks %q:\n%s", want, ps)
		}
	}
}

// toolPressed returns what toolbar 0 drew pressed in the last frame.
func (d *uiDriver) toolPressed() widget.ToolClick { return d.u.toolbars[0].bar.Pressed() }

// A menu button, the arrow of a split button and the more button stay
// pressed while their menu is open, until it closes (Esc); another menu
// later does not press them again.
func TestToolbarMenuPressed(t *testing.T) {
	d := toolbarDriver(t, menuToolbars, "a.txt")
	bar := &d.u.toolbars[0].bar
	check := func(when string, want widget.ToolClick) {
		t.Helper()
		if got := d.toolPressed(); got != want {
			t.Errorf("%s: pressed %+v, want %+v", when, got, want)
		}
	}
	g := d.toolIndex("Go")
	d.click(d.toolPoint("Go"))
	d.frame()
	if !d.u.menu.IsOpen() {
		t.Fatal("menu not open")
	}
	check("menu of Go open", widget.ToolClick{Index: g, Arrow: true})
	d.key(key.NameEscape, 0)
	d.settle()
	if d.u.menu.IsOpen() {
		t.Fatal("Esc left the menu open")
	}
	check("menu of Go closed", widget.ToolClick{Index: -1})

	d.rightClickButton(0, "Split") // another menu after that of Go
	d.frame()
	check("context menu open", widget.ToolClick{Index: -1})
	d.closeMenu()

	k := d.toolIndex("Split")
	d.click(widget.Center(bar.ArrowRect(k)))
	d.frame()
	check("menu of Split open", widget.ToolClick{Index: k, Arrow: true})
	d.closeMenu()
	check("menu of Split closed", widget.ToolClick{Index: -1})

	var bs []string
	for i := range 20 {
		bs = append(bs, `{"text": "Select all `+strings.Repeat("x", i)+`", "command": "Select ALL"}`)
	}
	d = toolbarDriver(t, strings.Replace(menuToolbars, `"buttons": [`, `"buttons": [`+strings.Join(bs, ",")+",", 1), "a.txt")
	d.click(widget.Center(d.u.toolbars[0].bar.MoreRect()))
	d.frame()
	check("more menu open", widget.ToolClick{Index: widget.ToolMore})
	d.closeMenu()
	check("more menu closed", widget.ToolClick{Index: -1})
}
