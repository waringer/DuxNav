package ui

import (
	"errors"
	"image"
	"strings"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// registerFilterCommand registers Filter: the advanced filter of the tab
// (app.AdvFilter), which stays when the tab goes to another folder.
func registerFilterCommand(r *command.Registry[*cmdCtx]) {
	args := flags("ADD", "CLEAR", "PANEL", "CLOSE")
	args = append(args, command.ArgSpec{Name: "PRESET", Kind: command.String, Suggest: suggestFilter})
	for _, k := range app.FilterKeys {
		args = append(args, command.ArgSpec{Name: k, Kind: command.String, Suggest: filterSuggest(k)})
	}
	r.Register(command.Spec[*cmdCtx]{
		Name:    "Filter",
		Args:    args,
		Checked: filterChecked,
		CheckArgs: func(a command.Args) error {
			// not the name of PRESET: filters.json may change
			_, err := filterArgs(app.AdvFilter{}, app.AdvFilter{}, a, true)
			return err
		},
		Run: func(c *cmdCtx, a command.Args) error {
			var preset app.AdvFilter
			// name is that of the named filter, as the file has it.
			var name string
			if a.Has("PRESET") && !a.Has("CLEAR") && !a.Has("PANEL") { // else an error below
				p, ok := c.u.filterPresetNamed(a.String("PRESET"))
				if !ok {
					c.u.filterPresetMissing(a.String("PRESET"))
					return nil
				}
				preset, name = p.f, p.name
			}
			f, err := filterArgs(c.p.l.AdvFilter(), preset, a, false)
			if err != nil {
				return err
			}
			if name != "" {
				c.u.lastFilterPreset = name // offered when saving
			}
			if a.Has("PANEL") {
				if a.Has("CLOSE") {
					c.u.closeAdvPanel(c.p)
				} else {
					c.u.openAdvPanel(c.p)
				}
				return nil
			}
			if a.Has("CLEAR") {
				c.p.l.SetFilter("") // the quick filter too; its field closes
			}
			c.p.l.SetAdvFilter(f)
			return nil
		},
	})
}

// filterArgs returns the filter that Filter with arguments a makes of cur:
// CLEAR none, ADD cur with the criteria given, else only those given; PANEL
// [CLOSE] (the panel "Filter") cur and takes nothing else. With PRESET the
// criteria of the named filter preset come first, as if given, then those
// given. An empty value removes its criterion. With check (CheckArgs),
// values with placeholders (unexpanded when a line of keymap.json is
// checked) are not parsed.
func filterArgs(cur, preset app.AdvFilter, a command.Args, check bool) (app.AdvFilter, error) {
	given := a.Has("PRESET")
	for _, k := range app.FilterKeys {
		given = given || a.Has(k)
	}
	switch {
	case a.Has("PANEL"):
		if given || a.Has("ADD") || a.Has("CLEAR") {
			return cur, errors.New("Filter: PANEL takes no criteria, PRESET, ADD or CLEAR")
		}
		return cur, nil
	case a.Has("CLOSE"):
		return cur, errors.New("Filter: CLOSE needs PANEL")
	case a.Has("CLEAR"):
		if given || a.Has("ADD") {
			return cur, errors.New("Filter: CLEAR takes no criteria or PRESET")
		}
		return app.AdvFilter{}, nil
	case !given:
		return cur, errors.New("Filter needs PANEL, CLEAR, PRESET or one of " + joinOr(app.FilterKeys[:]))
	case a.Has("PRESET") && strings.TrimSpace(a.String("PRESET")) == "":
		return cur, errors.New("Filter: PRESET needs the name of a filter")
	}
	f := app.AdvFilter{}
	if a.Has("ADD") {
		f = cur
	}
	for _, t := range preset.Terms() {
		if err := f.Set(t[0], t[1]); err != nil { // valid: read from filters.json
			return cur, errors.New("Filter " + err.Error())
		}
	}
	for _, k := range app.FilterKeys {
		if !a.Has(k) {
			continue
		}
		v := a.String(k)
		if check && strings.Contains(v, "{") {
			continue // a placeholder, see above
		}
		if err := f.Set(k, v); err != nil {
			return cur, errors.New("Filter " + err.Error())
		}
	}
	return f, nil
}

// filterMenus opens the filter menu of a pane whose button in the status
// bar was clicked in the last frame, now that the pane origins are known,
// and the menu of the button "Filters ▾" of its panel "Filter".
func (u *Window) filterMenus() {
	for i := range u.panes {
		pv := &u.panes[i]
		if p := u.pane(i); p.tv.adv.presetsOpen {
			a := &p.tv.adv
			a.presetsOpen = false
			if a.open && u.ws.Visible(i) && !a.presetsRect.Empty() {
				pos := a.presetsRect.Add(u.paneOrigin[i].Add(image.Pt(0, pv.advTop))).Min
				x := cmdTarget{p: p}
				b := menuBuilder{up: true}
				u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Save as named filter…"), Icon: uiicons.MenuSave}, x, "FilterPreset SAVE")
				b.sep()
				u.filterPresetItems(&b, x, true)
				b.sep()
				u.filterPresetManageItems(&b, x)
				b.trimSep()
				u.openFrom(&a.presets, func() {
					if u.openMenu(&b, pos) != nil {
						a.refocus = true
					}
				})
			}
		}
		if !pv.filterOpen {
			continue
		}
		pv.filterOpen = false
		if !u.ws.Visible(i) || pv.filterRect.Empty() {
			continue
		}
		gen := u.menuGen
		u.filterMenu(u.pane(i), pv.filterRect.Add(u.paneOrigin[i]).Min)
		if u.menuGen != gen {
			pv.filterGen = u.menuGen
			u.invalidate() // drawn pressed from the next frame on
		}
	}
}

// filterMenu opens the menu of the advanced filter of p at pos (window
// coordinates, the top left of its button in the status bar): the panel,
// the named filters and saving the filter as one, one item per criterion
// that removes it, then "Clear filter".
func (u *Window) filterMenu(p paneParts, pos image.Point) {
	x := cmdTarget{p: p}
	b := menuBuilder{up: true}
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Edit filter…"), Icon: uiicons.MenuFilter}, x, "Filter PANEL")
	b.sep()
	u.filterPresetItems(&b, x, false)
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Save filter as…"), Icon: uiicons.MenuSave}, x, "FilterPreset SAVE")
	b.sep()
	for _, t := range p.l.AdvFilter().Terms() {
		label := i18n.Tf("Remove %s", t[0]+"="+truncText(t[1], maxStatusFilter))
		u.cmdItem(&b, widget.MenuItem{Label: label, Icon: uiicons.MenuRemove}, x, "Filter "+t[0]+"= ADD")
	}
	b.sep()
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Clear filter"), Icon: uiicons.MenuFilterClear}, x, "Filter CLEAR")
	u.openMenu(&b, pos)
}

// filterStatus is the button of the advanced filter f in the status bar:
// the name of the named filter equal to f, else its criteria.
func (u *Window) filterStatus(f app.AdvFilter) string {
	return i18n.Tf("Filter: %s ▾", truncText(u.filterLabel(f), maxStatusFilter))
}

// filterLabel names the advanced filter f: the name of the named filter
// equal to f, else its criteria.
func (u *Window) filterLabel(f app.AdvFilter) string {
	if name := u.filterPresetOf(f); name != "" {
		return name
	}
	return filterText(f)
}

// maxStatusFilter is the number of characters of the advanced filter the
// status bar shows.
const maxStatusFilter = 48

// truncText shortens s to n characters, the last one "…".
func truncText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// filterText is the advanced filter f as arguments of Filter, e.g.
// `SIZE=1MB.. EXT=jpg,png`.
func filterText(f app.AdvFilter) string {
	var b strings.Builder
	for i, t := range f.Terms() {
		if i > 0 {
			b.WriteByte(' ')
		}
		v := t[1]
		if strings.ContainsAny(v, " \t\"{") {
			v = command.Quote(v) // else as typed, e.g. SIZE=1MB..
		}
		b.WriteString(t[0] + "=" + v)
	}
	return b.String()
}
