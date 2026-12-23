package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// sepPoint returns the window position of the breadcrumb separator after
// segment i of pane 0, counted from the last segment (0: after the last).
func (d *uiDriver) sepPoint(fromEnd int) f32.Point {
	d.t.Helper()
	crumb := &d.tv().crumb
	last := -1
	for i := range 64 {
		if _, ok := crumb.SeparatorX(i); ok {
			last = i
		}
	}
	x, ok := crumb.SeparatorX(last - fromEnd)
	if last < 0 || !ok {
		d.t.Fatal("separator not drawn")
	}
	h := float32(d.u.th.BarHeight)
	return f32.Pt(float32(d.u.panes[0].nav.Width(layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, d.u.th)+x)+4, markerHeight+h/2)
}

func menuLabels(m *widget.Menu) []string {
	var out []string
	for _, it := range m.Items {
		if !it.Separator {
			out = append(out, it.Label)
		}
	}
	return out
}

func TestBreadcrumbDropdown(t *testing.T) {
	d := newFileDriver(t, "file.txt")
	u := d.u
	l := u.lister()
	root := l.Path
	drawn := func() int {
		n := 0
		for i := range 64 {
			if _, ok := d.tv().crumb.SeparatorX(i); ok {
				n++
			}
		}
		return n
	}
	without := drawn() // no subfolders: no separator after the last segment
	for _, n := range []string{"b", "a", "a/x"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d.settle()

	// The separator after the last segment lists the subfolders.
	d.waitFor("separator after the last segment", func() bool { return drawn() == without+1 })
	d.clickMods(d.sepPoint(0), 0, false)
	d.frame()
	m := u.menu.Menu(0)
	if m == nil {
		t.Fatal("no dropdown")
	}
	d.waitFor("folders", func() bool { return len(m.Items) > 0 && m.Items[0].Label != "Loading…" })
	if got := menuLabels(m); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("items %v", got)
	}
	for _, it := range m.Items {
		if it.Image == nil {
			t.Errorf("%s: dropdown entry without folder icon", it.Label)
		}
	}
	d.key(key.NameDownArrow, 0)
	d.key(key.NameReturn, 0)
	a := filepath.Join(root, "a")
	d.waitFor("navigation", func() bool { return app.SamePath(l.Path, a) && !l.Loading })

	// The separator before the current folder marks it among its siblings.
	d.clickMods(d.sepPoint(1), 0, false)
	d.frame()
	m = u.menu.Menu(0)
	d.waitFor("siblings", func() bool { return m != nil && len(m.Items) > 0 && m.Items[0].Label != "Loading…" })
	if len(m.Items) != 2 || !m.Items[0].Default || m.Items[1].Default {
		t.Fatalf("siblings %+v", m.Items)
	}
	d.key(key.NameEscape, 0)

	// A folder without subfolders says so.
	d.clickMods(d.sepPoint(0), 0, false) // a has x
	d.frame()
	m = u.menu.Menu(0)
	d.waitFor("x", func() bool { return len(m.Items) > 0 && m.Items[0].Label != "Loading…" })
	if got := menuLabels(m); len(got) != 1 || got[0] != "x" {
		t.Fatalf("items %v", got)
	}
}

