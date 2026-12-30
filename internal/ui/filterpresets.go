package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// filterPresetsFile holds the named advanced filters in the configuration
// directory (Filter PRESET=).
const filterPresetsFile = "filters.json"

var filterPresetsMigrations = []config.Migration{
	func(map[string]any) error { return nil },
}

// filterPreset is a named advanced filter. Applying it copies its criteria
// to the tab; the tab does not refer to it.
type filterPreset struct {
	name string
	f    app.AdvFilter
}

// filterPresetsRead is filters.json as read (readFilterPresetsFile).
type filterPresetsRead struct {
	ps     []filterPreset
	exists bool
	err    error  // the file exists but cannot be used
	key    string // the file as canonical JSON (canonKey), if usable
}

// filterPresetsDoc is filters.json as DuxNav writes it.
type filterPresetsDoc struct {
	Schema  string             `json:"$schema"`
	Version int                `json:"version"`
	Filters []filterPresetJSON `json:"filters"`
}

// filterPresetJSON is a named filter as the file has it: the criteria by
// the argument names of Filter, as a tab has them in session.json.
type filterPresetJSON struct {
	Name   string            `json:"name"`
	Filter map[string]string `json:"filter"`
}

// readFilterPresetsFile reads filters.json; it reads the disk: not on the
// UI goroutine (only at the start and on the watching goroutine).
func readFilterPresetsFile() filterPresetsRead {
	var f map[string]json.RawMessage
	err := config.Load(filterPresetsFile, &f, filterPresetsMigrations)
	if errors.Is(err, fs.ErrNotExist) {
		return filterPresetsRead{}
	}
	r := filterPresetsRead{exists: true}
	if err != nil {
		r.err = err
		return r
	}
	for _, k := range slices.Sorted(maps.Keys(f)) {
		if k != "$schema" && k != "version" && k != "filters" {
			r.err = fmt.Errorf(`unknown field "%s"`, k)
			return r
		}
	}
	var raws []json.RawMessage
	if p := f["filters"]; p != nil {
		if err := json.Unmarshal(p, &raws); err != nil {
			r.err = fmt.Errorf(`"filters" is not a list: %w`, err)
			return r
		}
	}
	var ps []filterPreset
	for i, raw := range raws {
		p, err := decodeFilterPreset(raw, ps)
		if err != nil {
			where := fmt.Sprintf("filter %d", i+1)
			if p.name != "" {
				where = "filter " + quoteName(p.name)
			}
			r.err = fmt.Errorf("%s: %s", where, err) // as text: the reason stays English
			return r
		}
		ps = append(ps, p)
	}
	sortFilterPresets(ps)
	r.ps = ps
	r.key = canonKey(f)
	return r
}

