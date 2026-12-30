package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/platform/dnd"
)

// ctxState returns the entries of contextmenu.json as the page holds them:
// their texts, "-" for a separator, "?" for one that cannot be read, a
// submenu with its items in brackets.
func ctxState(u *Window) string {
	var out []string
	var items func(bs []toolButton) string
	label := func(b toolButton) string {
		switch {
		case b.Separator:
			return "-"
		case b.Menu != nil:
			return b.Text + "[" + items(b.Menu) + "]"
		}
		return b.Text
	}
	items = func(bs []toolButton) string {
		var s []string
		for _, b := range bs {
			s = append(s, label(b))
		}
		return strings.Join(s, " ")
	}
	for _, e := range u.ctxMenuState.entries {
		if !e.decoded {
			out = append(out, "?")
			continue
		}
		out = append(out, label(e.def.toolButton))
	}
	return strings.Join(out, " ")
}

// TestCtxMoveTo: moveTo moves entries at the top and into and out of
// submenus; an entry that goes into a submenu loses its filter, with a
// notice if it had one; an item that comes to the top is for every file.
// Places that cannot take the entry say why and change nothing.
func TestCtxMoveTo(t *testing.T) {
	for _, c := range []struct {
		name     string
		data     string
		from, to toolRow
		at       toolRow
		state    string
		notice   string
	}{
		{"before", ctxPageFile, toolRow{button: 4}, toolRow{button: 0}, toolRow{button: 0},
			"Conv Git[Log - Status] ? Half[A B] -", ""},
		{"after", ctxPageFile, toolRow{button: 0}, toolRow{button: 3}, toolRow{button: 2},
			"? Half[A B] Git[Log - Status] - Conv", ""},
		{"end", ctxPageFile, toolRow{button: 0}, toolRow{button: 5}, toolRow{button: 4},
			"? Half[A B] - Conv Git[Log - Status]", ""},
		{"item out", ctxPageFile, toolRow{button: 0, item: []int{0}}, toolRow{button: 1}, toolRow{button: 1},
			"Git[- Status] Log ? Half[A B] - Conv", ""},
		{"filter in", ctxPageFile, toolRow{button: 4}, toolRow{button: 0, item: []int{0}}, toolRow{button: 0, item: []int{0}},
			"Git[Conv Log - Status] ? Half[A B] -", `The filter of "Conv" was dropped.`},
		{"plain in", ctxFilterFile, toolRow{button: 0}, toolRow{button: 2, item: []int{1}}, toolRow{button: 1, item: []int{1}},
			"Conv Git[Log Plain]", ""},
		{"item down", ctxPageFile, toolRow{button: 0, item: []int{0}}, toolRow{button: 0, item: []int{3}}, toolRow{button: 0, item: []int{2}},
			"Git[- Status Log] ? Half[A B] - Conv", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := ctxPageDriver(t, c.data)
			u := d.u
			doc := u.ctxPanel.doc
			before := ctxState(u)
			if at, err := doc.moveTo(c.from, c.to, false); err != nil || ctxState(u) != before || !at.samePlace(c.at) {
				t.Fatalf("apply false: %v at %d %v, %q", err, at.button, at.item, ctxState(u))
			}
			at, err := doc.moveTo(c.from, c.to, true)
			if err != nil || !at.samePlace(c.at) || ctxState(u) != c.state {
				t.Fatalf("%v at %d %v: %q", err, at.button, at.item, ctxState(u))
			}
			if n := errStr(doc.takeNotice()); n != c.notice {
				t.Errorf("notice %q", n)
			}
			if n := errStr(doc.takeNotice()); n != "" {
				t.Errorf("notice again %q", n)
			}
			for _, e := range u.ctxMenuState.entries {
				if e.decoded && e.def.Text == "Log" && (e.def.Match != nil || e.def.Folders) {
					t.Errorf("Log at the top: %v %v", e.def.Match, e.def.Folders)
				}
			}
		})
	}

	d := ctxPageDriver(t, ctxPageFile)
	doc := d.u.ctxPanel.doc
	before := ctxState(d.u)
	for _, c := range []struct {
		name     string
		from, to toolRow
		want     string
	}{
		{"into itself", toolRow{button: 0}, toolRow{button: 0, item: []int{1}}, errToolIntoItself.Error()},
		{"unread into a menu", toolRow{button: 1}, toolRow{button: 0, item: []int{0}}, "Fix it in contextmenu.json."},
		{"unknown field", toolRow{bar: -1, button: -1}, toolRow{button: 0}, "Fix it in contextmenu.json."},
		{"into a separator", toolRow{button: 0, item: []int{0}}, toolRow{button: 3, item: []int{0}}, errToolNeedButton.Error()},
		{"bad into good", toolRow{button: 2, item: []int{1}}, toolRow{button: 0, item: []int{0}}, "unknown command"},
	} {
		_, err := doc.moveTo(c.from, c.to, true)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if ctxState(d.u) != before {
		t.Errorf("changed: %q", ctxState(d.u))
	}

	d2 := ctxPageDriver(t, ctxFilterFile)
	if _, err := d2.u.ctxPanel.doc.moveTo(toolRow{button: 2, item: []int{0}}, toolRow{button: 0}, true); err != errToolLastMove {
		t.Errorf("last item: %v", err)
	}
	if n := d2.u.ctxPanel.doc.children(toolRow{button: -1}); n != 3 {
		t.Errorf("children of the top: %d", n)
	}
}

