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
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// presetsFile holds the view presets in the configuration directory.
const presetsFile = "presets.json"

var presetsMigrations = []config.Migration{
	func(map[string]any) error { return nil },
}

// maxPresetSort is the number of sort levels a preset can hold, as a tab.
const maxPresetSort = len(app.SortSpec{}.Then) + 1

// viewPreset is a named combination of view, columns, sort and grouping
// applied to a tab on request (Preset APPLY). Each part may be missing; the
// tab keeps it then. The names are those of the commands: Set VIEW, Set
// SORT, Set GROUP and Column. Location is the kind of location it is for (presetLocations);
// missing: folders. Fill is the column of Columns filling the list width,
// presetNoFill for none; missing: the tab keeps its fill column if the
// preset shows it. Group is groupNone for no grouping.
type viewPreset struct {
	Name     string         `json:"name"`
	Location string         `json:"location,omitempty"`
	View     string         `json:"view,omitempty"`
	Columns  []presetColumn `json:"columns,omitempty"`
	Fill     string         `json:"fill,omitempty"`
	Sort     []presetSort   `json:"sort,omitempty"`
	Group    string         `json:"group,omitempty"`
}

// presetNoFill is the Fill of a preset where no column fills the width.
const presetNoFill = "none"

// presetColumn is a column of a preset; no width is the default width.
type presetColumn struct {
	ID    string  `json:"id"`
	Width float32 `json:"width,omitempty"`
}

// presetSort is a sort level of a preset.
type presetSort struct {
	By   string `json:"by"`
	Desc bool   `json:"desc,omitempty"`
}

type viewPresets struct {
	Schema  string       `json:"$schema"`
	Version int          `json:"version"`
	Presets []viewPreset `json:"presets"`
}

// presetsRead is presets.json as read (readPresetsFile).
type presetsRead struct {
	ps     []viewPreset
	key    string // canonKey of the file as read
	exists bool
	err    error // the file exists but cannot be used
}

// presetLocations are the values of a preset's location, by kind of
// location (colKind); folders is also the value when it is missing.
var presetLocations = []struct {
	name, label string
	kind        int
}{
	{"folders", "folders", app.KindNone},
	{"recycleBin", "the recycle bin", app.KindBin},
	{"search", "search results", app.KindSearch},
	{"thisPC", "This PC", app.KindDrives},
}

// presetLocationNames are the values of location, in the order of
// presetLocations.
func presetLocationNames() []string {
	ns := make([]string, len(presetLocations))
	for i, l := range presetLocations {
		ns[i] = l.name
	}
	return ns
}

// presetKind returns the kind of location vp is for, and false if its
// location is unknown.
func presetKind(vp viewPreset) (int, bool) {
	if vp.Location == "" {
		return app.KindNone, true
	}
	for _, l := range presetLocations {
		if l.name == vp.Location {
			return l.kind, true
		}
	}
	return 0, false
}

// presetLocationOf is the location of a preset for kind; "" for folders.
func presetLocationOf(kind int) string {
	for _, l := range presetLocations[1:] {
		if l.kind == kind {
			return l.name
		}
	}
	return ""
}

// presetLocationLabel names the kind of location in messages.
func presetLocationLabel(kind int) string {
	for _, l := range presetLocations {
		if l.kind == kind {
			return l.label
		}
	}
	return ""
}

// presetFits reports whether vp can be applied at locations of kind.
func presetFits(vp viewPreset, kind int) bool {
	k, ok := presetKind(vp)
	return ok && k == kind
}

// viewNames are the values of Set VIEW, in the order of the menu.
var viewNames = []string{"details", "power", "list", "medium", "large", "xlarge", "huge"}

// viewName returns the value of Set VIEW for v.
func viewName(v app.ViewMode) string {
	for n, m := range viewArgs {
		if m == v {
			return n
		}
	}
	return "details"
}

// nextView returns the value of Set VIEW after v in viewNames, after the
// last one the first (Set VIEW=cycle).
func nextView(v app.ViewMode) string {
	return viewNames[(slices.Index(viewNames, viewName(v))+1)%len(viewNames)]
}