func sortFilterPresets(ps []filterPreset) {
	slices.SortStableFunc(ps, func(a, b filterPreset) int {
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
}

// filterPresetsDocOf is the file of the named filters ps.
func filterPresetsDocOf(ps []filterPreset) filterPresetsDoc {
	// A list also without filters: "null" is not one for the schema.
	doc := filterPresetsDoc{Schema: config.SchemaRef(filterPresetsFile), Version: len(filterPresetsMigrations), Filters: []filterPresetJSON{}}
	for _, p := range ps {
		out := filterPresetJSON{Name: p.name, Filter: map[string]string{}}
		for _, t := range p.f.Terms() {
			out.Filter[t[0]] = t[1]
		}
		doc.Filters = append(doc.Filters, out)
	}
	return doc
}

// setFilterPresets keeps ps as the named filters and saves them in the
// background; a failure is reported in a dialog then.
func (u *Window) setFilterPresets(ps []filterPreset) {
	sortFilterPresets(ps)
	u.filterPresets = ps
	doc := filterPresetsDocOf(ps)
	u.filterPresetsOwn.Note(canonKey(doc))
	u.filterPresetsSaver.save(doc)
	u.invalidate()
}

// decodeFilterPreset is the named filter raw; before are those read before
// it. With an error the name is that of the filter if it has one.
func decodeFilterPreset(raw json.RawMessage, before []filterPreset) (p filterPreset, err error) {
	var pj filterPresetJSON
	err = decodeStrict(raw, &pj)
	p.name = strings.TrimSpace(pj.Name) // also if read before an error
	switch {
	case err != nil:
		return p, err
	case p.name == "":
		return p, errors.New("the name is missing")
	case filterPresetIndex(before, p.name) >= 0:
		return p, errors.New("the name is used twice")
	case len(pj.Filter) == 0:
		return p, errors.New("it has no criteria")
	}
	for _, k := range slices.Sorted(maps.Keys(pj.Filter)) {
		if !slices.Contains(app.FilterKeys[:], k) {
			return p, fmt.Errorf(`unknown criterion "%s" (one of %s)`, k, joinOr(app.FilterKeys[:]))
		}
		if strings.TrimSpace(pj.Filter[k]) == "" {
			return p, fmt.Errorf("%s: the value is empty", k)
		}
		if err := p.f.Set(k, pj.Filter[k]); err != nil {
			return p, err
		}
	}
	if p.f.Empty() { // SHOW=all alone
		return p, errors.New("it has no criteria")
	}
	return p, nil
}

// filterPresetIndex returns the named filter called name (ignoring case),
// or -1.
func filterPresetIndex(ps []filterPreset, name string) int {
	name = strings.TrimSpace(name)
	return slices.IndexFunc(ps, func(p filterPreset) bool { return strings.EqualFold(p.name, name) })
}

// filterPresetNamed returns the named filter called name (ignoring case);
// while the file cannot be read, one of those kept from before.
func (u *Window) filterPresetNamed(name string) (filterPreset, bool) {
	if i := filterPresetIndex(u.filterPresets, name); i >= 0 {
		return u.filterPresets[i], true
	}
	return filterPreset{}, false
}

// filterPresetOf returns the name of the named filter equal to f, "" if
// there is none (or f is empty).
func (u *Window) filterPresetOf(f app.AdvFilter) string {
	if f.Empty() {
		return ""
	}
	for _, p := range u.filterPresets {
		if p.f.Equal(f) {
			return p.name
		}
	}
	return ""
}

// filterPresetMissing reports Filter PRESET= with a name that is not there.
func (u *Window) filterPresetMissing(name string) {
	name = strings.TrimSpace(name)
	if err := u.filterPresetsErr; err != nil {
		u.showError(i18n.T("Filter"), i18n.Tf("The filter \"%s\" does not exist; %s cannot be read:\n%v", name, filterPresetsFile, err))
		return
	}
	u.showError(i18n.T("Filter"), i18n.Tf("The filter \"%s\" does not exist.", name))
}

// reloadFilterPresets applies filters.json as read after a change of the
// file: a missing file leaves none; one that cannot be read keeps them,
// but saving, renaming and deleting them are off (they would write over
// the file being edited), with a dialog once until it can be read again;
// else its filters apply. A file this window wrote (filterPresetsOwn)
// changes nothing. Tabs keep their filters either way (they are copies).
func (u *Window) reloadFilterPresets(r filterPresetsRead) {
	switch {
	case r.exists && r.err == nil && u.filterPresetsErr == nil && u.filterPresetsOwn.Read(r.key, u.filterPresetsSaver.idle()):
		return
	case r.err != nil:
		dlog.Errorf("filters: %v", r.err)
		u.filterPresetsErr = r.err
		u.showConfigError(filterPresetsFile, configErrRead, i18n.T("Filters"), i18n.Tf("%s cannot be read:\n%v\nThe named filters stay as they were; saving, renaming and deleting them are off until the file can be read again.", filterPresetsFile, r.err))
	default:
		u.filterPresets, u.filterPresetsErr, u.filterPresetsOwn = r.ps, nil, nil
		u.closeConfigError(filterPresetsFile)
	}
	u.invalidate()
}

// saveFilterPresetDialog asks for a name and saves f (the filter of a tab
// when asked) as a named filter.
func (u *Window) saveFilterPresetDialog(f app.AdvFilter) {
	name := u.lastFilterPreset
	u.askInit(dwidget.Dialog{
		Title:   i18n.T("Save as named filter"),
		Text:    i18n.T("Name of the named filter with the filter of the tab:"),
		Buttons: []string{i18n.T("Save"), i18n.T("Cancel")},
		Cancel:  1,
		Validate: func(d *dwidget.Dialog, r dwidget.DialogResult) string {
			name := strings.TrimSpace(r.Text)
			if name == "" {
				return i18n.T("Enter a name.")
			}
			// A filter of this name: warn first; saving again with the
			// warning still shown (the text unchanged) replaces it.
			if i := filterPresetIndex(u.filterPresets, name); i >= 0 && d.Error() == "" {
				return i18n.Tf("A named filter called \"%s\" exists already. Save again to replace it.", u.filterPresets[i].name)
			}
			return ""
		},
	}, 0, func(r dwidget.DialogResult) {
		p := filterPreset{name: strings.TrimSpace(r.Text), f: f}
		if r.Button != 0 || p.name == "" {
			return
		}
		if u.filterPresetsErr != nil {
			u.showError(i18n.T("Save as named filter"), i18n.Tf("The named filters cannot be read, so the filter is not saved:\n%v", u.filterPresetsErr))
			return
		}
		ps := slices.Clone(u.filterPresets)
		if i := filterPresetIndex(ps, p.name); i >= 0 {
			ps[i] = p
		} else {
			ps = append(ps, p)
		}
		u.setFilterPresets(ps)
		u.lastFilterPreset = p.name
	}, func() { u.dlg.SetInput(name, utf8.RuneCountInString(name)) })
}

// filterPresetGone reports a named filter that cannot be changed: the file
// cannot be read or the filter is gone.
func (u *Window) filterPresetGone(title, name string) {
	if u.filterPresetsErr != nil {
		u.showError(title, i18n.Tf("The named filters cannot be read:\n%v", u.filterPresetsErr))
		return
	}
	u.showError(title, i18n.Tf("The named filter \"%s\" does not exist anymore.", name))
}

// renameFilterPresetDialog asks for a new name of the named filter called
// name.
func (u *Window) renameFilterPresetDialog(name string) {
	u.askInit(dwidget.Dialog{
		Title:   i18n.T("Rename named filter"),
		Text:    i18n.Tf("New name of the named filter \"%s\":", name),
		Buttons: []string{i18n.T("Rename"), i18n.T("Cancel")},
		Cancel:  1,
		Validate: func(_ *dwidget.Dialog, r dwidget.DialogResult) string {
			to := strings.TrimSpace(r.Text)
			if to == "" {
				return i18n.T("Enter a name.")
			}
			if j := filterPresetIndex(u.filterPresets, to); j >= 0 && j != filterPresetIndex(u.filterPresets, name) {
				return i18n.Tf("A named filter called \"%s\" exists already.", u.filterPresets[j].name)
			}
			return ""
		},
	}, 0, func(r dwidget.DialogResult) {
		to := strings.TrimSpace(r.Text)
		if r.Button != 0 || to == "" || to == name {
			return
		}
		i := -1
		if u.filterPresetsErr == nil {
			i = filterPresetIndex(u.filterPresets, name)
		}
		if i < 0 {
			u.filterPresetGone(i18n.T("Rename named filter"), name)
			return
		}
		ps := slices.Clone(u.filterPresets)
		if j := filterPresetIndex(ps, to); j >= 0 && j != i {
			u.showError(i18n.T("Rename named filter"), i18n.Tf("A named filter called \"%s\" exists already.", ps[j].name))
			return
		}
		ps[i].name = to
		u.setFilterPresets(ps)
		if strings.EqualFold(u.lastFilterPreset, name) {
			u.lastFilterPreset = to
		}
	}, func() { u.dlg.SetInput(name, utf8.RuneCountInString(name)) })
}

// deleteFilterPresetAsk deletes the named filter called name after asking.
func (u *Window) deleteFilterPresetAsk(name string) {
	u.ask(dwidget.Dialog{
		Title:   i18n.T("Delete named filter"),
		Text:    i18n.Tf("Delete the named filter \"%s\"?\nThis cannot be undone.", name),
		Buttons: []string{i18n.T("Delete"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(r dwidget.DialogResult) {
		if r.Button != 0 {
			return
		}
		i := -1
		if u.filterPresetsErr == nil {
			i = filterPresetIndex(u.filterPresets, name)
		}
		if i < 0 {
			u.filterPresetGone(i18n.T("Delete named filter"), name)
			return
		}
		u.setFilterPresets(slices.Delete(slices.Clone(u.filterPresets), i, i+1))
		if strings.EqualFold(u.lastFilterPreset, name) {
			u.lastFilterPreset = ""
		}
	})
}

// filterPresetTarget returns what FilterPreset a does and, for RENAME and
// DELETE, the named filter (ok false if there is none).
func filterPresetTarget(c *cmdCtx, a command.Args) (what string, p filterPreset, ok bool, err error) {
	if what, err = one("FilterPreset", a, "SAVE", "RENAME", "DELETE"); err != nil || what == "SAVE" {
		return what, p, false, err
	}
	p, ok = c.u.filterPresetNamed(a.String(what))
	return what, p, ok, nil
}

// filterPresetEnabled: while the file cannot be read, nothing can be
// changed (it would write over the file); SAVE needs a filter of the tab;
// an unknown named filter cannot be renamed or deleted.
func filterPresetEnabled(c *cmdCtx, a command.Args) error {
	what, _, ok, err := filterPresetTarget(c, a)
	if err != nil {
		return nil // Run reports it
	}
	if c.u.filterPresetsErr != nil || what == "SAVE" && c.p.l.AdvFilter().Empty() || what != "SAVE" && !ok {
		return notHere("FilterPreset " + what)
	}
	return nil
}

func runFilterPreset(c *cmdCtx, a command.Args) error {
	what, p, ok, err := filterPresetTarget(c, a)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(a.String(what))
	switch {
	case c.u.filterPresetsErr != nil:
		c.u.filterPresetGone(i18n.T("Named filter"), name)
	case what == "SAVE":
		f := c.p.l.AdvFilter()
		if f.Empty() {
			c.u.showError(i18n.T("Save as named filter"), i18n.T("The tab has no filter."))
			return nil
		}
		c.u.saveFilterPresetDialog(f)
	case !ok:
		c.u.showError(i18n.T("Named filter"), i18n.Tf("The named filter \"%s\" does not exist.", name))
	case what == "RENAME":
		c.u.renameFilterPresetDialog(p.name)
	case what == "DELETE":
		c.u.deleteFilterPresetAsk(p.name)
	}
	return nil
}

func registerFilterPresetCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: "FilterPreset",
		Args: append(flags("SAVE"),
			command.ArgSpec{Name: "RENAME", Kind: command.String, Suggest: suggestFilter},
			command.ArgSpec{Name: "DELETE", Kind: command.String, Suggest: suggestFilter}),
		CheckArgs: oneOf("FilterPreset", "SAVE", "RENAME", "DELETE"),
		Run:       runFilterPreset,
		Enabled:   filterPresetEnabled,
	})
}

// filterPresetManageItems adds to b the submenus to rename and delete the
// named filters, if there are any and the file can be read.
func (u *Window) filterPresetManageItems(b *menuBuilder, x cmdTarget) {
	if u.filterPresetsErr != nil || len(u.filterPresets) == 0 {
		return
	}
	b.sub(i18n.T("Rename"), uiicons.MenuRename, func(rb *menuBuilder) {
		for _, p := range u.filterPresets {
			u.cmdItem(rb, dwidget.MenuItem{Label: p.name}, x, "FilterPreset RENAME="+command.Quote(p.name))
		}
	})
	b.sub(i18n.T("Delete"), uiicons.MenuDelete, func(db *menuBuilder) {
		for _, p := range u.filterPresets {
			u.cmdItem(db, dwidget.MenuItem{Label: p.name}, x, "FilterPreset DELETE="+command.Quote(p.name))
		}
	})
}

// filterPresetItems adds the named filters to b, each applying itself to
// the tab of x (checked if its filter is the one of the tab); with notes,
// also that there are none. While the file cannot be read, that comes
// first (the filters kept from before still apply).
func (u *Window) filterPresetItems(b *menuBuilder, x cmdTarget, notes bool) {
	none := func(layout.Context) {}
	if u.filterPresetsErr != nil {
		b.add(dwidget.MenuItem{Label: i18n.T("Filters cannot be read"), Disabled: true}, none)
	} else if len(u.filterPresets) == 0 && notes {
		b.add(dwidget.MenuItem{Label: i18n.T("No named filters"), Disabled: true}, none)
	}
	cur := x.p.l.AdvFilter()
	for _, p := range u.filterPresets {
		u.cmdItem(b, dwidget.MenuItem{Label: p.name, Checked: p.f.Equal(cur)}, x, "Filter PRESET="+command.Quote(p.name))
	}
}
