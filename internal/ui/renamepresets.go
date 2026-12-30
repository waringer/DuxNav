package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// renamePresetsFile holds the presets of the rename panel in the
// configuration directory.
const renamePresetsFile = "rename-presets.json"

var renamePresetsMigrations = []config.Migration{
	func(map[string]any) error { return nil },
}

// renamePreset is a named pipeline of the rename panel, applied by Rename
// PRESET= or loaded into the panel.
type renamePreset struct {
	name  string
	steps []renameStep
}

// renamePresetsRead is rename-presets.json as read
// (readRenamePresetsFile).
type renamePresetsRead struct {
	ps     []renamePreset
	exists bool
	err    error  // the file exists but cannot be used
	key    string // the file as canonical JSON (canonKey), if usable
}

// renamePresetsDoc is rename-presets.json as DuxNav writes it.
type renamePresetsDoc struct {
	Schema  string                `json:"$schema"`
	Version int                   `json:"version"`
	Presets []renamePresetOutJSON `json:"presets"`
}

// renamePresetOutJSON is a preset as DuxNav writes it, each step with
// every field of its kind (presetStepOf).
type renamePresetOutJSON struct {
	Name  string       `json:"name"`
	Steps []presetStep `json:"steps"`
}

// renamePresetJSON is a preset as the file has it; each step is an object
// with "type" and the fields of its kind (see the presetStep types).
type renamePresetJSON struct {
	Name  string            `json:"name"`
	Steps []json.RawMessage `json:"steps"`
}

// stepTypes are the values of "type" of a step, by kind.
var stepTypes = [...]string{
	stepPattern: "pattern",
	stepReplace: "replace",
	stepNumber:  "number",
	stepCase:    "case",
	stepRemove:  "remove",
	stepInsert:  "insert",
	stepTrim:    "trim",
}

// The values of the choices of the steps in the file, in the order of the
// rename package (rename.Scope, rename.NumberPos, rename.CaseMode).
var (
	scopeValues    = []string{"whole", "name", "ext"}
	positionValues = []string{"before", "after", "at", "replace"}
	caseValues     = []string{"keep", "lower", "upper", "words", "sentence"}
	caseExtValues  = caseValues[:3]
)

// presetStep is the part of a step of the file of its kind: it sets the
// fields it has on a step (a missing field keeps the default of the
// panel, newRenameStep).
type presetStep interface {
	apply(s *renameStep) error
}

// The steps as the file has them, one type by kind. A nil field is
// missing.
type (
	presetPatternStep struct {
		Type    string  `json:"type"`
		Pattern *string `json:"pattern,omitempty"`
	}
	presetReplaceStep struct {
		Type      string  `json:"type"`
		Find      *string `json:"find,omitempty"`
		With      *string `json:"with,omitempty"`
		Regex     *bool   `json:"regex,omitempty"`
		MatchCase *bool   `json:"matchCase,omitempty"`
		First     *bool   `json:"first,omitempty"`
		Scope     *string `json:"scope,omitempty"`
	}
	presetNumberStep struct {
		Type      string  `json:"type"`
		Start     *int64  `json:"start,omitempty"`
		Step      *int64  `json:"step,omitempty"`
		Digits    *int64  `json:"digits,omitempty"`
		Separator *string `json:"separator,omitempty"`
		Position  *string `json:"position,omitempty"`
		At        *int64  `json:"at,omitempty"`
		FromEnd   *bool   `json:"fromEnd,omitempty"`
	}
	presetCaseStep struct {
		Type string  `json:"type"`
		Name *string `json:"name,omitempty"`
		Ext  *string `json:"ext,omitempty"`
	}
	presetRemoveStep struct {
		Type    string  `json:"type"`
		Count   *int64  `json:"count,omitempty"`
		At      *int64  `json:"at,omitempty"`
		FromEnd *bool   `json:"fromEnd,omitempty"`
		Scope   *string `json:"scope,omitempty"`
	}
	presetInsertStep struct {
		Type    string  `json:"type"`
		Text    *string `json:"text,omitempty"`
		At      *int64  `json:"at,omitempty"`
		FromEnd *bool   `json:"fromEnd,omitempty"`
		Scope   *string `json:"scope,omitempty"`
	}
	presetTrimStep struct {
		Type  string  `json:"type"`
		Chars *string `json:"chars,omitempty"`
		Start *bool   `json:"start,omitempty"`
		End   *bool   `json:"end,omitempty"`
		Scope *string `json:"scope,omitempty"`
	}
)