// Values of Set VIEW besides viewNames and settingCycle: one step in
// viewSteps. Only the command has them, not the presets.
const (
	viewLarger  = "larger"
	viewSmaller = "smaller"
)

// viewAfter returns the view Set VIEW=arg leads to from v.
func viewAfter(v app.ViewMode, arg string) app.ViewMode {
	switch arg {
	case settingCycle:
		return viewArgs[nextView(v)]
	case viewLarger:
		return zoomView(v, 1)
	case viewSmaller:
		return zoomView(v, -1)
	}
	return viewArgs[arg]
}

// loadPresets reads the view presets (readPresetsFile): the presets, or why
// the file cannot be used.
func loadPresets() ([]viewPreset, error) {
	r := readPresetsFile()
	return r.ps, r.err
}

// readPresetsFile reads the view presets, sorted by name. A missing file is
// no preset; an unknown field or a preset that cannot be used makes the
// whole file unusable, so that a typing error does not go unnoticed. It
// reads the disk: not on the UI goroutine (but at the start).
func readPresetsFile() presetsRead {
	var f map[string]json.RawMessage
	err := config.Load(presetsFile, &f, presetsMigrations)
	if errors.Is(err, fs.ErrNotExist) {
		return presetsRead{}
	}
	r := presetsRead{exists: true}
	if err != nil {
		r.err = err
		return r
	}
	for _, k := range slices.Sorted(maps.Keys(f)) {
		if k != "$schema" && k != "version" && k != "presets" {
			r.err = fmt.Errorf(`unknown field "%s"`, k)
			return r
		}
	}
	// Each preset decoded strictly: an unknown field (a typo) is an error.
	var raws []json.RawMessage
	if p := f["presets"]; p != nil {
		if err := json.Unmarshal(p, &raws); err != nil {
			r.err = fmt.Errorf(`"presets" is not a list: %w`, err)
			return r
		}
	}
	ps := make([]viewPreset, len(raws))
	for i, raw := range raws {
		if err := decodeStrict(raw, &ps[i]); err != nil {
			r.err = fmt.Errorf("preset %d: %w", i+1, err)
			return r
		}
	}
	if err := checkPresets(ps); err != nil {
		r.err = err
		return r
	}
	sortPresets(ps)
	if len(ps) > 0 {
		r.ps = ps
	}
	r.key = canonKey(f)
	return r
}

// reloadPresets applies presets.json as read after a change of the file: a
// missing file leaves no presets; one that cannot be read keeps them for
// applying, but saving, renaming and deleting are off (they would write
// over the file being edited), with a dialog once until it can be read
// again; else its presets apply. A file this window wrote (presetsOwn)
// changes nothing.
func (u *Window) reloadPresets(r presetsRead) {
	switch {
	case r.exists && r.err == nil && u.presetsErr == nil && u.presetsOwn.Read(r.key, u.presetsSaver.idle()):
		return
	case r.err != nil:
		dlog.Errorf("presets: %v", r.err)
		u.presetsErr = r.err
		u.showConfigError(presetsFile, configErrRead, i18n.T("Presets"), i18n.Tf("%s cannot be read:\n%v\nThe presets stay as they were; saving, renaming and deleting are off until the file can be read again.", presetsFile, r.err))
	default:
		u.presets, u.presetsErr, u.presetsOwn = r.ps, nil, nil
		u.closeConfigError(presetsFile)
	}
	u.invalidate()
}

// checkPresets reports the first preset that cannot be used.
func checkPresets(ps []viewPreset) error {
	for i, p := range ps {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			return fmt.Errorf("preset %d: the name is missing", i+1)
		}
		if j := presetIndex(ps[:i], name); j >= 0 {
			return fmt.Errorf(`preset "%s": the name is used twice`, name)
		}
		if err := checkPreset(p); err != nil {
			return fmt.Errorf(`preset "%s": %w`, name, err)
		}
	}
	return nil
}

