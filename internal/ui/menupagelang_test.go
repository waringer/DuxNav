package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// barsBad has every kind of row and place of a toolbar, and an entry with
// each error a toolbar or a button can have.
const barsBad = `{"version": 2, "extra": 1, "toolbars": [
	{"name": "Main", "buttons": [
		{"text": "One", "icon": "tabler:copy", "tip": "Copy it", "command": "Copy"},
		{"separator": true},
		{"text": "Sub", "menu": [
			{"text": "Here", "command": "Go UP"},
			{"separator": true},
			{"text": "More", "menu": [{"text": "Deep", "command": "Go BACK"}]}]},
		{"text": "Split", "command": ["Go UP", "Go BACK"], "menu": [{"text": "Var", "command": "Go UP"}]},
		{"text": "E1"}, {"command": "Go UP"}, {"text": "E3", "icon": "tabler:nope", "command": "Go UP"},
		{"text": "E4", "icon": "shell:", "command": "Go UP"}, {"text": "E5", "icon": "x", "command": "Go UP"},
		{"text": "E6", "command": []}, {"text": "E7", "command": ["Go UP", ""]}, {"text": "E8", "command": ""},
		{"text": "E9", "command": ["Go UP", "Foo"]}, {"text": "E10", "command": "Foo"}, {"text": "E11", "command": "Go UP\nGo UP"},
		{"text": "E12", "command": 3}, {"text": "E13", "separator": true}, {"text": "E14", "menu": []},
		{"text": "E15", "menu": [{"command": "Go UP"}]}, {"text": "E16", "menu": [{"text": "a", "command": "Go UP", "menu": []}]},
		{"text": "E17", "menu": [{"text": "a"}]}, {"text": "E18", "menu": [{"text": "a", "tip": "b", "menu": [{"text": "c", "command": "Go UP"}]}]},
		{"text": "E19", "menu": [{"text": "a", "menu": [{"text": "b", "command": "Foo"}]}]}, {"text": "E20", "menu": [{}]},
		{"text": "E21", "colour": 1}]},
	{"name": "Files", "hidden": true, "row": "same", "buttons": [{"text": "X", "command": "Go UP"}]},
	{"default": "view", "position": "bottom", "row": "same", "offset": 7, "name": "Low"},
	{"default": "tools", "align": "right", "offset": 9},
	{"name": "Empty", "buttons": []},
	{"name": 3}, {"offset": -1}, {"row": "x"}, {"align": "x"}, {"position": "x"}, {"default": "foo"}, {"default": "files", "buttons": []}
]}`

// ctxBad is the same for the context menu.
const ctxBad = `{"version": 1, "future": {"x": 1}, "entries": [
	{"text": "Git", "folders": true, "match": [], "menu": [{"text": "Log", "command": "Go UP"}]},
	{"text": "All", "command": "Go UP"},
	{"text": "Both", "folders": true, "command": "Go UP"},
	{"text": "Conv", "match": ["*.jpg", "re:a b"], "folders": true, "command": "Go UP"},
	{"text": "None", "match": [], "command": "Go UP"},
	{"separator": true},
	{"separator": true, "folders": true},
	{"text": "Re", "match": ["re:("], "command": "Go UP"},
	{"text": "Blank", "match": [""], "command": "Go UP"},
	{"command": "Go UP"},
	{"text": "Odd", "colour": 1}
]}`

// pageAsker collects what the menu pages show.
type pageAsker struct {
	asker
	p    *toolPanel
	hide []string // old, new: paths of this run
}

func (a *pageAsker) add(what string, lines ...string) {
	q := asked{name: what}
	q.dlg.Text = strings.Join(lines, "\n")
	a.all = append(a.all, q)
}

// texts returns what is drawn in r, texts of the same line in one.
func (a *pageAsker) texts(r image.Rectangle) []string {
	a.d.frame()
	a.d.frame()
	var ls []string
	y := -1
	for _, x := range a.d.drawn() {
		if !x.at.Min.In(r) {
			continue
		}
		if len(ls) > 0 && x.at.Min.Y == y {
			ls[len(ls)-1] += " | " + x.text
		} else {
			ls = append(ls, x.text)
		}
		y = x.at.Min.Y
	}
	return ls
}

// done returns what was noted, without the paths of this run.
func (a *pageAsker) done() []asked {
	r := strings.NewReplacer(a.hide...)
	for i := range a.all {
		a.all[i].dlg.Text = r.Replace(a.all[i].dlg.Text)
		a.all[i].name = r.Replace(a.all[i].name)
	}
	return a.all
}

// gone returns a missing path; it and the reason of the system are hidden.
func (a *pageAsker) gone() string {
	p := filepath.Join(a.d.t.TempDir(), "gone")
	_, err := os.Stat(p)
	a.hide = append([]string{err.Error(), "WHY"}, append(a.hide, p, "GONE")...)
	return p
}

const farAway = 1 << 20

// page returns the texts of the whole page, below those under its table.
func (a *pageAsker) page() []string {
	a.d.frame()
	return a.texts(image.Rect(a.p.origin.X, a.p.origin.Y, farAway, farAway))
}

func (a *pageAsker) below() []string {
	a.d.frame()
	return a.texts(image.Rect(a.p.origin.X, a.p.origin.Y+a.p.tableY+a.p.tableSize.Y, farAway, farAway))
}