func TestPathSuggestions(t *testing.T) {
	d := newFileDriver(t, "file.txt")
	u := d.u
	l := u.lister()
	root := l.Path
	for _, n := range []string{"Alpha", "alto", "beta", "Alpha/inner"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d.settle()
	crumb := &d.tv().crumb
	d.key("L", key.ModShortcut)
	d.frame()
	if !crumb.Editing {
		t.Fatal("editor not open")
	}
	sep := string(filepath.Separator)
	d.typeText(root + sep + "al")
	d.waitFor("suggestions", func() bool { s, _ := crumb.Suggestions(); return len(s) == 2 })
	if s, _ := crumb.Suggestions(); s[0] != root+sep+"Alpha" || s[1] != root+sep+"alto" {
		t.Fatalf("suggestions %v", s)
	}
	// ↓ ↑ select, Tab takes it and lists the next level.
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	if _, sel := crumb.Suggestions(); sel != 1 {
		t.Fatalf("↓↓ selected %d", sel)
	}
	d.key(key.NameUpArrow, 0)
	if _, sel := crumb.Suggestions(); sel != 0 {
		t.Fatalf("↑ selected %d", sel)
	}
	d.key(key.NameTab, 0)
	if got := crumb.Text(); got != root+sep+"Alpha"+sep {
		t.Fatalf("text %q", got)
	}
	d.waitFor("next level", func() bool { s, _ := crumb.Suggestions(); return len(s) == 1 })
	// Esc closes the list first, then Enter navigates to the typed text.
	d.key(key.NameEscape, 0)
	if s, _ := crumb.Suggestions(); len(s) != 0 || !crumb.Editing {
		t.Fatal("Esc did not close the list only")
	}
	d.key(key.NameReturn, 0)
	alpha := filepath.Join(root, "Alpha")
	d.waitFor("navigation", func() bool { return app.SamePath(l.Path, alpha) && !l.Loading })

	// Environment variables are expanded on submit.
	t.Setenv("DUXNAV_TEST_DIR", root)
	d.key("L", key.ModShortcut)
	d.frame()
	d.typeText("%DUXNAV_TEST_DIR%" + sep + "beta")
	d.key(key.NameReturn, 0)
	beta := filepath.Join(root, "beta")
	d.waitFor("env navigation", func() bool { return app.SamePath(l.Path, beta) && !l.Loading })

	// A folder named a no-break space (U+00A0) keeps its name on submit.
	nbsp := filepath.Join(root, " ")
	if err := os.Mkdir(nbsp, 0o755); err != nil {
		t.Fatal(err)
	}
	d.key("L", key.ModShortcut)
	d.frame()
	d.typeText(nbsp)
	d.key(key.NameReturn, 0)
	d.waitFor("nbsp navigation", func() bool { return l.Path == nbsp && !l.Loading })
}

func TestSplitAndExpandPath(t *testing.T) {
	for q, want := range map[string][2]string{`C:\Win`: {`C:\`, "Win"}, `\srv\`: {`\srv\`, ""}, "Doc": {"", "Doc"}} {
		if p, s := splitQuery(q); p != want[0] || s != want[1] {
			t.Errorf("splitQuery(%q) = %q, %q", q, p, s)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if got := expandPath(`~\x`); got != home+`\x` {
		t.Errorf("expandPath: %q", got)
	}
	if got := expandPath(`a~b`); got != `a~b` {
		t.Errorf("expandPath: %q", got)
	}
}

func TestBreadcrumbDropdownStaysBelow(t *testing.T) {
	d := newFileDriver(t)
	u := d.u
	root := u.lister().Path
	for i := range 300 {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("dir%03d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d.u.lister().Refresh()
	d.waitFor("listing", func() bool { return u.lister().Dirs == 300 })
	p := d.sepPoint(0)
	d.clickMods(p, 0, false)
	d.frame()
	m := u.menu.Menu(0)
	d.waitFor("folders", func() bool { return m != nil && len(m.Items) == 300 })
	d.frame()
	if r := u.menu.Rect(0); float32(r.Min.Y) < p.Y {
		t.Fatalf("menu %v moved above the bar (y %v)", r, p.Y)
	}
}

// segPoint returns the window position of the middle of segment i (0 is
// the first drawn segment) of the breadcrumb of pane 0.
func (d *uiDriver) segPoint(i int) f32.Point {
	d.t.Helper()
	segs := d.tv().crumb.Segments()
	if i >= len(segs) {
		d.t.Fatalf("segment %d not drawn (%d)", i, len(segs))
	}
	r := segs[i].Rect
	x := d.u.panes[0].nav.Width(layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, d.u.th)
	return f32.Pt(float32(x+(r.Min.X+r.Max.X)/2), markerHeight+float32(d.u.th.BarHeight)/2)
}

func TestBreadcrumbContextMenu(t *testing.T) {
	d := newFileDriver(t, "file.txt")
	d.frame()
	last := len(d.tv().crumb.Segments()) - 1
	path := d.tv().crumb.Segments()[last].Path

	// A right click on a segment opens its menu; the location does not change.
	d.clickMods(d.segPoint(last), 0, true)
	d.frame()
	m := d.u.menu.Menu(0)
	if m == nil {
		t.Fatal("no context menu")
	}
	got := menuLabels(m)
	for _, want := range []string{"Open", "Open in new tab", "Copy path", "Add to favorites"} {
		if !slices.Contains(got, want) {
			t.Fatalf("menu %v lacks %q", got, want)
		}
	}
	if !app.SamePath(d.u.lister().Path, path) {
		t.Fatalf("path changed to %q", d.u.lister().Path)
	}
	d.key(key.NameEscape, 0)

	// The first segment is the drive: its menu opens too; Open navigates there.
	first := d.tv().crumb.Segments()[0].Path
	d.clickMods(d.segPoint(0), 0, true)
	d.frame()
	m = d.u.menu.Menu(0)
	if m == nil {
		t.Fatal("no context menu on the first segment")
	}
	for i, it := range m.Items {
		if it.Label == "Open" {
			d.u.menuActs[it.ID](layout.Context{})
			_ = i
		}
	}
	d.settle()
	if !app.SamePath(d.u.lister().Path, first) {
		t.Fatalf("Open went to %q, want %q", d.u.lister().Path, first)
	}
}

func TestBreadcrumbRightDragNoMenu(t *testing.T) {
	d := newFileDriver(t, "file.txt")
	d.frame()
	last := len(d.tv().crumb.Segments()) - 1
	got := d.recordDrags()
	d.pressMove(d.segPoint(last), 30, true, true, 0)
	d.frame()
	if d.u.menu.Menu(0) != nil {
		t.Fatal("a right drag opened the context menu")
	}
	if len(*got) != 1 || !(*got)[0].right {
		t.Fatalf("drags %v", *got)
	}
}

// dirOf lists a path rooted without drive (\x) on the drive of base, a
// relative one in base, others as typed; none that depends on the process.
func TestSuggestDirOf(t *testing.T) {
	for _, c := range []struct{ base, parent, want string }{
		{`D:\a\b`, `\`, `D:\`},
		{`D:\a\b`, `\x\`, `D:\x`},
		{`D:\a\b`, `/x/`, `D:\x`},
		{`D:\a\b`, `D:x\`, ``},
		{`\\srv\share\a`, `\x\`, `\\srv\share\x`},
		{`D:\a\b`, `x\`, `D:\a\b\x`},
		{`D:\a\b`, `E:\x\`, `E:\x\`},
		{`D:\a\b`, `\\srv\`, `\\srv\`},
		{`D:\a\b`, `\\`, `\\`},
		{`D:\a\b`, "", `D:\a\b`},
		{"", `\x\`, ``},
		{app.ThisPC, `x\`, ``},
	} {
		s := pathSuggest{base: c.base}
		if got := s.dirOf(c.parent); got != c.want {
			t.Errorf("base %q, %q: %q, want %q", c.base, c.parent, got, c.want)
		}
	}
}