// checkPreset reports why the parts of p cannot be used.
func checkPreset(p viewPreset) error {
	if p.View == "" && len(p.Columns) == 0 && len(p.Sort) == 0 && p.Group == "" {
		return errors.New("it has no view, columns, sort or group")
	}
	if p.View != "" && !slices.Contains(viewNames, p.View) {
		return fmt.Errorf(`unknown view "%s" (%s)`, p.View, joinOr(viewNames))
	}
	// The columns, sorts and groups of the kind of location the preset is for.
	kind, ok := presetKind(p)
	if !ok {
		return fmt.Errorf(`unknown location "%s" (%s)`, p.Location, joinOr(presetLocationNames()))
	}
	if groups := groupNamesIn(kind); p.Group != "" && !slices.Contains(groups, p.Group) {
		return fmt.Errorf(`unknown group "%s" for %s (%s)`, p.Group, presetLocationLabel(kind), joinOr(groups))
	}
	ids, sorts := columnIDsIn(kind), sortNamesIn(kind)
	for i, c := range p.Columns {
		switch {
		case !slices.Contains(ids, c.ID):
			return fmt.Errorf(`unknown column "%s" for %s (%s)`, c.ID, presetLocationLabel(kind), joinOr(ids))
		case slices.ContainsFunc(p.Columns[:i], func(o presetColumn) bool { return o.ID == c.ID }):
			return fmt.Errorf(`the column "%s" is given twice`, c.ID)
		case c.Width < 0:
			return fmt.Errorf(`the column "%s" has a negative width`, c.ID)
		}
	}
	// Name is always shown (columnsIn), also when the preset leaves it out.
	switch {
	case p.Fill == "":
	case len(p.Columns) == 0:
		return fmt.Errorf(`fill "%s" needs columns`, p.Fill)
	case p.Fill != presetNoFill && p.Fill != idName && !slices.ContainsFunc(p.Columns, func(c presetColumn) bool { return c.ID == p.Fill }):
		return fmt.Errorf(`fill "%s" is not a column of the preset (a column or "%s")`, p.Fill, presetNoFill)
	}
	if len(p.Sort) > maxPresetSort {
		return fmt.Errorf("%d sort levels, at most %d", len(p.Sort), maxPresetSort)
	}
	for i, s := range p.Sort {
		switch {
		case !slices.Contains(sorts, s.By):
			return fmt.Errorf(`unknown sort "%s" for %s (%s)`, s.By, presetLocationLabel(kind), joinOr(sorts))
		case slices.ContainsFunc(p.Sort[:i], func(o presetSort) bool { return o.By == s.By }):
			return fmt.Errorf(`the sort "%s" is given twice`, s.By)
		}
	}
	return nil
}