// menu notes the open menu with its submenus.
func (a *pageAsker) menu(what string, open func()) {
	open()
	var ls []string
	var add func(in string, items []dwidget.MenuItem)
	add = func(in string, items []dwidget.MenuItem) {
		for _, it := range items {
			ls = append(ls, in+it.Label+" | "+it.Shortcut)
			if it.Sub != nil {
				add(in+"> ", it.Sub.Items)
			}
		}
	}
	add("", a.d.u.menu.Menu(0).Items)
	a.d.u.menu.Close()
	a.add(what, ls...)
}

// cursor puts the cursor on the row labelled label.
func (a *pageAsker) cursor(label string) toolRow {
	a.d.t.Helper()
	k := slices.IndexFunc(a.p.shown, func(i int) bool { return a.p.rows[i].label() == label })
	if k < 0 {
		a.d.t.Fatalf("no row %q", label)
	}
	a.p.setCursor(k)
	return a.p.rows[a.p.shown[k]]
}

// note notes the status row after f.
func (a *pageAsker) note(what string, f func()) {
	f()
	ls := a.below()
	if len(ls) == 0 {
		a.d.t.Fatalf("%s: no status", what)
	}
	a.add(what, ls[0])
}

// fields notes the fields of the row being edited, with the status of each.
func (a *pageAsker) fields(what string) {
	ed := &a.p.edit
	if !ed.on {
		a.d.t.Fatalf("%s: not editing", what)
	}
	ls := a.below()[1:]
	for k := range ed.fields {
		ed.cur = k
		ls = append(ls, a.below()[0])
	}
	ed.cur = 0
	a.add(what, ls...)
}

// typed notes why text cannot be used in field name of the row label.
func (a *pageAsker) typed(label, name, text string) {
	u := a.d.u
	a.cursor(label)
	u.startToolEdit(a.d.gtx(), a.p)
	a.put(name, text)
	if u.leaveToolEdit(a.p) {
		a.d.t.Fatalf("%s: %s takes %q", label, name, text)
	}
	a.add(fmt.Sprintf("%s: %s <%s>", label, name, text), a.below()...)
	u.cancelToolEdit(a.d.gtx(), a.p)
}

// put types text into field name.
func (a *pageAsker) put(name, text string) {
	ed := &a.p.edit
	k := slices.IndexFunc(ed.fields, func(f *toolField) bool { return f.name == name })
	if k < 0 {
		a.d.t.Fatalf("no field %s", name)
	}
	ed.cur = k
	ed.fields[k].editor.SetText(text)
}

// rows notes the page and the details of each of its rows.
func (a *pageAsker) rows(what string) {
	a.add(what, a.page()...)
	for i, k := range a.p.shown {
		a.p.setCursor(i)
		a.add(fmt.Sprintf("%s row %d %q", what, i, a.p.rows[k].def.Text), a.below()[1:]...)
	}
}

func newPageAsker(t *testing.T, d *uiDriver, p *toolPanel, tag string, hide ...string) *pageAsker {
	d.speak(tag)
	d.wider, d.taller = 900, 3000
	d.frame()
	if dir, err := config.Dir(); err == nil {
		hide = append(hide, dir, "CONFIG")
	}
	return &pageAsker{asker: asker{d: d}, p: p, hide: hide}
}

// menuPageTexts are the texts of the pages "Toolbars", "Context menu" and
// "Favorites" in the language tag, with the command list, the icon panel
// and every reason why something cannot be done.
func menuPageTexts(t *testing.T, tag string) []asked {
	return slices.Concat(barPageTexts(t, tag), ctxPageTexts(t, tag), favPageTexts(t, tag))
}

