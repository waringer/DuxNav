package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/i18n"
)

// fakeDoc is a menuDoc of a flat list of entries, all in top entry 0, for
// a panel other than the toolbars. An entry needs a text; an icon is a
// built-in one.
type fakeDoc struct {
	p        *toolPanel
	entries  []toolButton
	ro       bool
	saved    int // calls of changed
	drafted  *toolRow
	accepted int // calls of acceptDraft
}

var (
	errFakeText = toolNote{msg: "An entry needs a text."}
	errFakeIcon = toolNote{msg: "Not a built-in icon."}
)

// texts returns the texts of the entries.
func (d *fakeDoc) texts() []string {
	var ts []string
	for _, e := range d.entries {
		ts = append(ts, e.Text)
	}
	return ts
}

func (d *fakeDoc) fieldNames(toolRow) []string {
	return []string{toolFieldText, toolFieldIcon, toolFieldCommand}
}

func (d *fakeDoc) fieldValue(r toolRow, name string) string {
	e := d.entries[r.button]
	switch name {
	case toolFieldText:
		return e.Text
	case toolFieldIcon:
		return e.Icon
	}
	return strings.Join(e.Command, "\n")
}

func (d *fakeDoc) setField(r toolRow, name, text string) error {
	e := &d.entries[r.button]
	switch name {
	case toolFieldText:
		if strings.TrimSpace(text) == "" && d.drafted == nil {
			return errFakeText
		}
		e.Text = text
	case toolFieldIcon:
		if text != "" && !strings.HasPrefix(text, "tabler:") {
			return errFakeIcon
		}
		e.Icon = text
	default:
		e.Command = commandLines(text)
	}
	return nil
}

func (d *fakeDoc) draftErr() ([]int, error) {
	if d.drafted != nil && strings.TrimSpace(d.entries[d.drafted.button].Text) == "" {
		return nil, errFakeText
	}
	return nil, nil
}

func (d *fakeDoc) acceptDraft() {
	d.drafted = nil
	d.accepted++
}

func (d *fakeDoc) addAt(b toolButton, to toolRow, apply bool) (toolRow, error) {
	if to.bar != 0 || to.button < 0 || to.button > len(d.entries) {
		return to, errors.New("not here")
	}
	if apply {
		d.entries = slices.Insert(d.entries, to.button, b)
	}
	return toolRow{bar: 0, button: to.button}, nil
}

func (d *fakeDoc) takeNotice() error { return nil }

func (d *fakeDoc) title() i18n.Msg { return "Fake" }
func (d *fakeDoc) file() string    { return "fake.json" }
func (d *fakeDoc) locked() error {
	if d.ro {
		return errDocReadOnly(d)
	}
	return nil
}
func (d *fakeDoc) columns() []int {
	return []int{toolColName, toolColKind, toolColCommand, toolColIcon}
}
func (d *fakeDoc) hint() string { return "" }
func (d *fakeDoc) note() string { return "" }
func (d *fakeDoc) path() string { return "fake.json" }

func (d *fakeDoc) rows() []toolRow {
	var rows []toolRow
	for i, e := range d.entries {
		rows = append(rows, toolRow{parent: -1, kind: toolKindItem, def: e, bar: 0, button: i})
	}
	return rows
}

func (d *fakeDoc) removeAt(r toolRow, apply bool) error {
	if apply {
		d.entries = slices.Delete(d.entries, r.button, r.button+1)
	}
	return nil
}

func (d *fakeDoc) move(r toolRow, down, apply bool) (toolRow, error) {
	k := r.button - 1
	if down {
		k = r.button + 1
	}
	if k < 0 || k >= len(d.entries) {
		return r, errToolTop
	}
	if apply {
		d.entries[r.button], d.entries[k] = d.entries[k], d.entries[r.button]
	}
	return toolRow{bar: 0, button: k}, nil
}

func (d *fakeDoc) moveTo(from, to toolRow, apply bool) (toolRow, error) {
	return from, errors.New("not here")
}
func (d *fakeDoc) children(toolRow) int { return 0 }
func (d *fakeDoc) tops() int            { return 1 }
func (d *fakeDoc) topOK(bar int) bool   { return bar == 0 }

func (d *fakeDoc) newKinds() []int { return []int{toolNewButton, toolNewSeparator} }

// newPlace puts a new entry after the cursor row, at the top without one.
func (d *fakeDoc) newPlace(cur toolRow, ok bool, kind int) (toolRow, error) {
	if !ok {
		return toolRow{bar: 0}, nil
	}
	return toolRow{bar: 0, button: cur.button + 1}, nil
}
func (d *fakeDoc) endPlace(int) (toolRow, error) { return toolRow{bar: 0, button: len(d.entries)}, nil }
func (d *fakeDoc) insertAt(at toolRow, kind int) {
	d.entries = slices.Insert(d.entries, at.button, toolButton{})
}
func (d *fakeDoc) draft() *toolRow      { return d.drafted }
func (d *fakeDoc) setDraft(r *toolRow)  { d.drafted = r }
func (d *fakeDoc) rowMenu(*menuBuilder) {}