func sortPresets(ps []viewPreset) {
	slices.SortStableFunc(ps, func(a, b viewPreset) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}

// presetIndex returns the preset called name (ignoring case), or -1.
func presetIndex(ps []viewPreset, name string) int {
	return slices.IndexFunc(ps, func(p viewPreset) bool { return strings.EqualFold(strings.TrimSpace(p.Name), name) })
}

// setPresets keeps ps as the presets and saves them in the background; a
// failure is reported in a dialog then.
func (u *Window) setPresets(ps []viewPreset) {
	sortPresets(ps)
	u.presets = ps
	// A list also without presets: "null" is not one for the schema.
	doc := viewPresets{Schema: config.SchemaRef(presetsFile), Version: len(presetsMigrations), Presets: append([]viewPreset{}, ps...)}
	u.presetsOwn.Note(canonKey(doc))
	u.presetsSaver.save(doc)
}

// presetOf returns the view, the columns, the sort and the grouping of
// the tab of p as a preset called name, for the kind of location it shows.
func presetOf(name string, p paneParts) viewPreset {
	vp := viewPreset{Name: name, Location: presetLocationOf(colKind(p.l.Path)), View: viewName(p.l.View), Group: groupName(p.l.Sort.Group)}
	for _, c := range p.tv.list.Columns {
		vp.Columns = append(vp.Columns, presetColumn{ID: c.ID, Width: float32(c.Width)})
	}
	if vp.Fill = fillOf(p.tv.list.Columns); vp.Fill == "" {
		vp.Fill = presetNoFill
	}
	for _, lv := range p.l.Sort.Levels() {
		vp.Sort = append(vp.Sort, presetSort{By: sortNames[lv.Key], Desc: lv.Desc})
	}
	return vp
}

// presetParts returns vp with only the parts chosen: view, columns, sort,
// grouping.
func presetParts(vp viewPreset, view, cols, sort, group bool) viewPreset {
	if !view {
		vp.View = ""
	}
	if !cols {
		vp.Columns, vp.Fill = nil, ""
	}
	if !sort {
		vp.Sort = nil
	}
	if !group {
		vp.Group = ""
	}
	return vp
}

// applyPreset sets the parts vp has on the tab of p; the others stay. In
// the recycle bin, search results and This PC, columns, sort and grouping
// are those shared by all tabs there (syncBinColumns, Lister.VirtualSort).
func applyPreset(p paneParts, vp viewPreset) {
	kind, _ := presetKind(vp)
	if vp.View != "" {
		p.l.SetView(viewArgs[vp.View])
	}
	if len(vp.Columns) > 0 {
		ids := make([]string, len(vp.Columns))
		widths := make([]float32, len(vp.Columns))
		for i, c := range vp.Columns {
			ids[i], widths[i] = c.ID, c.Width
		}
		cs := columnsIn(kind, ids, widths)
		switch vp.Fill {
		case "":
			// The fill column stays the tab's, if the preset shows it.
			if fill := fillOf(p.tv.list.Columns); fill == "" || columnIndex(cs, fill) >= 0 {
				cs = fillColumn(cs, fill)
			}
		case presetNoFill:
			cs = fillColumn(cs, "")
		default:
			cs = fillColumn(cs, vp.Fill)
		}
		p.tv.list.Columns = cs
	}
	if len(vp.Sort) > 0 {
		ls := make([]app.SortLevel, len(vp.Sort))
		for i, s := range vp.Sort {
			ls[i] = app.SortLevel{Key: sortKey(s.By), Desc: s.Desc}
		}
		p.l.SetSortSpec(app.SortOf(ls))
	}
	if vp.Group != "" {
		p.l.SetGroup(groupOf(vp.Group))
	}
}

// presetsMenu adds the submenu of the view presets for the tab of x to b:
// save its view as a preset, the presets to apply, rename and delete.
// While presets.json cannot be read, only the presets kept to apply and why.
// It offers only the presets for the kind of location the tab shows.
func (u *Window) presetsMenu(b *menuBuilder, x cmdTarget) {
	kind := colKind(x.p.l.Path)
	ps := slices.DeleteFunc(slices.Clone(u.presets), func(vp viewPreset) bool { return !presetFits(vp, kind) })
	err := u.presetsErr
	b.sub(i18n.T("Presets"), uiicons.MenuPresets, func(sb *menuBuilder) {
		u.cmdItem(sb, widget.MenuItem{Label: i18n.T("Save as preset…"), Icon: uiicons.MenuSave}, x, "Preset SAVE")
		if err != nil {
			sb.sep()
			sb.add(widget.MenuItem{Label: i18n.T("Presets cannot be read"), Disabled: true}, func(layout.Context) {})
		}
		if len(ps) == 0 {
			return
		}
		sb.sep()
		for _, p := range ps {
			u.cmdItem(sb, widget.MenuItem{Label: p.Name}, x, "Preset APPLY="+command.Quote(p.Name))
		}
		if err != nil {
			return
		}
		sb.sep()
		sb.sub(i18n.T("Rename"), uiicons.MenuRename, func(rb *menuBuilder) {
			for _, p := range ps {
				u.cmdItem(rb, widget.MenuItem{Label: p.Name}, x, "Preset RENAME="+command.Quote(p.Name))
			}
		})
		sb.sub(i18n.T("Delete"), uiicons.MenuDelete, func(db *menuBuilder) {
			for _, p := range ps {
				u.cmdItem(db, widget.MenuItem{Label: p.Name}, x, "Preset DELETE="+command.Quote(p.Name))
			}
		})
	})
}

// savePresetDialog asks for a name and the parts and saves the view, the
// columns, the sort and the grouping of the tab of p as they are now as a preset.
func (u *Window) savePresetDialog(p paneParts) {
	vp := presetOf("", p)
	name := u.lastPreset
	u.askInit(widget.Dialog{
		Title:   i18n.T("Save as preset"),
		Text:    i18n.T("Name of the preset and the parts of this tab it keeps."),
		Buttons: []string{i18n.T("Save"), i18n.T("Cancel")},
		Cancel:  1,
		// The keys are the same in every language (docs/presets.md).
		Options: []widget.DialogOption{
			{Label: i18n.C("preset", "View"), Key: "V", Checked: true},
			{Label: i18n.C("preset", "Columns"), Key: "C", Checked: true},
			{Label: i18n.C("preset", "Sort"), Key: "S", Checked: true},
			{Label: i18n.C("preset", "Group"), Key: "G", Checked: true},
		},
		Validate: func(d *widget.Dialog, r widget.DialogResult) string {
			if !slices.Contains(r.Options, true) {
				return i18n.T("Choose at least one part.")
			}
			name := strings.TrimSpace(r.Text)
			if name == "" {
				return i18n.T("Enter a name.")
			}
			// A preset of this name: warn first; saving again with the
			// warning still shown (the text unchanged) replaces it.
			if i := presetIndex(u.presets, name); i >= 0 && d.Error() == "" {
				return i18n.Tf("A preset called \"%s\" exists already. Save again to replace it.", u.presets[i].Name)
			}
			return ""
		},
	}, 0, func(r widget.DialogResult) {
		vp.Name = strings.TrimSpace(r.Text)
		if r.Button != 0 || vp.Name == "" || len(r.Options) != 4 {
			return
		}
		vp = presetParts(vp, r.Options[0], r.Options[1], r.Options[2], r.Options[3])
		if u.presetsErr != nil {
			u.showError(i18n.T("Save as preset"), i18n.Tf("The presets cannot be read, so the preset is not saved:\n%v", u.presetsErr))
			return
		}
		ps := slices.Clone(u.presets)
		if i := presetIndex(ps, vp.Name); i >= 0 {
			ps[i] = vp
		} else {
			ps = append(ps, vp)
		}
		u.setPresets(ps)
		u.lastPreset = vp.Name
	}, func() { u.dlg.SetInput(name, utf8.RuneCountInString(name)) })
}

// presetMissing reports a preset that cannot be read or is gone.
func (u *Window) presetMissing(title, name string) {
	if u.presetsErr != nil {
		u.showError(title, i18n.Tf("The presets cannot be read:\n%v", u.presetsErr))
		return
	}
	u.showError(title, i18n.Tf("The preset \"%s\" does not exist anymore.", name))
}

// renamePresetDialog asks for a new name of the preset called name.
func (u *Window) renamePresetDialog(name string) {
	u.askInit(widget.Dialog{
		Title:   i18n.T("Rename preset"),
		Text:    i18n.Tf("New name of \"%s\":", name),
		Buttons: []string{i18n.T("Rename"), i18n.T("Cancel")},
		Cancel:  1,
		Validate: func(_ *widget.Dialog, r widget.DialogResult) string {
			to := strings.TrimSpace(r.Text)
			if to == "" {
				return i18n.T("Enter a name.")
			}
			if j := presetIndex(u.presets, to); j >= 0 && j != presetIndex(u.presets, name) {
				return i18n.Tf("A preset called \"%s\" exists already.", u.presets[j].Name)
			}
			return ""
		},
	}, 0, func(r widget.DialogResult) {
		to := strings.TrimSpace(r.Text)
		if r.Button != 0 || to == "" || to == name {
			return
		}
		i := -1
		if u.presetsErr == nil {
			i = presetIndex(u.presets, name)
		}
		if i < 0 {
			u.presetMissing(i18n.T("Rename preset"), name)
			return
		}
		ps := slices.Clone(u.presets)
		if j := presetIndex(ps, to); j >= 0 && j != i {
			u.showError(i18n.T("Rename preset"), i18n.Tf("A preset called \"%s\" exists already.", ps[j].Name))
			return
		}
		ps[i].Name = to
		u.setPresets(ps)
		if strings.EqualFold(u.lastPreset, name) {
			u.lastPreset = to
		}
	}, func() { u.dlg.SetInput(name, utf8.RuneCountInString(name)) })
}

// deletePresetAsk deletes the preset called name after asking.
func (u *Window) deletePresetAsk(name string) {
	u.ask(widget.Dialog{
		Title:   i18n.T("Delete preset"),
		Text:    i18n.Tf("Delete the preset \"%s\"?\nThis cannot be undone.", name),
		Buttons: []string{i18n.T("Delete"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(r widget.DialogResult) {
		if r.Button != 0 {
			return
		}
		i := -1
		if u.presetsErr == nil {
			i = presetIndex(u.presets, name)
		}
		if i < 0 {
			u.presetMissing(i18n.T("Delete preset"), name)
			return
		}
		u.setPresets(slices.Delete(slices.Clone(u.presets), i, i+1))
		if strings.EqualFold(u.lastPreset, name) {
			u.lastPreset = ""
		}
	})
}

// presetTarget returns what Preset a does and, for APPLY, RENAME and
// DELETE, the preset ("" name if there is none). It only reads the presets
// in memory: while presets.json cannot be read, those kept from before.
func presetTarget(c *cmdCtx, a command.Args) (what string, vp viewPreset, err error) {
	if what, err = one("Preset", a, "SAVE", "APPLY", "RENAME", "DELETE"); err != nil || what == "SAVE" {
		return what, vp, err
	}
	if i := presetIndex(c.u.presets, strings.TrimSpace(a.String(what))); i >= 0 {
		vp = c.u.presets[i]
	}
	return what, vp, nil
}

// presetEnabled: while the presets cannot be read, they can only be
// applied (saving would write over the file); an unknown preset cannot be
// applied, renamed or deleted, one for another kind of location not
// applied.
func presetEnabled(c *cmdCtx, a command.Args) error {
	what, vp, err := presetTarget(c, a)
	switch {
	case err != nil:
		return nil // Run reports it
	case c.u.presetsErr != nil && what != "APPLY", what != "SAVE" && vp.Name == "":
		return notHere("Preset " + what)
	case what == "APPLY" && !presetFits(vp, colKind(c.p.l.Path)):
		return fmt.Errorf("%s: %w", "Preset APPLY", errPresetElsewhere(vp))
	}
	return nil
}

// errPresetElsewhere is why vp cannot be applied at another kind of
// location than its own.
func errPresetElsewhere(vp viewPreset) error {
	var m i18n.Msg
	switch k, _ := presetKind(vp); k {
	case app.KindBin:
		m = "%w: the preset \"%s\" is for the recycle bin"
	case app.KindSearch:
		m = "%w: the preset \"%s\" is for search results"
	case app.KindDrives:
		m = "%w: the preset \"%s\" is for This PC"
	default:
		m = "%w: the preset \"%s\" is for folders"
	}
	return i18n.Errorf(m, command.ErrDisabled, vp.Name)
}

func runPreset(c *cmdCtx, a command.Args) error {
	what, vp, err := presetTarget(c, a)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(a.String(what))
	switch {
	case c.u.presetsErr != nil && what != "APPLY":
		c.u.presetMissing(i18n.T("Preset"), name)
		return nil
	case what != "SAVE" && vp.Name == "":
		c.u.showError(i18n.T("Preset"), i18n.Tf("The preset \"%s\" does not exist.", name))
		return nil
	}
	switch what {
	case "SAVE":
		c.u.savePresetDialog(c.p)
	case "APPLY":
		applyPreset(c.p, vp)
	case "RENAME":
		c.u.renamePresetDialog(vp.Name)
	case "DELETE":
		c.u.deletePresetAsk(vp.Name)
	}
	return nil
}

func registerPresetCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: "Preset",
		Args: append(flags("SAVE"),
			command.ArgSpec{Name: "APPLY", Kind: command.String, Suggest: suggestPreset},
			command.ArgSpec{Name: "RENAME", Kind: command.String, Suggest: suggestPreset},
			command.ArgSpec{Name: "DELETE", Kind: command.String, Suggest: suggestPreset}),
		CheckArgs: oneOf("Preset", "SAVE", "APPLY", "RENAME", "DELETE"),
		Run:       runPreset,
		Enabled:   presetEnabled,
	})
}