func barPageTexts(t *testing.T, tag string) []asked {
	d := toolPanelDriver(t, barsBad)
	u, p := d.u, &d.u.toolPanel
	d.openToolPanel()
	a := newPageAsker(t, d, p, tag)
	gtx := func() layout.Context { return d.gtx() }
	for _, bar := range []int{2, 3} { // the buttons of the defaults are tested elsewhere
		p.setCursor(slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].bar == bar }))
		p.fold(foldCollapse)
	}
	a.rows("toolbars")
	for _, l := range []string{"Main", "Files", "One", "Here"} {
		a.menu("menu of "+l, func() { a.cursor(l); u.toolContextMenu(p, image.Pt(300, 300)) })
	}
	a.menu("menu of a collapsed row", func() {
		a.cursor("Sub")
		p.fold(foldCollapse)
		u.toolContextMenu(p, image.Pt(300, 300))
	})
	p.fold(foldExpand)
	a.menu("free menu", func() { u.toolFreeMenu(p, image.Pt(300, 300)) })

	for _, l := range []string{"Main", "One", "More"} {
		a.cursor(l)
		u.startToolEdit(gtx(), p)
		a.fields("fields of " + l)
		u.cancelToolEdit(gtx(), p)
	}
	a.cursor("One")
	u.startToolEdit(gtx(), p)
	a.put(toolFieldCommand, "Go UP")
	a.add("syntax", a.below()[0])
	u.cancelToolEdit(gtx(), p)
	a.typed("One", toolFieldIcon, "tabler:nope")
	a.typed("One", toolFieldIcon, "shell:")
	a.typed("One", toolFieldIcon, "x")
	a.typed("One", toolFieldCommand, "")
	a.typed("One", toolFieldCommand, "Foo")
	a.typed("One", toolFieldCommand, "Go UP\nFoo")
	a.typed("Here", toolFieldText, "")
	for kind, name := range toolNewArgs {
		if kind == toolNewSeparator {
			continue
		}
		a.cursor("Here")
		u.toolNewAction(gtx(), p, kind)
		a.add("new "+name, a.page()...)
		if kind != toolNewToolbar {
			if u.leaveToolEdit(p) {
				t.Fatalf("empty %s is taken", name)
			}
			a.add("empty "+name, a.below()...)
		}
		if kind == toolNewButton {
			a.put(toolFieldText, "T")
			u.leaveToolEdit(p)
			a.add("button without a command", a.below()...)
		}
		u.cancelToolEdit(gtx(), p)
	}
	act := func(what, label string, f func()) {
		a.note(what, func() { a.cursor(label); p.note = nil; f() })
	}
	do := func(n int) func() { return func() { u.toolStructAction(gtx(), p, n) } }
	act("up", "Main", do(toolActUp))
	act("down", "Deep", do(toolActDown))
	act("last item", "Deep", do(toolActRemove))
	act("duplicate toolbar", "Main", do(toolActDuplicate))
	act("reset", "Main", u.resetToolbar)
	act("restore", "Files", func() { u.restoreToolbar("files", false) })
	a.note("separator", func() {
		p.setCursor(slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].kind == toolKindSeparator }))
		u.startToolEdit(gtx(), p)
	})
	act("edit an unreadable one", "E21", func() { u.startToolEdit(gtx(), p) })
	a.note("unknown field", func() { p.setCursor(0); u.toolStructAction(gtx(), p, toolActRemove) })
	act("item without a menu", "Main", func() { u.toolNewAction(gtx(), p, toolNewItem) })
	a.note("button without a toolbar", func() { p.setCursor(0); u.toolNewAction(gtx(), p, toolNewButton) })
	for _, l := range []string{"Sub", "More", "Main", "Files"} {
		a.open("remove "+l, func() { a.cursor(l); u.toolStructAction(gtx(), p, toolActRemove) })
	}
	a.open("reset all", u.resetAllToolbarsAsk)

	// Dropping.
	zones := func(what string) {
		d.frame()
		var m dropMap
		u.toolbarDropZones(&m)
		var ls []string
		for _, z := range m.zones {
			ls = append(ls, z.label+" | "+z.altHint)
		}
		a.add(what, ls...)
	}
	u.toolbarOff = false
	zones("drop on toolbars")
	u.toolbarOff = true
	gone := a.gone()
	drop := func() {
		d.frame()
		r, _ := u.toolRowsRect()
		h := int(u.th.RowHeight)
		k := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].kind == toolKindButton || p.rows[i].kind == toolKindItem })
		u.dropToolbarFile([]string{gone}, r.Min.Add(image.Pt(50, k*h+2)))
		d.waitFor("the dialog", u.dlg.IsOpen)
	}
	a.open("drop a missing file", drop)

	// The command list.
	c := &u.toolCmds
	u.openToolCmds()
	d.settleFocus()
	c.filter.Set("CreateFolder")
	c.refilter()
	list := func(what string) {
		d.frame()
		ls := a.texts(image.Rect(c.origin.X, c.origin.Y, farAway, farAway))
		a.add(what, ls...)
	}
	list("commands")
	a.add("title of the commands", c.list.Columns[0].Title)
	c.filter.Set(c.all[slices.IndexFunc(c.all, func(l cmdEntry) bool { return !l.ok })].line)
	c.refilter()
	c.setCursor(slices.IndexFunc(c.shown, func(i int) bool { return !c.all[i].ok }))
	u.addToolCmd()
	list("a heading")
	c.filter.Set("CreateFolder")
	c.refilter()
	c.setCursor(slices.IndexFunc(c.shown, func(i int) bool { return c.all[i].ok }))
	a.cursor("One")
	u.startToolEdit(gtx(), p)
	u.addToolCmd()
	list("while editing")

	// The icon panel.
	u.openToolIconPanel()
	d.settleFocus()
	icons := func(what string) {
		ip := &u.iconPanel
		d.frame()
		a.add(what, append(a.texts(image.Rectangle{Min: ip.origin, Max: ip.origin.Add(ip.size)}), ip.path.Hint)...)
	}
	icons("icon panel")
	txt := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(txt, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.hide = append(a.hide, txt, "TXT")
	ip := &u.iconPanel
	for _, f := range []string{gone, txt} {
		u.setIconSource(f)
		d.waitFor("the icons", func() bool { return ip.count >= 0 })
		icons("no icons")
	}
	ip.count, ip.problem = -1, nil
	icons("loading")
	ip.system = nil
	a.menu("icon source", u.iconSourceMenu)
	ip.file, ip.count = filepath.Join("d", "y.ico"), 5
	ip.grid.N = 5
	u.setToolIcon(p, "")
	ip.grid.Cursor = 2
	ip.grid.Sel = 2
	a.add("icon of a file", u.iconPanelStatus(0))
	u.setIconSource("")
	a.add("no icon", u.iconPanelStatus(0))
	u.cancelToolEdit(gtx(), p)
	icons("no entry")
	u.closeIconPanel(gtx())

	// Hints about the file.
	st := &u.toolbarsState
	hints := func(what string) { a.add(what, p.doc.hint(), p.doc.note(), p.doc.path()) }
	st.plain = false
	hints("comments")
	bars, other := st.bars, st.other
	st.other, st.bars = st.other[:1], nil
	hints("one error")
	st.bars, st.other = bars, other
	st.readErr, st.kept = fmt.Errorf("why"), true
	hints("kept")
	u.menuChanged(p)
	act("read only", "Main", do(toolActUp))
	act("edit read only", "Main", func() { u.startToolEdit(gtx(), p) })
	a.open("reset all, unreadable", u.resetAllToolbarsAsk)
	st.kept = false
	hints("unreadable")
	st.exists, st.readErr = false, nil
	hints("no file")
	st.exists = true

	// The reasons of dragging, which have no place in the lists above.
	var ls []string
	for _, e := range []error{errToolIntoItself, errToolLastMove, errToolBarsOnly, errToolSeqRuns, errToolEditing, errToolUnreadable, errToolReadOnly,
		errToolOutside, errToolBottom, errToolTop, errToolHasDefault, errToolNotDefault, errToolNeedBar, errToolNeedButton, errCmdHeading, errPatternsOff} {
		ls = append(ls, i18n.ErrText(e))
	}
	a.add("reasons", ls...)
	return a.done()
}