// newPresetStep is an empty step of the file of kind, to decode into.
func newPresetStep(kind renameStepKind) presetStep {
	switch kind {
	case stepReplace:
		return &presetReplaceStep{}
	case stepNumber:
		return &presetNumberStep{}
	case stepCase:
		return &presetCaseStep{}
	case stepRemove:
		return &presetRemoveStep{}
	case stepInsert:
		return &presetInsertStep{}
	case stepTrim:
		return &presetTrimStep{}
	}
	return &presetPatternStep{}
}

func setText(dst *string, v *string) {
	if v != nil {
		*dst = *v
	}
}

// setNum puts the number v into the text field dst as if it was typed.
func setNum(dst *string, v *int64) {
	if v != nil {
		*dst = strconv.FormatInt(*v, 10)
	}
}

func setFlag(dst *bool, v *bool) {
	if v != nil {
		*dst = *v
	}
}

// setChoice sets choice dst to the index of v in values; what names the
// field in the error of an unknown value.
func setChoice(dst *int, v *string, what string, values []string) error {
	if v == nil {
		return nil
	}
	i := slices.Index(values, *v)
	if i < 0 {
		return fmt.Errorf(`unknown %s "%s" (%s)`, what, *v, joinOr(values))
	}
	*dst = i
	return nil
}

func (p *presetPatternStep) apply(s *renameStep) error {
	setText(&s.texts[0], p.Pattern)
	return nil
}

func (p *presetReplaceStep) apply(s *renameStep) error {
	setText(&s.texts[0], p.Find)
	setText(&s.texts[1], p.With)
	setFlag(&s.flags[0], p.Regex)
	setFlag(&s.flags[1], p.MatchCase)
	setFlag(&s.flags[2], p.First)
	return setChoice(&s.choices[0], p.Scope, "scope", scopeValues)
}

func (p *presetNumberStep) apply(s *renameStep) error {
	setNum(&s.texts[numStart], p.Start)
	setNum(&s.texts[numStep], p.Step)
	setNum(&s.texts[numDigits], p.Digits)
	setText(&s.texts[numSep], p.Separator)
	setNum(&s.texts[numAt], p.At)
	setFlag(&s.flags[0], p.FromEnd)
	return setChoice(&s.choices[0], p.Position, "position", positionValues)
}

func (p *presetCaseStep) apply(s *renameStep) error {
	if err := setChoice(&s.choices[0], p.Name, "case", caseValues); err != nil {
		return err
	}
	return setChoice(&s.choices[1], p.Ext, "case of the extension", caseExtValues)
}

func (p *presetRemoveStep) apply(s *renameStep) error {
	setNum(&s.texts[charCount], p.Count)
	setNum(&s.texts[charAt], p.At)
	setFlag(&s.flags[0], p.FromEnd)
	return setChoice(&s.choices[0], p.Scope, "scope", scopeValues)
}

func (p *presetInsertStep) apply(s *renameStep) error {
	setText(&s.texts[charText], p.Text)
	setNum(&s.texts[charAt], p.At)
	setFlag(&s.flags[0], p.FromEnd)
	return setChoice(&s.choices[0], p.Scope, "scope", scopeValues)
}

func (p *presetTrimStep) apply(s *renameStep) error {
	setText(&s.texts[trimChars], p.Chars)
	setFlag(&s.flags[0], p.Start)
	setFlag(&s.flags[1], p.End)
	return setChoice(&s.choices[0], p.Scope, "scope", scopeValues)
}

