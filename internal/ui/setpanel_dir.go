package ui

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// initSetDirCompletion lets the fields for a folder (settingDef.dir) of
// the panel "Settings" show the folders that start with their text, as
// the field Path of a toolbar button does.
func (u *Window) initSetDirCompletion() {
	p := &u.setPanel
	p.dirSug.show = func(paths []dwidget.Suggestion) {
		p.dirComp.Set(0, len(p.dirQuery.line), dirCompletions(p.dirQuery.line, paths))
	}
	p.dirSug.active = func() bool {
		if !p.show || p.dirField >= len(p.fields) || p.dirComp.Seq() != p.dirQuery.seq {
			return false
		}
		t, caret := editorCaret(p.fields[p.dirField].edit.Editor())
		return t == p.dirQuery.line && caret == p.dirQuery.caret
	}
}

// setDirKey gives event e of field f to its list of folders: with the
// list open ↓ ↑ select, Tab takes one (Enter a selected one) and Esc
// closes it; Ctrl+Space asks for it. It reports whether the list used e.
func (p *setPanel) setDirKey(e dwidget.FilterEvent, f *setField) bool {
	c, ed := &p.dirComp, f.edit.Editor()
	switch e.Kind {
	case dwidget.FilterPass:
		if e.Key.Name == key.NameSpace && e.Key.Modifiers.Contain(key.ModShortcut) {
			c.Ask()
			return true
		}
	case dwidget.FilterKey:
		if e.Key.Name == key.NameReturn || e.Key.Name == key.NameEnter {
			return c.TakeSelected(ed)
		}
		return c.Key(ed, e.Key)
	case dwidget.FilterLeave:
		return c.Open() && c.Key(ed, key.Event{Name: key.NameTab})
	case dwidget.FilterEscape:
		if c.Open() {
			c.Close()
			return true
		}
	}
	return false
}

// completeSetDir notes the text of the field for a folder of setting i
// after the field took its events and answers a query: the folders that
// start with the text (no relative paths). A field without the focus has
// no list; one that takes it asks once typed in.
func (u *Window) completeSetDir(gtx layout.Context, i int) {
	p := &u.setPanel
	f := &p.fields[i]
	c, ed := &p.dirComp, f.edit.Editor()
	switch {
	case !f.focused || f.off:
		if p.dirField == i {
			c.Reset(ed.Text())
		}
		return
	case p.dirField != i:
		p.dirField = i
		c.Reset(ed.Text())
		return
	}
	c.Changed(ed.Text(), true)
	t, caret, ok := c.Query(ed)
	if !ok {
		return
	}
	p.dirQuery = cmdQuery{line: t, caret: caret, seq: c.Seq(), dir: true}
	u.suggest(&p.dirSug, t, u.lister().Visibility())
	gtx.Execute(op.InvalidateCmd{})
}

// layoutSetDirs draws the folders of the field of setting i below it, at
// x, y; the field is w wide with its label.
func (u *Window) layoutSetDirs(gtx layout.Context, i, x, y, w int) {
	p, th := &u.setPanel, u.th
	if p.dirField != i || !p.fields[i].focused {
		return
	}
	labelW := th.TextWidth(gtx, p.fields[i].edit.Label) + 2*gtx.Dp(th.Pad) // as the field draws it
	p.dirComp.Layout(gtx, th, image.Pt(x+labelW, y), max(w-labelW, 0))
}