func ctxPageTexts(t *testing.T, tag string) []asked {
	d := ctxPageDriver(t, ctxBad)
	u, p := d.u, &d.u.ctxPanel
	a := newPageAsker(t, d, p, tag)
	p.fold(foldNone)
	a.rows("context menu")
	a.menu("context menu, menu of a row", func() { a.cursor("Conv"); u.toolContextMenu(p, image.Pt(300, 300)) })
	for _, l := range []string{"Conv", "Git"} {
		a.cursor(l)
		u.startToolEdit(d.gtx(), p)
		a.fields("context menu, fields of " + l)
		u.cancelToolEdit(d.gtx(), p)
	}
	a.typed("Conv", toolFieldPatterns, "re:(")
	a.typed("Conv", toolFieldPatterns, `"`)
	a.typed("Conv", toolFieldPatterns, `""`)
	a.cursor("Git")
	u.toolNewAction(d.gtx(), p, toolNewSubmenu)
	u.leaveToolEdit(p)
	a.add("empty submenu", a.page()...)
	u.cancelToolEdit(d.gtx(), p)
	d.frame()
	a.note("context menu, separator", func() {
		p.setCursor(slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].kind == toolKindSeparator }))
		u.startToolEdit(d.gtx(), p)
	})
	a.note("context menu, unknown field", func() { p.setCursor(0); u.toolStructAction(d.gtx(), p, toolActRemove) })
	a.open("context menu, remove", func() { a.cursor("Git"); u.toolStructAction(d.gtx(), p, toolActRemove) })
	var m dropMap
	u.toolbarDropZones(&m)
	a.add("drop on the context menu", m.zones[len(m.zones)-1].label)
	gone := a.gone()
	a.open("context menu, drop a missing file", func() {
		r, _ := u.toolRowsRect()
		k := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].label() == "Conv" })
		u.dropToolbarFile([]string{gone}, r.Min.Add(image.Pt(50, k*int(u.th.RowHeight)+2)))
		d.waitFor("the dialog", u.dlg.IsOpen)
	})
	doc := p.doc
	if at, err := doc.moveTo(a.rowOf("Conv"), toolRow{button: a.rowOf("Git").button, item: []int{0}}, true); err != nil {
		t.Fatal(at, err)
	}
	a.add("notice", noticeText(doc))
	st := &u.ctxMenuState
	hints := func(what string) { a.add("context menu, "+what, p.doc.hint(), p.doc.note(), p.doc.path()) }
	st.plain = false
	hints("comments")
	es := st.entries
	st.entries = nil
	hints("one error")
	st.readErr = fmt.Errorf("why")
	hints("unreadable")
	st.entries = es
	hints("kept")
	a.note("context menu, read only", func() { p.setRows(p.loadRows()); a.cursor("All"); u.toolStructAction(d.gtx(), p, toolActUp) })
	st.exists, st.readErr = false, nil
	hints("no file")
	st.exists = true
	return a.done()
}

// rowOf is the row labelled label.
func (a *pageAsker) rowOf(label string) toolRow { return a.cursor(label) }