// decodePresetStep is the step of the file raw: the defaults of its kind
// with the fields it has. A field its kind has not is an error.
func decodePresetStep(raw json.RawMessage) (renameStep, error) {
	var head struct {
		Type *string `json:"type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return renameStep{}, err
	}
	if head.Type == nil {
		return renameStep{}, errors.New(`"type" is missing`)
	}
	k := slices.Index(stepTypes[:], *head.Type)
	if k < 0 {
		return renameStep{}, fmt.Errorf(`unknown type "%s" (%s)`, *head.Type, joinOr(stepTypes[:]))
	}
	kind := renameStepKind(k)
	p := newPresetStep(kind)
	if err := decodeStrict(raw, p); err != nil {
		return renameStep{}, err
	}
	s := newRenameStep(kind)
	if err := p.apply(&s); err != nil {
		return renameStep{}, err
	}
	return s, nil
}

// presetStepOf is step s as the file has it, with every field of its
// kind. The numbers are those the step builds with: s must build.
func presetStepOf(s renameStep) presetStep {
	typ := stepTypes[s.kind]
	// The scope of the steps that have one (choice 0).
	scope := func(sc rename.Scope) *string { return new(scopeValues[sc]) }
	switch s.kind {
	case stepReplace:
		o := s.replaceOpts()
		return &presetReplaceStep{Type: typ, Find: new(s.texts[0]), With: new(s.texts[1]),
			Regex: new(o.Regex), MatchCase: new(o.MatchCase), First: new(o.First), Scope: scope(o.Scope)}
	case stepNumber:
		o := s.numberOpts()
		return &presetNumberStep{Type: typ, Start: new(o.Start), Step: new(o.Step), Digits: new(int64(o.Width)),
			Separator: new(o.Sep), Position: new(positionValues[o.Pos]), At: new(int64(o.At)), FromEnd: new(o.FromEnd)}
	case stepCase:
		return &presetCaseStep{Type: typ, Name: new(caseValues[s.choices[0]]), Ext: new(caseExtValues[s.choices[1]])}
	case stepRemove:
		o := s.removeOpts()
		return &presetRemoveStep{Type: typ, Count: new(int64(o.Count)), At: new(int64(o.At)), FromEnd: new(o.FromEnd), Scope: scope(o.Scope)}
	case stepInsert:
		o := s.insertOpts()
		return &presetInsertStep{Type: typ, Text: new(o.Text), At: new(int64(o.At)), FromEnd: new(o.FromEnd), Scope: scope(o.Scope)}
	case stepTrim:
		o := s.trimOpts()
		return &presetTrimStep{Type: typ, Chars: new(o.Chars), Start: new(o.Start), End: new(o.End), Scope: scope(o.Scope)}
	}
	return &presetPatternStep{Type: typ, Pattern: new(s.pattern())}
}

// readRenamePresetsFile reads the rename presets, sorted by name. A
// missing file is no preset; an unknown field or a preset that cannot be
// used makes the whole file unusable, so that a typing error does not go
// unnoticed. It reads the disk: not on the UI goroutine (but at the
// start).
func readRenamePresetsFile() renamePresetsRead {
	var f map[string]json.RawMessage
	err := config.Load(renamePresetsFile, &f, renamePresetsMigrations)
	if errors.Is(err, fs.ErrNotExist) {
		return renamePresetsRead{}
	}
	r := renamePresetsRead{exists: true}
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
	var raws []json.RawMessage
	if p := f["presets"]; p != nil {
		if err := json.Unmarshal(p, &raws); err != nil {
			r.err = fmt.Errorf(`"presets" is not a list: %w`, err)
			return r
		}
	}
	var ps []renamePreset
	for i, raw := range raws {
		p, step, err := decodeRenamePreset(raw, ps)
		if err != nil {
			where := fmt.Sprintf("preset %d", i+1)
			if p.name != "" {
				where = "preset " + quoteName(p.name)
			}
			if step >= 0 {
				where += fmt.Sprintf(", step %d", step+1)
			}
			// The text of err, not err: the reason is all English, as the
			// other reasons about the file.
			r.err = fmt.Errorf("%s: %s", where, err)
			return r
		}
		ps = append(ps, p)
	}
	sortRenamePresets(ps)
	r.ps = ps
	r.key = canonKey(f)
	return r
}

func sortRenamePresets(ps []renamePreset) {
	slices.SortStableFunc(ps, func(a, b renamePreset) int {
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
}

// renamePresetsDocOf is the file of the presets ps; their steps must
// build.
func renamePresetsDocOf(ps []renamePreset) renamePresetsDoc {
	// A list also without presets: "null" is not one for the schema.
	doc := renamePresetsDoc{Schema: config.SchemaRef(renamePresetsFile), Version: len(renamePresetsMigrations), Presets: []renamePresetOutJSON{}}
	for _, p := range ps {
		out := renamePresetOutJSON{Name: p.name}
		for _, s := range p.steps {
			out.Steps = append(out.Steps, presetStepOf(s))
		}
		doc.Presets = append(doc.Presets, out)
	}
	return doc
}

// presetSteps are steps as reading them back from the file gives them:
// the numbers as the file has them ("007" is "7"). They must build.
func presetSteps(steps []renameStep) []renameStep {
	out := make([]renameStep, len(steps))
	for i, s := range steps {
		out[i] = newRenameStep(s.kind)
		_ = presetStepOf(s).apply(&out[i]) // the values are its own
	}
	return out
}

// setRenamePresets keeps ps as the rename presets and saves them in the
// background; a failure is reported in a dialog then.
func (u *Window) setRenamePresets(ps []renamePreset) {
	sortRenamePresets(ps)
	u.renamePresets = ps
	doc := renamePresetsDocOf(ps)
	u.renamePresetsOwn.Note(canonKey(doc))
	u.renamePresetsSaver.save(doc)
	u.invalidate()
}

// decodeRenamePreset is the preset raw; before are the presets read before
// it. With an error, the name is that of the preset if it has one, and
// step the index of the step at fault, else -1.
func decodeRenamePreset(raw json.RawMessage, before []renamePreset) (p renamePreset, step int, err error) {
	var pj renamePresetJSON
	if err := decodeStrict(raw, &pj); err != nil {
		p.name = strings.TrimSpace(pj.Name) // if read before the error
		return p, -1, err
	}
	p.name = strings.TrimSpace(pj.Name)
	switch {
	case p.name == "":
		return p, -1, errors.New("the name is missing")
	case renamePresetIndex(before, p.name) >= 0:
		return p, -1, errors.New("the name is used twice")
	case len(pj.Steps) == 0:
		return p, -1, errors.New("it has no steps")
	}
	for i, rs := range pj.Steps {
		s, err := decodePresetStep(rs)
		if err != nil {
			return p, i, err
		}
		p.steps = append(p.steps, s)
	}
	if _, bad, err := buildPipeline(p.steps); err != nil {
		return p, bad, err
	}
	return p, -1, nil
}

// renamePresetIndex returns the preset called name (ignoring case), or -1.
func renamePresetIndex(ps []renamePreset, name string) int {
	name = strings.TrimSpace(name)
	return slices.IndexFunc(ps, func(p renamePreset) bool { return strings.EqualFold(p.name, name) })
}

// renamePresetNamed returns the rename preset called name (ignoring case);
// while the file cannot be read, one of those kept from before.
func (u *Window) renamePresetNamed(name string) (renamePreset, bool) {
	if i := renamePresetIndex(u.renamePresets, name); i >= 0 {
		return u.renamePresets[i], true
	}
	return renamePreset{}, false
}

// renamePresetMissing reports a rename preset that is not there as a
// dialog, like the view presets.
func (u *Window) renamePresetMissing(name string) {
	name = strings.TrimSpace(name)
	if err := u.renamePresetsErr; err != nil {
		u.showError(i18n.T("Rename"), i18n.Tf("The rename preset \"%s\" does not exist; %s cannot be read:\n%v", name, renamePresetsFile, err))
		return
	}
	u.showError(i18n.T("Rename"), i18n.Tf("The rename preset \"%s\" does not exist.", name))
}

// reloadRenamePresets applies rename-presets.json as read after a change
// of the file: a missing file leaves no presets; one that cannot be read
// keeps them for loading and renaming, but saving, renaming and deleting
// presets are off (they would write over the file being edited), with a
// dialog once until it can be read again; else its presets apply. A file
// this window wrote (renamePresetsOwn) changes nothing.
func (u *Window) reloadRenamePresets(r renamePresetsRead) {
	switch {
	case r.exists && r.err == nil && u.renamePresetsErr == nil && u.renamePresetsOwn.Read(r.key, u.renamePresetsSaver.idle()):
		return
	case r.err != nil:
		dlog.Errorf("rename presets: %v", r.err)
		u.renamePresetsErr = r.err
		u.showConfigError(renamePresetsFile, configErrRead, i18n.T("Rename presets"), i18n.Tf("%s cannot be read:\n%v\nThe rename presets stay as they were; saving, renaming and deleting them are off until the file can be read again.", renamePresetsFile, r.err))
	default:
		u.renamePresets, u.renamePresetsErr, u.renamePresetsOwn = r.ps, nil, nil
		u.closeConfigError(renamePresetsFile)
	}
	u.invalidate()
}

// saveRenamePresetDialog asks for a name and saves the steps of the rename
// panel as they are now as a preset; they must build.
func (u *Window) saveRenamePresetDialog() {
	steps := presetSteps(u.renamePanel.steps)
	name := u.lastRenamePreset
	u.askInit(dwidget.Dialog{
		Title:   i18n.T("Save as preset"),
		Text:    i18n.T("Name of the rename preset with the steps of the panel:"),
		Buttons: []string{i18n.T("Save"), i18n.T("Cancel")},
		Cancel:  1,
		Validate: func(d *dwidget.Dialog, r dwidget.DialogResult) string {
			name := strings.TrimSpace(r.Text)
			if name == "" {
				return i18n.T("Enter a name.")
			}
			// A preset of this name: warn first; saving again with the
			// warning still shown (the text unchanged) replaces it.
			if i := renamePresetIndex(u.renamePresets, name); i >= 0 && d.Error() == "" {
				return i18n.Tf("A rename preset called \"%s\" exists already. Save again to replace it.", u.renamePresets[i].name)
			}
			return ""
		},
	}, 0, func(r dwidget.DialogResult) {
		p := renamePreset{name: strings.TrimSpace(r.Text), steps: steps}
		if r.Button != 0 || p.name == "" {
			return
		}
		if u.renamePresetsErr != nil {
			u.showError(i18n.T("Save as preset"), i18n.Tf("The rename presets cannot be read, so the preset is not saved:\n%v", u.renamePresetsErr))
			return
		}
		ps := slices.Clone(u.renamePresets)
		if i := renamePresetIndex(ps, p.name); i >= 0 {
			ps[i] = p
		} else {
			ps = append(ps, p)
		}
		u.setRenamePresets(ps)
		u.lastRenamePreset = p.name
	}, func() { u.dlg.SetInput(name, utf8.RuneCountInString(name)) })
}

// renamePresetGone reports a rename preset that cannot be changed: the
// file cannot be read or the preset is gone.
func (u *Window) renamePresetGone(title, name string) {
	if u.renamePresetsErr != nil {
		u.showError(title, i18n.Tf("The rename presets cannot be read:\n%v", u.renamePresetsErr))
		return
	}
	u.showError(title, i18n.Tf("The rename preset \"%s\" does not exist anymore.", name))
}

// renameRenamePresetDialog asks for a new name of the rename preset
// called name.
func (u *Window) renameRenamePresetDialog(name string) {
	u.askInit(dwidget.Dialog{
		Title:   i18n.T("Rename preset"),
		Text:    i18n.Tf("New name of the rename preset \"%s\":", name),
		Buttons: []string{i18n.T("Rename"), i18n.T("Cancel")},
		Cancel:  1,
		Validate: func(_ *dwidget.Dialog, r dwidget.DialogResult) string {
			to := strings.TrimSpace(r.Text)
			if to == "" {
				return i18n.T("Enter a name.")
			}
			if j := renamePresetIndex(u.renamePresets, to); j >= 0 && j != renamePresetIndex(u.renamePresets, name) {
				return i18n.Tf("A rename preset called \"%s\" exists already.", u.renamePresets[j].name)
			}
			return ""
		},
	}, 0, func(r dwidget.DialogResult) {
		to := strings.TrimSpace(r.Text)
		if r.Button != 0 || to == "" || to == name {
			return
		}
		i := -1
		if u.renamePresetsErr == nil {
			i = renamePresetIndex(u.renamePresets, name)
		}
		if i < 0 {
			u.renamePresetGone(i18n.T("Rename preset"), name)
			return
		}
		ps := slices.Clone(u.renamePresets)
		if j := renamePresetIndex(ps, to); j >= 0 && j != i {
			u.showError(i18n.T("Rename preset"), i18n.Tf("A rename preset called \"%s\" exists already.", ps[j].name))
			return
		}
		ps[i].name = to
		u.setRenamePresets(ps)
		if strings.EqualFold(u.lastRenamePreset, name) {
			u.lastRenamePreset = to
		}
	}, func() { u.dlg.SetInput(name, utf8.RuneCountInString(name)) })
}

// deleteRenamePresetAsk deletes the rename preset called name after
// asking.
func (u *Window) deleteRenamePresetAsk(name string) {
	u.ask(dwidget.Dialog{
		Title:   i18n.T("Delete preset"),
		Text:    i18n.Tf("Delete the rename preset \"%s\"?\nThis cannot be undone.", name),
		Buttons: []string{i18n.T("Delete"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(r dwidget.DialogResult) {
		if r.Button != 0 {
			return
		}
		i := -1
		if u.renamePresetsErr == nil {
			i = renamePresetIndex(u.renamePresets, name)
		}
		if i < 0 {
			u.renamePresetGone(i18n.T("Delete preset"), name)
			return
		}
		u.setRenamePresets(slices.Delete(slices.Clone(u.renamePresets), i, i+1))
		if strings.EqualFold(u.lastRenamePreset, name) {
			u.lastRenamePreset = ""
		}
	})
}

// renamePresetTarget returns what RenamePreset a does and, for RENAME and
// DELETE, the preset (ok false if there is none).
func renamePresetTarget(c *cmdCtx, a command.Args) (what string, p renamePreset, ok bool, err error) {
	if what, err = one("RenamePreset", a, "SAVE", "RENAME", "DELETE"); err != nil || what == "SAVE" {
		return what, p, false, err
	}
	p, ok = c.u.renamePresetNamed(a.String(what))
	return what, p, ok, nil
}

// renamePresetEnabled: while the file cannot be read, nothing can be
// changed (it would write over the file); SAVE needs the open rename panel
// with steps that build; an unknown preset cannot be renamed or deleted.
func renamePresetEnabled(c *cmdCtx, a command.Args) error {
	what, _, ok, err := renamePresetTarget(c, a)
	if err != nil {
		return nil // Run reports it
	}
	if c.u.renamePresetsErr != nil || what == "SAVE" && c.u.renamePanelSaveProblem() != nil || what != "SAVE" && !ok {
		return notHere("RenamePreset " + what)
	}
	return nil
}

// renamePanelSaveProblem says why the steps of the rename panel cannot be
// saved as a preset, nil if they can.
func (u *Window) renamePanelSaveProblem() error {
	r := &u.renamePanel
	if !r.show {
		return i18n.Errorf("The rename panel is not open.")
	}
	if _, bad, err := buildPipeline(r.steps); err != nil {
		return i18n.Errorf("Step %d cannot be used: %v", bad+1, err)
	}
	return nil
}

func runRenamePreset(c *cmdCtx, a command.Args) error {
	what, p, ok, err := renamePresetTarget(c, a)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(a.String(what))
	switch {
	case c.u.renamePresetsErr != nil:
		c.u.renamePresetGone(i18n.T("Rename preset"), name)
	case what == "SAVE":
		if why := c.u.renamePanelSaveProblem(); why != nil {
			c.u.showError(i18n.T("Save as preset"), i18n.ErrText(why))
			return nil
		}
		c.u.saveRenamePresetDialog()
	case !ok:
		c.u.showError(i18n.T("Rename preset"), i18n.Tf("The rename preset \"%s\" does not exist.", name))
	case what == "RENAME":
		c.u.renameRenamePresetDialog(p.name)
	case what == "DELETE":
		c.u.deleteRenamePresetAsk(p.name)
	}
	return nil
}

func registerRenamePresetCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: "RenamePreset",
		Args: append(flags("SAVE"),
			command.ArgSpec{Name: "RENAME", Kind: command.String, Suggest: suggestRename},
			command.ArgSpec{Name: "DELETE", Kind: command.String, Suggest: suggestRename}),
		CheckArgs: oneOf("RenamePreset", "SAVE", "RENAME", "DELETE"),
		Run:       runRenamePreset,
		Enabled:   renamePresetEnabled,
	})
}

// renamePresetsMenu opens the menu of the button Presets below it: saving
// the steps, the presets to load (else why there are none) and the
// submenus to rename and delete them; back gets the focus if the menu
// closes without a choice.
func (u *Window) renamePresetsMenu(back event.Tag) {
	r := &u.renamePanel
	var b menuBuilder
	x := cmdTarget{p: u.pane(u.ws.Active)}
	none := func(layout.Context) {}
	u.cmdItem(&b, dwidget.MenuItem{Label: i18n.T("Save as preset…"), Icon: uiicons.MenuSave}, x, "RenamePreset SAVE")
	b.sep()
	if u.renamePresetsErr != nil {
		b.add(dwidget.MenuItem{Label: i18n.T("Presets cannot be read"), Disabled: true}, none)
		b.sep()
	} else if len(u.renamePresets) == 0 {
		b.add(dwidget.MenuItem{Label: i18n.T("No presets"), Disabled: true}, none)
	}
	for _, p := range u.renamePresets {
		if b.pre == 0 {
			b.pre = len(b.items) + 1
		}
		b.add(dwidget.MenuItem{Label: p.name}, func(layout.Context) { u.loadRenamePreset(p) })
	}
	if u.renamePresetsErr == nil && len(u.renamePresets) > 0 {
		b.sep()
		b.sub(i18n.T("Rename"), uiicons.MenuRename, func(rb *menuBuilder) {
			for _, p := range u.renamePresets {
				u.cmdItem(rb, dwidget.MenuItem{Label: p.name}, x, "RenamePreset RENAME="+command.Quote(p.name))
			}
		})
		b.sub(i18n.T("Delete"), uiicons.MenuDelete, func(db *menuBuilder) {
			for _, p := range u.renamePresets {
				u.cmdItem(db, dwidget.MenuItem{Label: p.name}, x, "RenamePreset DELETE="+command.Quote(p.name))
			}
		})
	}
	b.trimSep()
	if u.openMenu(&b, r.origin.Add(r.presetsAt)) != nil {
		r.after = back
	}
}

// loadRenamePreset puts the steps of p in place of those of the panel; the
// first control of the form of the first step gets the focus.
func (u *Window) loadRenamePreset(p renamePreset) {
	r := &u.renamePanel
	if !r.show {
		return
	}
	r.steps = slices.Clone(p.steps)
	u.lastRenamePreset = p.name
	r.edit()
	r.selectStep(0)
	r.after = nil
	r.focusReq = true
	u.invalidate()
}

// renameBySteps renames the targets of the lister by the steps of a
// preset, as renameByPattern does.
func (c *cmdCtx) renameBySteps(p renamePreset) error {
	pl, err := presetPipeline(p)
	if err != nil {
		return err
	}
	return c.renameByPipeline(pl)
}

// presetPipeline is the pipeline of the steps of p.
func presetPipeline(p renamePreset) (rename.Pipeline, error) {
	pl, bad, err := buildPipeline(p.steps)
	if err != nil {
		return nil, fmt.Errorf("rename preset \"%s\", step %d: %v", p.name, bad+1, err)
	}
	return pl, nil
}