// TestCtxDragRows: rows dragged in the table move; the status row tells a
// filter dropped; the file, the menus and their keys follow.
func TestCtxDragRows(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Plain")
	d.moveRow("Conv", "Git", 0.5) // into Git, as its last item
	if s := ctxState(u); s != "Plain Git[Log Conv]" {
		t.Fatalf("Conv into Git: %q (note %q)", s, errStr(p.note))
	}
	if errStr(p.note) != `The filter of "Conv" was dropped.` {
		t.Errorf("note %q", errStr(p.note))
	}
	if r, _ := p.cursorRow(); r.label() != "Conv" || len(r.item) != 1 {
		t.Errorf("cursor on %q", r.label())
	}
	_, es := savedCtxEntries(t, u)
	if ts := entryTexts(toMaps(es[1]["menu"])); !slices.Equal(ts, []string{"Log", "Conv"}) {
		t.Fatalf("saved menu %v", ts)
	}
	if e := ctxEntry(u, "Git"); e == nil || e.index != 1 {
		t.Fatalf("keys: Git %v", e)
	}

	d.moveRow("Log", "Plain", 0.1) // before Plain
	if s := ctxState(u); s != "Log Plain Git[Conv]" || errStr(p.note) != "" {
		t.Fatalf("Log up: %q, note %q", s, errStr(p.note))
	}
	if e := ctxEntry(u, "Log"); e == nil || !e.matches("x.txt", false) || e.matches("x", true) || e.index != 0 {
		t.Fatalf("menus: Log %v", e)
	}
	d.moveRow("Git", "Conv", 0.5) // into itself
	if s := ctxState(u); s != "Log Plain Git[Conv]" || errStr(p.note) != errToolIntoItself.Error() {
		t.Fatalf("Git into Conv: %q, note %q", s, errStr(p.note))
	}
}

// TestCtxCommands: the command list adds its lines to the context menu:
// Enter where New puts an entry, a drag where it is let go.
func TestCtxCommands(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, p, c := d.u, &d.u.ctxPanel, &d.u.toolCmds
	d.ctxToTable("Plain")
	d.key("L", key.ModShortcut)
	d.settleFocus()
	if !c.show || !c.focused {
		t.Fatalf("Ctrl+L: shown %v, focused %v, note %q", c.show, c.focused, errStr(p.note))
	}
	c.setCursor(slices.Index(cmdShown(u), "Clipboard COPY"))
	d.key(key.NameReturn, 0)
	if s := ctxState(u); s != "Plain Clipboard COPY Conv Git[Log]" {
		t.Fatalf("Enter: %q (note %q)", s, errStr(c.note))
	}
	if e := ctxEntry(u, "Clipboard COPY"); e == nil || !e.matches("x.txt", false) || e.index != 1 {
		t.Fatalf("menus: %v", e)
	}
	if r, _ := p.cursorRow(); r.label() != "Clipboard COPY" {
		t.Errorf("cursor on %q", r.label())
	}

	p.cursorTo(d.ctxRowOf("Git"))
	c.setCursor(slices.Index(cmdShown(u), "Go BACK"))
	u.addToolCmd()
	if s := ctxState(u); s != "Plain Clipboard COPY Conv Git[Go BACK Log]" {
		t.Fatalf("on Git: %q (note %q)", s, errStr(c.note))
	}

	d.frame()
	to := d.toolRowAt("Plain", 0.9)
	d.toolDragTo(d.cmdRowAt("Clipboard COPY"), to, false)
	d.frame()
	if fd := u.fileDrop; !c.drag.on || !fd.on || !fd.panel || fd.err != nil || fd.slot.frame {
		t.Fatalf("marked %+v (drag %+v)", fd, c.drag)
	}
	d.toolRelease(to)
	if s := ctxState(u); s != "Plain Clipboard COPY Clipboard COPY Conv Git[Go BACK Log]" {
		t.Fatalf("dragged after Plain: %q (note %q)", s, errStr(c.note))
	}
	_, es := savedCtxEntries(t, u)
	if len(es) != 5 || es[1]["command"] != "Clipboard COPY" {
		t.Fatalf("saved %v", es)
	}
	before := ctxState(u)
	if _, err := p.doc.addAt(toolButton{Text: "X", Command: cmdLines{"Foo"}}, toolRow{button: 0}, true); err == nil || ctxState(u) != before {
		t.Errorf("a bad entry: %v, %q", err, ctxState(u))
	}
	if _, err := p.doc.addAt(cmdButton("Go UP"), toolRow{button: 0}, false); err != nil || ctxState(u) != before {
		t.Errorf("apply false: %v, %q", err, ctxState(u))
	}
}