func favPageTexts(t *testing.T, tag string) []asked {
	d, dirs := favPageDriver(t)
	u, p := d.u, &d.u.favPanel
	root := filepath.Dir(dirs["beta"])
	a := newPageAsker(t, d, p, tag, root, "ROOT")
	d.waitFor("gone red", func() bool { return slices.ContainsFunc(p.rows, func(r toolRow) bool { return r.err != nil }) })
	a.rows("favorites")
	a.menu("favorites, menu of a row", func() { a.cursor("alpha"); u.toolContextMenu(p, image.Pt(300, 300)) })
	a.menu("favorites, free menu", func() { u.toolFreeMenu(p, image.Pt(300, 300)) })
	a.cursor("gone")
	u.startToolEdit(d.gtx(), p)
	a.fields("fields of a favorite")
	u.cancelToolEdit(d.gtx(), p)
	p.cmdSug.show = func([]dwidget.Suggestion) {} // they come at any time
	a.typed("beta", toolFieldDir, "")
	a.typed("beta", toolFieldDir, "sub")
	a.typed("beta", toolFieldDir, dirs["alpha"])
	a.typed("beta", toolFieldIcon, "tabler:nope")
	a.typed("beta", toolFieldIcon, "x")
	a.cursor("beta")
	u.toolNewAction(d.gtx(), p, toolNewItem)
	u.leaveToolEdit(p)
	a.add("empty favorite", a.page()...)
	u.cancelToolEdit(d.gtx(), p)
	act := func(what, label string, n int) {
		a.note("favorites, "+what, func() { a.cursor(label); u.toolStructAction(d.gtx(), p, n) })
	}
	act("up", "alpha", toolActUp)
	act("down", "gamma", toolActDown)
	act("duplicate", "beta", toolActDuplicate)
	_, err := p.doc.moveTo(toolRow{}, toolRow{button: 1, item: []int{0}}, false)
	a.add("favorites, submenu", i18n.ErrText(err))

	u.settings.Tree.Groups = nil
	u.iconPanel.kind = iconForFavorite
	a.add("icon panel without a favorite", u.iconPanelStatus(-1))
	a.add("icon panel, folder icon", u.iconPanelStatus(0))
	u.favorites.Err = fmt.Errorf("why")
	u.iconPanel.target = dirs["alpha"]
	a.open("icon, read only", func() { u.setTargetIcon("tabler:star") })
	a.add("favorites, kept", p.doc.hint())
	items := u.favorites.Items
	u.favorites.Items = nil
	a.add("favorites, unreadable", p.doc.hint())
	u.favorites.Items = items
	a.note("favorites, read only", func() { a.cursor("beta"); u.toolStructAction(d.gtx(), p, toolActUp) })
	u.favorites.Err = nil
	return a.done()
}

// noticeText is the notice of the last change of doc.
func noticeText(doc menuDoc) string { return i18n.ErrText(doc.takeNotice()) }

// TestMenuPagesEnglish: the English texts are as before they could be
// translated.
func TestMenuPagesEnglish(t *testing.T) {
	checkGolden(t, "menupages-en.txt", menuPageTexts(t, i18n.English))
}

// TestMenuPagesGerman: the German texts, as they are to be read.
func TestMenuPagesGerman(t *testing.T) {
	checkGolden(t, "menupages-de.txt", menuPageTexts(t, "de"))
}

// TestMenuPagesTranslated: every text of the pages is translated, except
// commands and what comes from the files.
func TestMenuPagesTranslated(t *testing.T) {
	bars, err := json.Marshal(defaultToolbars())
	if err != nil {
		t.Fatal(err)
	}
	foreign := strings.NewReplacer("[", "", "]", "", `\\`, `\`).Replace(barsBad + ctxBad + string(bars))
	own := []string{"...", ">", "+", "()", "(, )", ",", "(+1)", "a.txt", "+L", "F2", "alpha", "beta", "gamma", "gone", `ROOT\alpha`, `ROOT\beta`, `ROOT\gamma`,
		`ROOT\gone`, `CONFIG\toolbars.json`, `CONFIG\contextmenu.json`, `*.jpg "re:a b",`, "CreateFolder", `json: unknown field "colour"`,
		`unknown command "Foo" at 1`, "json: cannot unmarshal number into Go struct field .name of type string", "tabler:star", `""`,
		"ContextMenu", "Cursor", "Backup", "Backup SAVE", "Backup RESTORE", "Settings PAGE=backup"}
	seen := 0
	for _, q := range menuPageTexts(t, i18n.PseudoTag) {
		for line := range strings.SplitSeq(untranslated(q.dlg.Text), "\n") {
			for s := range strings.SplitSeq(line, "|") {
				seen++
				s = strings.TrimSpace(strings.TrimLeft(s, "> ")) // of a submenu
				if s = strings.TrimSuffix(s, " (+1)"); !strings.Contains(foreign, s) && !slices.Contains(own, s) {
					t.Errorf("%s: %q is not translated", q.name, s)
				}
			}
		}
	}
	if seen < 1000 {
		t.Errorf("only %d texts", seen)
	}
}

// TestMenuPagesWriteEnglish: the same changes give the same files in each
// language, and what is made up for the table does not get into them.
func TestMenuPagesWriteEnglish(t *testing.T) {
	bars := func(tag string) string {
		d := toolPanelDriver(t, `{"version": 2, "toolbars": [{"buttons": [{"text": "One", "command": "Go UP"}, {"separator": true}]}, {"default": "view"}]}`)
		d.openToolPanel()
		u, p := d.u, &d.u.toolPanel
		a := newPageAsker(t, d, p, tag)
		a.cursor(i18n.Tf(toolbarNumber, 1))
		u.toolStructAction(d.gtx(), p, toolActDown)
		a.cursor("One")
		u.toolNewAction(d.gtx(), p, toolNewButton)
		a.put(toolFieldText, "Two")
		u.leaveToolEdit(p) // takes the text, needs a command
		a.put(toolFieldCommand, "Go BACK")
		if !u.leaveToolEdit(p) {
			t.Fatalf("%s: %v", tag, a.below())
		}
		a.cursor("One")
		u.toolNewAction(d.gtx(), p, toolNewSeparator)
		a.cursor("Two")
		u.toolStructAction(d.gtx(), p, toolActDuplicate)
		u.toolbarsSaver.wait()
		return a.file(u.toolbarsState.path)
	}
	entries := func(tag string) string {
		d := ctxPageDriver(t, `{"version": 1, "entries": [{"text": "All", "command": "Go UP"}, {"separator": true}]}`)
		u, p := d.u, &d.u.ctxPanel
		a := newPageAsker(t, d, p, tag)
		a.cursor("All")
		u.toolNewAction(d.gtx(), p, toolNewSubmenu)
		a.put(toolFieldText, "Sub")
		u.leaveToolEdit(p)
		a.put(toolFieldItemText, "In")
		u.leaveToolEdit(p)
		a.put(toolFieldItemCommand, "Go BACK")
		if !u.leaveToolEdit(p) {
			t.Fatalf("%s: %v", tag, a.below())
		}
		a.cursor("All")
		u.startToolEdit(d.gtx(), p)
		p.edit.field(toolFieldFolders).check.Checked = true
		p.edit.cur = slices.IndexFunc(p.edit.fields, func(f *toolField) bool { return f.name == toolFieldFolders })
		u.leaveToolEdit(p)
		u.startToolEdit(d.gtx(), p)
		a.put(toolFieldPatterns, "*.jpg")
		if !u.leaveToolEdit(p) {
			t.Fatalf("%s: %v", tag, a.below())
		}
		u.ctxMenuSaver.wait()
		return a.file(ctxMenuPath(t))
	}
	favs := func(tag string) string {
		d, dirs := favPageDriver(t)
		u, p := d.u, &d.u.favPanel
		a := newPageAsker(t, d, p, tag)
		a.cursor("beta")
		u.toolNewAction(d.gtx(), p, toolNewItem)
		a.put(toolFieldName, "Bin")
		u.leaveToolEdit(p)
		a.put(toolFieldDir, i18n.T(app.RecycleBinLabel))
		if !u.leaveToolEdit(p) {
			t.Fatalf("%s: %v", tag, a.below())
		}
		b, err := json.Marshal(u.favorites.Items)
		if err != nil {
			t.Fatal(err)
		}
		q, _ := json.Marshal(filepath.Dir(dirs["beta"]))
		return strings.ReplaceAll(string(b), strings.Trim(string(q), `"`), "ROOT")
	}
	for name, f := range map[string]func(string) string{"toolbars": bars, "context menu": entries, "favorites": favs} {
		en, de := f(i18n.English), f("de")
		if en != de {
			t.Errorf("%s: English\n%s\nGerman\n%s", name, en, de)
		}
		if name == "favorites" && !strings.Contains(en, app.RecycleBin) {
			t.Errorf("no recycle bin in %s", en)
		}
	}
}

