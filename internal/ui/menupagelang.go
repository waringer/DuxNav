package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// The language of the pages "Toolbars", "Context menu" and "Favorites".

// detailLabels are the labels of toolDetails that are no fields
// (toolFieldLabels).
var detailLabels = []i18n.Msg{"Hidden", "Position", "Row", "Align", "Offset", "Buttons", "As written", "For", "Error"}

// labelWidth is the width of the labels of the details and the fields of
// page p: that of the longest it can show, at least 90 dp.
func (p *toolPanel) labelWidth(gtx layout.Context, th *theme.Theme) int {
	w := gtx.Dp(unit.Dp(90))
	fit := func(m i18n.Msg) { w = max(w, th.TextWidth(gtx, i18n.T(m))+gtx.Dp(th.Pad)) }
	if _, ok := p.doc.(favDoc); ok {
		for _, m := range []i18n.Msg{toolFieldLabels[toolFieldName], toolFieldLabels[toolFieldDir], toolFieldLabels[toolFieldIcon], "Error"} {
			fit(m)
		}
		return w
	}
	for name, m := range toolFieldLabels {
		if _, item := toolFieldPath(name); item == nil || p.edit.field(name) != nil { // those of a new menu only with it
			fit(m)
		}
	}
	for _, m := range detailLabels {
		fit(m)
	}
	return w
}

// setTitles gives the table its titles in the language of the interface.
func (p *toolPanel) setTitles() {
	for i, c := range p.cols {
		p.list.Columns[i].Title = i18n.T(toolColTitles[c])
	}
}

// menuPageLanguage gives the menu pages, the command list and the icon panel
// their texts anew; the cursor, the filter, what is collapsed, the note and
// a row being edited stay.
func (u *Window) menuPageLanguage() {
	for _, p := range u.menuPanels() {
		p.setTitles()
		if !p.show {
			continue // its rows are read when it is shown
		}
		note := p.note
		p.setRows(p.loadRows())
		p.note = note
		p.renewFields()
	}
	u.toolCmds.list.Columns[0].Title = i18n.T("Command")
	u.iconPanel.setHint()
}

// renewFields shows the applied texts of the row being edited anew: places
// have a name in each language. What was typed since stays.
func (p *toolPanel) renewFields() {
	ed := &p.edit
	if !ed.on {
		return
	}
	for _, f := range ed.fields {
		v := p.doc.fieldValue(ed.row, f.name)
		if f.check != nil || f.multi() || v == f.orig || ed.fieldOff(f) {
			continue
		}
		if f.text() == f.orig {
			f.editor.SetText(v)
		}
		f.orig = v
	}
}