// TestCtxFileDrop: a program dropped on the table of the page becomes an
// entry that runs it with the entries the menu is opened for; another file
// opens, a folder goes. The drop zone says "Add entry".
func TestCtxFileDrop(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u := d.u
	file, dir := newDropFiles(t)
	prog := filepath.Join(filepath.Dir(file), "My Tool.exe")
	if err := os.WriteFile(prog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tg := newDropTarget(u)
	tg.vol = fakeVolumes

	pt := imagePt(d.toolRowAt("Plain", 0.9))
	var m dropMap
	u.toolbarDropZones(&m)
	if z, ok := m.at(pt); !ok || z.label != "Add entry" {
		t.Fatalf("zone %q, %v", z.label, ok)
	}
	if e, _ := tg.Over([]string{prog}, 0, pt); e != dnd.Link {
		t.Fatalf("over the table: %v", e)
	}
	d.frame()
	if fd := u.fileDrop; !fd.on || !fd.panel || fd.err != nil || fd.slot.frame {
		t.Fatalf("marked %+v", fd)
	}
	tg.Drop([]string{prog}, 0, pt, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("program", func() bool { return len(u.ctxMenuState.entries) == 4 })
	want := map[string]string{"My Tool": "Run PATH=" + command.Quote(prog) + " {selpaths}"}
	d.dropFiles(tg, []string{file}, 0, imagePt(d.toolRowAt("Git", 0.1)))
	d.waitFor("file", func() bool { return len(u.ctxMenuState.entries) == 5 })
	want["My Notes"] = "Open PATH=" + command.Quote(file)
	d.dropFiles(tg, []string{dir}, 0, imagePt(d.toolRowAt("Log", 0.1)))
	d.waitFor("folder", func() bool { return len(u.ctxMenuState.entries[4].def.Menu) == 2 })
	want["sub.d"] = "Go PATH=" + command.Quote(dir)
	if s := ctxState(u); s != "Plain My Tool Conv My Notes Git[sub.d Log]" {
		t.Fatalf("dropped: %q", s)
	}
	_, es := savedCtxEntries(t, u)
	got := map[string]string{}
	for _, e := range es {
		if s, ok := e["command"].(string); ok {
			got[e["text"].(string)] = s
		}
	}
	got["sub.d"] = toMaps(es[4]["menu"])[0]["command"].(string)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
	if e := ctxEntry(u, "My Tool"); e == nil || !e.matches("x.txt", false) {
		t.Errorf("menus: %v", e)
	}
}

// TestCtxAddBlocked: a toolbars.json that cannot be read stops adding to
// the toolbars and their page, not to the page "Context menu".
func TestCtxAddBlocked(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, c := d.u, &d.u.toolCmds
	u.toolbarsState.readErr = errors.New("broken")
	d.ctxToTable("Plain")
	d.key("L", key.ModShortcut)
	d.settleFocus()
	c.setCursor(slices.Index(cmdShown(u), "Clipboard COPY"))
	u.addToolCmd()
	if s := ctxState(u); s != "Plain Clipboard COPY Conv Git[Log]" || errStr(c.note) != "" {
		t.Fatalf("context menu: %q, note %q", s, errStr(c.note))
	}
	var m dropMap
	u.toolbarDropZones(&m)
	if len(m.zones) != 1 || m.zones[0].label != "Add entry" {
		t.Fatalf("zones %+v", m.zones)
	}
	if u.barDragAllowed() {
		t.Error("toolbars: drags allowed")
	}

	d.runLine("Settings PAGE=toolbars")
	d.settleFocus()
	if u.menuPage != &u.toolPanel {
		t.Fatal("no page Toolbars")
	}
	n := len(u.toolbarsState.bars)
	u.addToolCmd()
	if errStr(c.note) != errToolUnreadable.Error() || len(u.toolbarsState.bars) != n {
		t.Fatalf("toolbars: note %q", errStr(c.note))
	}
}