func (a *pageAsker) file(path string) string {
	a.d.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		a.d.t.Fatal(err)
	}
	return string(b)
}

// TestMenuErrorsBothLanguages: the reasons are German on the page and
// English in the dialog and the log.
func TestMenuErrorsBothLanguages(t *testing.T) {
	useLanguage(t, "de")
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	if err := os.WriteFile(filepath.Join(dir, toolbarsFile), []byte(barsBad), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, errs := loadToolbars()
	if len(errs) == 0 {
		t.Fatal("no errors")
	}
	en := fmt.Sprint(errs)
	for _, w := range []string{"feld", "Eintrag", "Zeile", "unbekannt", "braucht", "leer", "Trennlinie"} {
		if strings.Contains(en, w) {
			t.Errorf("%q in the dialog:\n%s", w, en)
		}
	}
	for _, c := range []struct {
		err    error
		en, de string
	}{
		{&itemError{1, toolButton{Separator: true}, &fieldError{toolFieldText, i18n.Errorf("needs a text")}},
			"item 2 (separator): needs a text", "Eintrag 2 (Trennlinie): braucht einen Text"},
		{errDocOutside(toolbarsDoc{}), "Fix it in toolbars.json.", "Bitte in toolbars.json korrigieren."},
		{checkLines(cmdLines{"Go UP", "Foo"}), "line 2: unknown command \"Foo\" at 1", "Zeile 2: unknown command \"Foo\" at 1"},
	} {
		if c.err.Error() != c.en || i18n.ErrText(c.err) != c.de {
			t.Errorf("%q and %q, want %q and %q", c.err, i18n.ErrText(c.err), c.en, c.de)
		}
	}
	if errDocOutside(toolbarsDoc{}) != errToolOutside || errDocReadOnly(toolbarsDoc{}) != errToolReadOnly {
		t.Error("the notes of the file are not the same")
	}
}

// TestMenuPageSwitchLanguage: the cursor, the filter, what is collapsed, the
// note, a new entry and what is being typed stay when the language changes.
func TestMenuPageSwitchLanguage(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 2, "later": 1, "toolbars": [{"buttons": [{"text": "One", "command": "Go UP"}]}, {"name": "B", "buttons": [{"text": "Two", "command": "Go UP"}]}]}`)
	u, p := d.u, &d.u.toolPanel
	d.openToolPanel()
	a := newPageAsker(t, d, p, i18n.English)
	a.cursor("Toolbar 1")
	p.fold(foldCollapse)
	n := len(p.shown)
	p.note = errToolTop
	check := func(tag, label, title, note string) {
		t.Helper()
		d.speak(tag)
		r, _ := p.cursorRow()
		if r.label() != label || len(p.shown) != n || p.list.Columns[1].Title != title || u.toolCmds.list.Columns[0].Title != i18n.T("Command") ||
			u.iconPanel.path.Hint != i18n.T("Path to .ico, .exe, .dll…") || a.below()[0] != note {
			t.Errorf("%s: cursor on %q, %d of %d rows, titles %+v, status %q", tag, r.label(), len(p.shown), n, p.list.Columns, a.below()[0])
		}
	}
	check("de", "Toolbar 1", "Art", "Steht schon ganz oben.")
	check(i18n.PseudoTag, "[Töölbår 1····]", "[Kîñd··]", "[Ålréådý åt thé töp.········]")
	if !strings.HasPrefix(p.rows[0].label(), "[") {
		t.Errorf("the unknown field is %q", p.rows[0].label())
	}
	check(i18n.English, "Toolbar 1", "Kind", "Already at the top.")

	p.fold(foldExpand)
	a.cursor("One")
	u.toolNewAction(d.gtx(), p, toolNewButton)
	a.put(toolFieldText, "T")
	if u.leaveToolEdit(p) {
		t.Fatal("a button without a command")
	}
	d.speak("de")
	if f := p.edit.field(toolFieldText); !p.edit.on || f.text() != "T" {
		t.Errorf("the draft: editing %v, text %q", p.edit.on, f.text())
	}
	if f := p.edit.field(toolFieldCommand); i18n.ErrText(f.err) != "kein Befehl und kein Menü" || !slices.Contains(a.below(), "kein Befehl und kein Menü") {
		t.Errorf("the reason is %q, shown %q", i18n.ErrText(f.err), a.below())
	}
	u.cancelToolEdit(d.gtx(), p)

	p.filter.Set("two")
	p.refilter()
	a.cursor("Two")
	shown := len(p.shown)
	d.speak(i18n.English)
	if r, _ := p.cursorRow(); r.label() != "Two" || len(p.shown) != shown || shown == len(p.rows) || p.filter.Text() != "two" {
		t.Errorf("filtered: cursor on %q, %d of %d rows, before %d", r.label(), len(p.shown), len(p.rows), shown)
	}
	d.speak("de")

	// A page that is not shown.
	if s := u.ctxPanel.list.Columns[0].Title; s != "Name" {
		t.Errorf("title %q", s)
	}
	for _, x := range u.ctxPanel.list.Columns {
		if x.Title == "For" {
			t.Error("the other page is English")
		}
	}
}

// TestFavoriteSwitchLanguage: This PC being edited gets its name in the new
// language, a path typed over it stays.
func TestFavoriteSwitchLanguage(t *testing.T) {
	d, _ := favPageDriver(t)
	u, p := d.u, &d.u.favPanel
	u.favorites.Items = append(u.favorites.Items, app.Favorite{Name: "PC", Path: app.ThisPC})
	p.setRows(p.loadRows())
	a := newPageAsker(t, d, p, i18n.English)
	a.cursor("PC")
	u.startToolEdit(d.gtx(), p)
	f := p.edit.field(toolFieldDir)
	if f.text() != "This PC" {
		t.Fatalf("path %q", f.text())
	}
	d.speak("de")
	if f.text() != "Dieser PC" || f.orig != "Dieser PC" {
		t.Errorf("path %q, before %q", f.text(), f.orig)
	}
	a.put(toolFieldDir, `C:\x`)
	d.speak(i18n.English)
	if f.text() != `C:\x` || f.orig != "This PC" {
		t.Errorf("path %q, before %q", f.text(), f.orig)
	}
	u.cancelToolEdit(d.gtx(), p)
}

// TestMenuFilterBothLanguages: the filter of a page finds a row by what is
// shown and by the English text, and the search of the settings counts the
// same rows.
func TestMenuFilterBothLanguages(t *testing.T) {
	find := func(d *uiDriver, p *toolPanel, link int, q string) (rows []string) {
		p.filter.Set(q)
		p.refilter()
		for _, i := range p.shown {
			if toolRowMatches(p.rows[i], q) {
				rows = append(rows, fmt.Sprint(i, " ", p.rows[i].label()))
			}
		}
		if n := d.u.searchHits(q).links[link-setPageKeyboard]; n != len(rows) {
			t.Errorf("%q: the settings count %d, the page %d", q, n, len(rows))
		}
		return rows
	}
	d := toolPanelDriver(t, `{"version": 2, "later": 1, "toolbars": [{"default": "files"}, {"buttons": [{"text": "Copy", "command": "Go UP"}]}]}`)
	d.openToolPanel()
	d.speak("de")
	p := &d.u.toolPanel
	copies := func(rows []string) int {
		return len(slices.DeleteFunc(rows, func(s string) bool { return !strings.HasSuffix(s, " Copy") }))
	}
	if en, de := copies(find(d, p, setPageToolbars, "copy")), copies(find(d, p, setPageToolbars, "kopieren")); en < 2 || de != en-1 {
		t.Errorf("copy finds %d buttons, kopieren %d; the own one is not translated", en, de)
	}
	for _, q := range []string{"toolbar 2", "unbekanntes feld", "unknown field"} {
		if r := find(d, p, setPageToolbars, q); len(r) != 1 {
			t.Errorf("%s: %q", q, r)
		}
	}

	d, _ = favPageDriver(t)
	d.u.favorites.Items = append(d.u.favorites.Items, app.Favorite{Name: "x", Path: app.RecycleBin})
	p = &d.u.favPanel
	d.speak("de")
	p.setRows(p.loadRows())
	for _, q := range []string{"papierkorb", "recycle"} {
		if r := find(d, p, setPageFavorites, q); len(r) != 1 {
			t.Errorf("%s: %q", q, r)
		}
	}
}

// TestDropProgramGerman: a program dropped on the context menu runs with the
// files, on a toolbar it is opened, in German as well.
func TestDropProgramGerman(t *testing.T) {
	prog := filepath.Join(t.TempDir(), "tool.exe")
	if err := os.WriteFile(prog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	drop := func(d *uiDriver, label string) string {
		d.speak("de")
		d.frame()
		p := d.u.menuPage
		count := len(p.rows)
		d.u.dropToolbarFile([]string{prog}, imagePt(d.toolRowAt(label, 0.95)))
		d.waitFor("the entry", func() bool { return len(p.rows) > count })
		i := slices.IndexFunc(p.rows, func(r toolRow) bool { return r.def.Text == "tool" })
		if i < 0 {
			t.Fatalf("no entry: %+v", p.rows)
		}
		return p.rows[i].def.Command[0]
	}
	d := ctxPageDriver(t, `{"version": 1, "entries": [{"text": "All", "command": "Go UP"}]}`)
	if s := drop(d, "All"); !strings.HasPrefix(s, "Run ") {
		t.Errorf("context menu: %s", s)
	}
	d = toolPanelDriver(t, `{"version": 2, "toolbars": [{"name": "B", "buttons": [{"text": "All", "command": "Go UP"}]}]}`)
	d.openToolPanel()
	if s := drop(d, "All"); !strings.HasPrefix(s, "Open ") {
		t.Errorf("toolbar: %s", s)
	}
}

// TestMenuPagesFit: no label of the details and fields is cut off, nor a
// kind of row or a button of the icon panel at its default width.
func TestMenuPagesFit(t *testing.T) {
	d := toolPanelDriver(t, barsBad)
	d.openToolPanel()
	u, p := d.u, &d.u.toolPanel
	for _, tag := range []string{i18n.English, "de"} {
		d.speak(tag)
		th, gtx := u.th, d.gtx()
		for _, q := range []*toolPanel{p, &u.ctxPanel, &u.favPanel} {
			w := q.labelWidth(gtx, th)
			if tag == i18n.English && w != gtx.Dp(90) {
				t.Errorf("English labels take %d", w)
			}
			for _, r := range q.rows {
				for _, l := range toolDetails(r) {
					if n := th.TextWidth(gtx, l.label); n > w {
						t.Errorf("%s: %q takes %d of %d", tag, l.label, n, w)
					}
				}
			}
		}
		for i, m := range toolKindNames {
			if n, room := th.TextWidth(gtx, i18n.T(m)), int(toolColumns[toolColKind].Width); n > room {
				t.Errorf("%s: kind %d %q takes %d of %d", tag, i, i18n.T(m), n, room)
			}
		}
		u.openToolIconPanel()
		d.settleFocus()
		pad := gtx.Dp(th.Pad)
		room := (u.iconPanel.size.X-2*pad-gtx.Dp(8))/2 - 2*pad
		for _, s := range []string{i18n.C("icon", "Default"), i18n.T("Undo")} {
			if n := th.TextWidth(gtx, s); n > room {
				t.Errorf("%s: the button %q takes %d of %d", tag, s, n, room)
			}
		}
	}
}

// TestMenuTextsRest: the texts the recordings do not reach.
func TestMenuTextsRest(t *testing.T) {
	d := ctxPageDriver(t, `{"version": 1, "entries": [{"text": "Dir", "folders": true, "match": [], "command": "Go UP"}]}`)
	u, p := d.u, &d.u.ctxPanel
	d.speak("de")
	p.setCursor(0)
	u.startToolEdit(d.gtx(), p)
	for name, want := range map[string]string{
		toolFieldFolders:  "Leertaste schaltet um, Eingabe übernimmt, Esc bricht ab, Tab: nächstes Feld",
		toolFieldPatterns: "Muster gelten nur, wenn „Dateien“ eingeschaltet ist.",
	} {
		p.edit.cur = slices.IndexFunc(p.edit.fields, func(f *toolField) bool { return f.name == name })
		if s := p.toolEditStatus(); s != want {
			t.Errorf("%s: %q", name, s)
		}
	}
	u.cancelToolEdit(d.gtx(), p)

	up := cmdLines{"Go UP"}
	for _, c := range []struct {
		it   toolButton
		want string
	}{
		{toolButton{Text: "a", Command: up, Menu: []toolButton{{Text: "b", Command: up}}}, "Eintrag 1 (a): ein Befehl oder ein Menü, nicht beides"},
		{toolButton{Text: "a"}, "Eintrag 1 (a): kein Befehl und kein Menü"},
		{toolButton{Text: "a", Tip: "t", Menu: []toolButton{{Text: "b", Command: up}}}, "Eintrag 1 (a): ein Untermenü hat keinen Tooltip"},
		{toolButton{Text: "a", Command: cmdLines{"Go UP", ""}}, "Eintrag 1 (a): Zeile 2: leer"},
	} {
		if s := i18n.ErrText(checkToolButton(toolButton{Text: "M", Menu: []toolButton{c.it}})); s != c.want {
			t.Errorf("%q, want %q", s, c.want)
		}
	}

	u.iconSourceMenu()
	if !slices.ContainsFunc(u.menu.Menu(0).Items, func(m dwidget.MenuItem) bool { return strings.HasPrefix(m.Label, "Aus dem Lister: ") }) {
		t.Errorf("icon sources %+v", u.menu.Menu(0).Items)
	}
	u.menu.Close()
}