func (d *fakeDoc) newMenu(*menuBuilder, bool) {}

func (d *fakeDoc) freeMenu(*menuBuilder) {}

func (d *fakeDoc) dropDraft() {
	if d.drafted != nil {
		d.entries = slices.Delete(d.entries, d.drafted.button, d.drafted.button+1)
		d.drafted = nil
	}
}

func (d *fakeDoc) changed() {
	d.saved++
	d.p.setRows(d.p.loadRows())
}

// fakePanel returns a shown panel of a fakeDoc with entries, besides the
// toolbars of u; entry X has icon tabler:x.
func fakePanel(u *Window, entries ...string) (*toolPanel, *fakeDoc) {
	p := &toolPanel{}
	doc := &fakeDoc{p: p}
	p.init(doc)
	for _, e := range entries {
		doc.entries = append(doc.entries, toolButton{Text: e, Icon: "tabler:" + strings.ToLower(e)})
	}
	u.initToolCompletion(p)
	p.show = true
	p.rows = p.loadRows()
	p.refilter()
	return p, doc
}

func shownLabels(p *toolPanel) []string {
	var ls []string
	for _, k := range p.shown {
		ls = append(ls, p.rows[k].label())
	}
	return ls
}

// TestMenuPanelFakeDoc: the struct actions of a panel act on its own
// document and show its rows, not on the toolbars.
func TestMenuPanelFakeDoc(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	d.openToolPanel()
	u := d.u
	bars := u.toolbarsState.defs()
	toolRows := shownLabels(&u.toolPanel)
	gtx := layout.Context{Ops: new(op.Ops)}
	p, doc := fakePanel(u, "Alpha", "Beta", "Gamma")

	p.setCursor(1)
	u.toolStructAction(gtx, p, toolActRemove)
	if want := []string{"Alpha", "Gamma"}; !slices.Equal(doc.texts(), want) || !slices.Equal(shownLabels(p), want) || doc.saved != 1 {
		t.Fatalf("after REMOVE: entries %q, shown %q, saved %d", doc.texts(), shownLabels(p), doc.saved)
	}
	p.setCursor(1)
	u.toolStructAction(gtx, p, toolActUp)
	if r, _ := p.cursorRow(); !slices.Equal(doc.texts(), []string{"Gamma", "Alpha"}) || r.label() != "Gamma" || doc.saved != 2 {
		t.Fatalf("after UP: entries %q, cursor %q, saved %d", doc.texts(), r.label(), doc.saved)
	}
	u.toolStructAction(gtx, p, toolActDown)
	if r, _ := p.cursorRow(); !slices.Equal(doc.texts(), []string{"Alpha", "Gamma"}) || r.label() != "Gamma" {
		t.Fatalf("after DOWN: entries %q, cursor %q", doc.texts(), r.label())
	}
	p.filter.Set("gam")
	p.refilter()
	if got := shownLabels(p); !slices.Equal(got, []string{"Gamma"}) {
		t.Fatalf("filtered: %q", got)
	}
	same := func(a, b toolbarDef) bool { return a.Name == b.Name && len(a.Buttons) == len(b.Buttons) }
	if !slices.EqualFunc(bars, u.toolbarsState.defs(), same) || !slices.Equal(toolRows, shownLabels(&u.toolPanel)) {
		t.Fatalf("the toolbars changed: %q", shownLabels(&u.toolPanel))
	}
}

// TestMenuPanelFakeDocReadOnly: a document that cannot be read takes no
// change; the note names its file.
func TestMenuPanelFakeDocReadOnly(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	gtx := layout.Context{Ops: new(op.Ops)}
	p, doc := fakePanel(u, "Alpha", "Beta")
	doc.ro = true
	u.toolStructAction(gtx, p, toolActRemove)
	const want = "fake.json cannot be read; editing is off."
	if errStr(p.note) != want || len(doc.entries) != 2 || doc.saved != 0 {
		t.Fatalf("note %q, entries %q, saved %d", errStr(p.note), doc.texts(), doc.saved)
	}
	if err := u.toolNewEnabled(p, toolNewItem); err == nil || err.Error() != want {
		t.Fatalf("NEW: %v", err)
	}
}

// fakeSetup opens the panel "Toolbars" and returns a panel of a fakeDoc
// with entries besides it, and the toolbars as saved for comparing.
func fakeSetup(t *testing.T, entries ...string) (*Window, *toolPanel, *fakeDoc, string) {
	d := toolPanelDriver(t, panelToolbars)
	d.openToolPanel()
	u := d.u
	p, doc := fakePanel(u, entries...)
	return u, p, doc, canonKey(u.toolbarsState.doc())
}

