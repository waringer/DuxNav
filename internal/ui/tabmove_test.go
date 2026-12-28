package ui

import (
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
)

// TestTabMove: Tab MOVE moves the tab of the command in its bar; the
// current tab stays current. At its end the command is greyed out.
func TestTabMove(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.settleFocus()
	ws := d.u.ws
	p := ws.Panes[0]
	for range 3 {
		ws.AddTab(0, p.Lister().Path, -1, false)
	}
	d.settle()
	name := map[*app.Lister]string{}
	for i, l := range p.Tabs {
		name[l] = string(rune('a' + i))
	}
	order := func() string {
		s := ""
		for _, l := range p.Tabs {
			s += name[l]
		}
		return s + " " + name[p.Lister()]
	}
	ws.SelectTab(0, 1) // b
	d.u.focusList = true
	d.settleFocus()
	for _, c := range []struct{ line, want string }{
		{"Tab MOVE=left", "bacd b"},
		{"Tab MOVE=right", "abcd b"},
		{"Tab MOVE=last", "acdb b"},
		{"Tab MOVE=first", "bacd b"},
		{"Tab MOVE=right", "abcd b"},
	} {
		d.runBar(c.line)
		if got := order(); got != c.want {
			t.Fatalf("%s: %s, want %s", c.line, got, c.want)
		}
	}

	disabled := func(l *app.Lister, dir string) bool {
		return d.u.commandDisabled(cmdTarget{p: d.u.tabParts(0, l)}, "Tab MOVE="+dir)
	}
	first, mid, last := p.Tabs[0], p.Tabs[1], p.Tabs[3]
	for _, c := range []struct {
		dir              string
		first, mid, last bool
	}{{"left", true, false, false}, {"first", true, false, false}, {"right", false, false, true}, {"last", false, false, true}} {
		if a, b, e := disabled(first, c.dir), disabled(mid, c.dir), disabled(last, c.dir); a != c.first || b != c.mid || e != c.last {
			t.Errorf("%s disabled: first %v, middle %v, last %v", c.dir, a, b, e)
		}
	}

	// Another tab than the current one, as from its menu.
	d.u.runReported(d.gtx(), cmdTarget{p: d.u.tabParts(0, last)}, "Tab MOVE=first")
	if got := order(); got != "dabc b" {
		t.Fatalf("last tab first: %s", got)
	}

	// The keys, up to the end; Alt with an arrow alone still goes back.
	mods := key.ModAlt | key.ModShift
	d.key(key.NameLeftArrow, mods)
	if got := order(); got != "dbac b" {
		t.Fatalf("Alt+Shift+Left: %s", got)
	}
	for range 4 {
		d.key(key.NameRightArrow, mods)
		d.settleFocus()
	}
	if got := order(); got != "dacb b" || d.u.dlg.IsOpen() || d.u.tabAsking(p.Lister()) {
		t.Fatalf("Alt+Shift+Right to the end: %s", got)
	}
	d.key(key.NameLeftArrow, key.ModAlt)
	if got := order(); got != "dacb b" {
		t.Fatalf("Alt+Left moved the tab: %s", got)
	}
	if s := shortcutIn(defaultListBindings, "Go BACK"); s != "Alt+Left" {
		t.Errorf("Go BACK: %q", s)
	}
}

// TestTabMoveSingle: a tab alone has nowhere to go.
func TestTabMoveSingle(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.settleFocus()
	x := cmdTarget{p: d.u.pane(0)}
	for _, dir := range []string{"left", "right", "first", "last"} {
		if err := commands.Check(&cmdCtx{cmdTarget: x, u: d.u}, "Tab MOVE="+dir); !isDisabled(err) {
			t.Errorf("%s: %v", dir, err)
		}
	}
}