// TestMenuPanelFakeFields: the fields of a panel edit its own document: a
// text it refuses stays in the field with the reason, one it takes is
// applied and shown; the toolbars stay as they are.
func TestMenuPanelFakeFields(t *testing.T) {
	u, p, doc, bars := fakeSetup(t, "Alpha", "Beta")
	gtx := layout.Context{Ops: new(op.Ops)}
	p.setCursor(1)
	u.startToolEdit(gtx, p)
	ed := &p.edit
	if !ed.on || len(ed.fields) != 3 || ed.fields[0].editor.Text() != "Beta" || ed.fields[1].editor.Text() != "tabler:beta" {
		t.Fatalf("start: on %v, %d fields", ed.on, len(ed.fields))
	}
	f := ed.fields[0]
	f.editor.SetText("")
	if u.leaveToolEdit(p) || errStr(f.err) != errFakeText.Error() || doc.entries[1].Text != "Beta" || doc.saved != 0 {
		t.Fatalf("empty text: err %q, entry %q, saved %d", errStr(f.err), doc.entries[1].Text, doc.saved)
	}
	f.editor.SetText("Bravo")
	if !u.leaveToolEdit(p) || p.edit.on || doc.entries[1].Text != "Bravo" || doc.saved != 1 {
		t.Fatalf("Bravo: editing %v, entry %q, saved %d", p.edit.on, doc.entries[1].Text, doc.saved)
	}
	if got := shownLabels(p); !slices.Equal(got, []string{"Alpha", "Bravo"}) {
		t.Fatalf("shown %q", got)
	}
	if canonKey(u.toolbarsState.doc()) != bars {
		t.Fatal("the toolbars changed")
	}
}

// TestMenuPanelFakeIcon: the icon panel targets the entry edited in the
// menu page shown; it reads and sets the icon through its document.
func TestMenuPanelFakeIcon(t *testing.T) {
	u, p, doc, bars := fakeSetup(t, "Alpha", "Beta")
	gtx := layout.Context{Ops: new(op.Ops)}
	p.show = false
	u.showMenuPage(p)
	p.setCursor(1)
	u.startToolEdit(gtx, p)
	u.openToolIconPanel()
	ip := &u.iconPanel
	if name, ok := u.iconTargetName(); !ok || name != "Beta" || ip.undo != "tabler:beta" || u.currentIcon() != "tabler:beta" {
		t.Fatalf("target %q %v, undo %q, current %q", name, ok, ip.undo, u.currentIcon())
	}
	u.setTargetIcon("tabler:star")
	if f := p.edit.fields[1]; doc.entries[1].Icon != "tabler:star" || f.editor.Text() != "tabler:star" || doc.saved != 1 {
		t.Fatalf("set: entry %q, field %q, saved %d", doc.entries[1].Icon, f.editor.Text(), doc.saved)
	}
	if canonKey(u.toolbarsState.doc()) != bars {
		t.Fatal("the toolbars changed")
	}
}

// TestMenuPanelFakeCmdAdd: a line of the command list goes into the
// document of the menu page shown, below the cursor row.
func TestMenuPanelFakeCmdAdd(t *testing.T) {
	u, p, doc, bars := fakeSetup(t, "Alpha", "Beta")
	p.show = false
	u.showMenuPage(p)
	p.setCursor(0)
	u.openToolCmds()
	c := &u.toolCmds
	c.setCursor(slices.Index(cmdShown(u), "Clipboard COPY"))
	u.addToolCmd()
	if got := doc.texts(); !slices.Equal(got, []string{"Alpha", "Clipboard COPY", "Beta"}) || doc.saved != 1 || errStr(c.note) != "" {
		t.Fatalf("entries %q, saved %d, note %q", got, doc.saved, errStr(c.note))
	}
	if r, _ := p.cursorRow(); r.label() != "Clipboard COPY" {
		t.Fatalf("cursor on %q", r.label())
	}
	if canonKey(u.toolbarsState.doc()) != bars {
		t.Fatal("the toolbars changed")
	}
}

// TestMenuPanelFakeDraft: a new entry is a draft of the document; while
// the document refuses it the field stays with the reason, then it is
// accepted.
func TestMenuPanelFakeDraft(t *testing.T) {
	u, p, doc, _ := fakeSetup(t, "Alpha")
	gtx := layout.Context{Ops: new(op.Ops)}
	u.toolNewAction(gtx, p, toolNewItem)
	if doc.drafted == nil || !p.edit.on || len(doc.entries) != 2 {
		t.Fatalf("NEW: draft %v, editing %v, entries %q", doc.drafted, p.edit.on, doc.texts())
	}
	f := p.edit.fields[0]
	if u.leaveToolEdit(p) || errStr(f.err) != errFakeText.Error() || doc.accepted != 0 {
		t.Fatalf("empty: err %q, accepted %d", errStr(f.err), doc.accepted)
	}
	f.editor.SetText("New")
	if !u.leaveToolEdit(p) || doc.accepted != 1 || doc.drafted != nil || p.edit.on {
		t.Fatalf("New: accepted %d, draft %v, editing %v", doc.accepted, doc.drafted, p.edit.on)
	}
	if got := shownLabels(p); !slices.Equal(got, []string{"Alpha", "New"}) {
		t.Fatalf("shown %q", got)
	}
}
