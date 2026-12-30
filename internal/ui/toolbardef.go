package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// toolbarsFile holds the toolbars; without it the default toolbars show
// (toolbardefault.go).
const toolbarsFile = "toolbars.json"

// toolbarDef is a toolbar as written in toolbars.json.
type toolbarDef struct {
	Name string `json:"name,omitempty"`
	// Hidden keeps the toolbar out of the window (Toolbar SHOW); it stays
	// in the file and the panel.
	Hidden bool `json:"hidden,omitempty"`
	// Position is where the toolbar stands: posBottom at the bottom of
	// the window, else at the top (posTop, written as nothing).
	Position string `json:"position,omitempty"`
	// Row is rowSame for a toolbar in the row of the readable one before it
	// in the file (at the same position), else it starts a row of its own
	// (rowNew, written as nothing).
	Row string `json:"row,omitempty"`
	// Align is alignRight for a toolbar at the right of its row, else it
	// stands at the left (alignLeft, written as nothing).
	Align string `json:"align,omitempty"`
	// Offset is where the toolbar stands, in dp: a left one that far from
	// the left edge of its row to its start, a right one that far from the
	// right edge to its end. nil: it follows the left one before it in the
	// file, or comes before the right one after it.
	Offset  *int         `json:"offset,omitempty"`
	Buttons []toolButton `json:"buttons"`
}

// maxOffset is the largest offset of a toolbar in dp (toolbarDef.Offset).
const maxOffset = 10000

// checkOffset reports why o cannot be the offset of a toolbar.
func checkOffset(o *int) error {
	if o != nil && (*o < 0 || *o > maxOffset) {
		return i18n.Errorf("offset must be a whole number from 0 to %d", maxOffset)
	}
	return nil
}

// offsetOf returns the offset of a toolbar for toolbarDef.Offset: nil
// unless placed.
func offsetOf(placed bool, o int) *int {
	if !placed {
		return nil
	}
	return &o
}

// The positions of a toolbar (toolbarDef.Position).
//
//i18n:skip values of the file
const (
	posTop    = "top"
	posBottom = "bottom"
)

// The rows (toolbarDef.Row) and alignments (toolbarDef.Align) of a toolbar.
//
//i18n:skip values of the file
const (
	rowNew     = "new"
	rowSame    = "same"
	alignLeft  = "left"
	alignRight = "right"
)

// rowOf returns toolbarDef.Row for a toolbar in the row before it or not:
// a row of its own is written as nothing.
func rowOf(same bool) string {
	if same {
		return rowSame
	}
	return ""
}

// alignOf returns toolbarDef.Align for a toolbar at the right or not: the
// left is written as nothing.
func alignOf(right bool) string {
	if right {
		return alignRight
	}
	return ""
}

// checkRow reports why r cannot be the row of a toolbar.
func checkRow(r string) error {
	switch r {
	case "", rowNew, rowSame:
		return nil
	}
	return i18n.Errorf("row must be %q or %q", rowSame, rowNew)
}

// checkAlign reports why a cannot be the alignment of a toolbar.
func checkAlign(a string) error {
	switch a {
	case "", alignLeft, alignRight:
		return nil
	}
	return i18n.Errorf("align must be %q or %q", alignLeft, alignRight)
}

// positionOf returns toolbarDef.Position for a toolbar at the bottom or
// not: top is written as nothing.
func positionOf(bottom bool) string {
	if bottom {
		return posBottom
	}
	return ""
}

// checkPosition reports why p cannot be the position of a toolbar.
func checkPosition(p string) error {
	switch p {
	case "", posTop, posBottom:
		return nil
	}
	return i18n.Errorf("position must be %q or %q", posTop, posBottom)
}

// toolButton is a button of a toolbar: command lines, a menu or both (a
// split button) with a text, an icon or both, or a separator. The items of
// a menu are toolButtons too: command lines or a submenu with a text, or a
// separator.
type toolButton struct {
	Text string `json:"text,omitempty"`
	// Icon is "tabler:<name>" for a built-in icon or "<file>,<index>" for
	// an icon in a file, as in favorites.json.
	Icon      string       `json:"icon,omitempty"`
	Tip       string       `json:"tip,omitempty"`
	Command   cmdLines     `json:"command,omitempty"`
	Menu      []toolButton `json:"menu,omitempty"`
	Separator bool         `json:"separator,omitempty"`
}

// label is how messages and the more menu name the button.
func (b toolButton) label() string { return b.labelIn(english) }

// labelIn is label with text for what stands for a missing name.
func (b toolButton) labelIn(text func(i18n.Msg) string) string {
	for _, s := range []string{b.Text, b.Tip, b.Command.first()} {
		if s != "" {
			return s
		}
	}
	if b.Menu != nil {
		return text("menu")
	}
	return text("separator")
}

// split reports whether b is a split button: a command and a menu.
func (b toolButton) split() bool { return b.Menu != nil && len(b.Command) > 0 }

// cmdLines are the command lines of a button, run one after the other. In
// JSON a single line is a string, several are a list.
type cmdLines []string

// first returns the first line, "" if there is none.
func (c cmdLines) first() string {
	if len(c) == 0 {
		return ""
	}
	return c[0]
}

func (c *cmdLines) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*c = cmdLines{s}
		return nil
	}
	var l []string
	if err := json.Unmarshal(data, &l); err != nil {
		return i18n.Errorf("command is neither a string nor a list of strings")
	}
	*c = l
	return nil
}

func (c cmdLines) MarshalJSON() ([]byte, error) {
	if len(c) == 1 {
		return json.Marshal(c[0])
	}
	return json.Marshal([]string(c))
}

// toolbarsState is toolbars.json as read at the start, with the entries
// left out and why, for the panel "Toolbars", which changes it and saves
// it (doc). Without the file it holds the default toolbars.
type toolbarsState struct {
	path    string // of toolbars.json; "" if the directory is unknown
	exists  bool   // the file was found, or written since
	readErr error  // the file cannot be read: the default toolbar applies, editing is off
	// kept is set when the file could not be read again after a change:
	// the toolbars of bars stay instead of the default toolbar.
	kept     bool
	key      string // the file as read (canonKey), "" if it was not read
	plain    bool   // no comments or trailing commas
	other    []error
	rawOther map[string]json.RawMessage // the unknown fields of other, saved as they are
	bars     []toolbarState
	// draft is the place of the entry being added in the panel (toolnew.go);
	// nil for none. It reaches the toolbar and the file only once it is
	// good; until then the err of its button stays as without it.
	draft *toolRow
}

// barsOf returns the state of toolbars defs, as if read from a file.
func barsOf(defs []toolbarDef) []toolbarState {
	var bars []toolbarState
	for _, tb := range defs {
		bs := toolbarState{name: tb.Name, hidden: tb.Hidden, bottom: tb.Position == posBottom,
			sameRow: tb.Row == rowSame, right: tb.Align == alignRight, placed: tb.Offset != nil}
		if tb.Offset != nil {
			bs.offset = *tb.Offset
		}
		for _, b := range tb.Buttons {
			bs.buttons = append(bs.buttons, buttonState{def: b, decoded: true})
		}
		bars = append(bars, bs)
	}
	return bars
}

// defs returns the toolbars that are used: those that can be read, with
// their good buttons.
func (s *toolbarsState) defs() []toolbarDef {
	var tbs []toolbarDef
	for _, tb := range s.bars {
		if tb.err != nil {
			continue
		}
		def := toolbarDef{Name: tb.name, Hidden: tb.hidden, Position: positionOf(tb.bottom),
			Row: rowOf(tb.sameRow), Align: alignOf(tb.right), Offset: offsetOf(tb.placed, tb.offset)}
		for _, b := range tb.buttons {
			if b.err == nil {
				def.Buttons = append(def.Buttons, b.def)
			}
		}
		tbs = append(tbs, def)
	}
	return tbs
}

// savedToolbar is a toolbar as saved: entries that cannot be read stay as
// written.
type savedToolbar struct {
	Name string `json:"name,omitempty"`
	// Default stands for the buttons of a default toolbar that are not
	// changed (restoreArgs); Buttons is nil then.
	Default  string `json:"default,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
	Position string `json:"position,omitempty"`
	Row      string `json:"row,omitempty"`
	Align    string `json:"align,omitempty"`
	Offset   *int   `json:"offset,omitempty"`
	Buttons  *[]any `json:"buttons,omitempty"`
}

// doc returns toolbars.json to save: the reference to its schema, the
// entries that cannot be read and the unknown fields as written, the
// others from their definitions. A toolbar with the buttons of a default
// toolbar only refers to it, so that it follows changes of the default.
func (s *toolbarsState) doc() map[string]any {
	d := map[string]any{}
	for k, v := range s.rawOther {
		d[k] = v
	}
	d["$schema"] = config.SchemaRef(toolbarsFile)
	d["version"] = len(toolbarMigrations)
	bars := make([]any, 0, len(s.bars))
	for _, tb := range s.bars {
		if tb.err != nil {
			bars = append(bars, tb.raw)
			continue
		}
		st := savedToolbar{Name: tb.name, Hidden: tb.hidden, Position: positionOf(tb.bottom),
			Row: rowOf(tb.sameRow), Align: alignOf(tb.right), Offset: offsetOf(tb.placed, tb.offset)}
		if st.Default = defaultButtonsOf(tb.buttons); st.Default == "" {
			bs := make([]any, 0, len(tb.buttons))
			for _, b := range tb.buttons {
				if b.decoded {
					bs = append(bs, b.def)
				} else {
					bs = append(bs, b.raw)
				}
			}
			st.Buttons = &bs
		}
		bars = append(bars, st)
	}
	d["toolbars"] = bars
	return d
}

// cloneButton returns a copy of b that shares no menu or command lines
// with it.
func cloneButton(b toolButton) toolButton {
	b.Command = slices.Clone(b.Command)
	if b.Menu != nil {
		m := make([]toolButton, len(b.Menu))
		for i, it := range b.Menu {
			m[i] = cloneButton(it)
		}
		b.Menu = m
	}
	return b
}

// itemAt returns the menu item of b at path (indexes, outermost first); b
// itself for none.
func itemAt(b *toolButton, path []int) *toolButton {
	for _, i := range path {
		b = &b.Menu[i]
	}
	return b
}

// toolbarState is a toolbar of toolbars.json.
type toolbarState struct {
	name    string
	hidden  bool // not in the window (toolbarDef.Hidden)
	bottom  bool // at the bottom of the window (toolbarDef.Position)
	sameRow bool // in the row before it (toolbarDef.Row)
	right   bool // at the right of its row (toolbarDef.Align)
	placed  bool // it has an offset (toolbarDef.Offset)
	offset  int  // its offset in dp, if placed
	raw     json.RawMessage
	err     error // it cannot be decoded: left out with its buttons
	buttons []buttonState
}

// buttonState is a button of toolbars.json.
type buttonState struct {
	raw     json.RawMessage
	def     toolButton
	decoded bool  // def holds the button; else only raw
	err     error // why it is left out; nil if it is used
}

// errCount returns the number of entries left out.
func (s *toolbarsState) errCount() int {
	n := len(s.other)
	for _, tb := range s.bars {
		if tb.err != nil {
			n++
		}
		for _, b := range tb.buttons {
			if b.err != nil {
				n++
			}
		}
	}
	return n
}

// itemError is why item index of a menu cannot be used.
type itemError struct {
	index int // 0-based
	item  toolButton
	err   error
}

const itemErrorText i18n.Msg = "item %d (%s): %v"

func (e *itemError) Error() string {
	return fmt.Sprintf(english(itemErrorText), e.index+1, e.item.label(), e.err)
}

// ErrText is Error in the language of the interface (i18n.ErrText).
func (e *itemError) ErrText() string {
	return i18n.Tf(itemErrorText, e.index+1, e.item.labelIn(i18n.T), e.err)
}

func (e *itemError) Unwrap() error { return e.err }

// fieldError is why the text of a field (toolField…) cannot be used.
type fieldError struct {
	field string
	err   error
}

func (e *fieldError) Error() string   { return e.err.Error() }
func (e *fieldError) ErrText() string { return i18n.ErrText(e.err) }
func (e *fieldError) Unwrap() error   { return e.err }

// inField returns err as an error of field; nil stays nil.
func inField(field string, err error) error {
	if err == nil {
		return nil
	}
	return &fieldError{field, err}
}

// errPath returns the menu items (0-based, outermost first) that err of
// checkToolButton is about; nil if it is about the button itself.
func errPath(err error) []int {
	var p []int
	for {
		var ie *itemError
		if !errors.As(err, &ie) {
			return p
		}
		p = append(p, ie.index)
		err = ie.err
	}
}

// loadToolbars reads toolbars.json and returns the toolbars, what was read
// and the messages of its errors. A missing file is the default toolbar;
// so is a file that cannot be read, which is left as it is. Bad toolbars
// and buttons are left out one by one. It reads the disk: at the start,
// before the first frame, and on the goroutine that watches the
// configuration (configwatch.go).
func loadToolbars() ([]toolbarDef, toolbarsState, []error) {
	st := toolbarsState{plain: true}
	if dir, err := config.Dir(); err == nil {
		st.path = filepath.Join(dir, toolbarsFile)
	}
	var f map[string]json.RawMessage
	plain, err := config.LoadPlain(toolbarsFile, &f, toolbarMigrations)
	if errors.Is(err, fs.ErrNotExist) {
		st.bars = barsOf(defaultToolbars())
		return defaultToolbars(), st, nil
	}
	st.exists, st.plain = true, plain
	if err == nil && f["toolbars"] == nil {
		err = errors.New(`no "toolbars"`)
	}
	var raws []json.RawMessage
	if err == nil {
		if e := json.Unmarshal(f["toolbars"], &raws); e != nil {
			err = fmt.Errorf(`"toolbars" is not a list: %w`, e)
		}
	}
	if err != nil {
		st.readErr = err
		return defaultToolbars(), st, []error{i18n.Errorf("%s cannot be read:\n%v\nThe default toolbars are used; the file is left as it is.", toolbarsFile, err)}
	}
	st.key = canonKey(f)
	tbs, bars, ps := parseToolbars(raws)
	st.bars = bars
	for _, k := range slices.Sorted(maps.Keys(f)) {
		if k != "version" && k != "toolbars" && k != "$schema" { // "$schema" is written by doc
			p := i18n.Errorf(`unknown field "%s"`, k)
			st.other = append(st.other, p)
			if st.rawOther == nil {
				st.rawOther = map[string]json.RawMessage{}
			}
			st.rawOther[k] = f[k]
			ps = append(ps, p.Error()) //i18n:skip the reason in the dialog and the log is English
		}
	}
	if len(ps) > 0 {
		return tbs, st, []error{i18n.Errorf("%s has errors; these entries are skipped:\n%s", toolbarsFile, strings.Join(ps, "\n"))}
	}
	return tbs, st, nil
}

// parseToolbars decodes and checks the toolbars of toolbars.json; it
// returns the good ones with their good buttons, all of them as read and
// why the others are left out.
func parseToolbars(raws []json.RawMessage) ([]toolbarDef, []toolbarState, []string) {
	var tbs []toolbarDef
	var bars []toolbarState
	var ps []string
	for i, raw := range raws {
		var tb struct {
			Name     string `json:"name"`
			Hidden   bool   `json:"hidden"`
			Position string `json:"position"`
			Row      string `json:"row"`
			Align    string `json:"align"`
			Offset   *int   `json:"offset"`
			// Default is a default toolbar whose buttons it has (restoreArgs).
			Default *string `json:"default"`
			// Gap and Over (U1f1, U1f2 drafts) are read and dropped.
			Gap     json.RawMessage   `json:"gap"`
			Over    json.RawMessage   `json:"over"`
			Buttons []json.RawMessage `json:"buttons"`
		}
		err := decodeStrict(raw, &tb)
		if err == nil {
			err = checkPosition(tb.Position)
		}
		if err == nil {
			err = checkRow(tb.Row)
		}
		if err == nil {
			err = checkAlign(tb.Align)
		}
		if err == nil {
			err = checkOffset(tb.Offset)
		}
		var std toolbarDef
		if err == nil && tb.Default != nil {
			std, err = defaultReferred(*tb.Default, tb.Buttons != nil)
		}
		if err != nil {
			ps = append(ps, fmt.Sprintf("toolbar %d: %v", i+1, err)) //i18n:skip the reason in the dialog and the log is English
			bars = append(bars, toolbarState{raw: raw, err: err})
			continue
		}
		name := tb.Name
		if name == "" {
			name = fmt.Sprint(i + 1)
		}
		bottom := tb.Position == posBottom
		same, right := tb.Row == rowSame, tb.Align == alignRight
		def := toolbarDef{Name: tb.Name, Hidden: tb.Hidden, Position: positionOf(bottom),
			Row: rowOf(same), Align: alignOf(right), Offset: tb.Offset}
		bs := toolbarState{name: tb.Name, hidden: tb.Hidden, bottom: bottom, sameRow: same, right: right, placed: tb.Offset != nil, raw: raw}
		if tb.Offset != nil {
			bs.offset = *tb.Offset
		}
		if tb.Default != nil {
			def.Buttons = std.Buttons
			bs.buttons = barsOf([]toolbarDef{std})[0].buttons
		}
		for k, rb := range tb.Buttons {
			var b toolButton
			err := decodeStrict(rb, &b)
			decoded := err == nil
			if err == nil {
				err = checkToolButton(b)
			}
			bs.buttons = append(bs.buttons, buttonState{raw: rb, def: b, decoded: decoded, err: err})
			if err != nil {
				ps = append(ps, fmt.Sprintf(`toolbar "%s", button %d (%s): %v`, name, k+1, b.label(), err)) //i18n:skip the reason in the dialog and the log is English
				continue
			}
			def.Buttons = append(def.Buttons, b)
		}
		tbs = append(tbs, def)
		bars = append(bars, bs)
	}
	return tbs, bars, ps
}

// decodeStrict decodes JSON data into v; unknown fields are an error, so
// that typos show.
func decodeStrict(data []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

// checkToolButton reports why button b cannot be used.
func checkToolButton(b toolButton) error {
	if b.Separator {
		return checkSeparator(b)
	}
	switch {
	case b.Command == nil && b.Menu == nil:
		return inField(toolFieldCommand, i18n.Errorf("no command or menu"))
	case b.Text == "" && b.Icon == "":
		return inField(toolFieldText, i18n.Errorf("needs a text or an icon"))
	}
	if b.Command != nil {
		if err := checkLines(b.Command); err != nil {
			return inField(toolFieldCommand, err)
		}
	}
	if err := checkMenu(b.Menu); err != nil {
		return err
	}
	return inField(toolFieldIcon, checkIcon(b.Icon))
}

// checkSeparator reports why separator b cannot be used.
func checkSeparator(b toolButton) error {
	if b.Text != "" || b.Icon != "" || b.Tip != "" || b.Command != nil || b.Menu != nil {
		return i18n.Errorf("a separator has no other fields")
	}
	return nil
}

// checkMenu reports why the items of a menu (nil: none) cannot be used;
// the message names the item, also in a submenu.
func checkMenu(items []toolButton) error {
	if items == nil {
		return nil
	}
	if len(items) == 0 {
		return inField(toolFieldCommand, i18n.Errorf("empty menu"))
	}
	for i, it := range items {
		var err error
		switch {
		case it.Separator:
			err = checkSeparator(it)
		case it.Text == "":
			err = inField(toolFieldText, i18n.Errorf("needs a text"))
		case it.Command != nil && it.Menu != nil:
			err = inField(toolFieldCommand, i18n.Errorf("a command or a menu, not both"))
		case it.Command == nil && it.Menu == nil:
			err = inField(toolFieldCommand, i18n.Errorf("no command or menu"))
		case it.Tip != "" && it.Menu != nil:
			// Its submenu opens before the tip would show.
			err = inField(toolFieldTip, i18n.Errorf("a submenu has no tip"))
		case it.Command != nil:
			err = inField(toolFieldCommand, checkLines(it.Command))
		default:
			err = checkMenu(it.Menu)
		}
		if err == nil {
			err = inField(toolFieldIcon, checkIcon(it.Icon))
		}
		if err != nil {
			return &itemError{index: i, item: it, err: err}
		}
	}
	return nil
}

// checkIcon reports why icon ("" for none) cannot be shown.
func checkIcon(icon string) error {
	if icon == "" {
		return nil
	}
	if name, ok := strings.CutPrefix(icon, app.IconTabler); ok {
		if !uiicons.HasNamed(name) {
			return i18n.Errorf(`unknown icon "%s"`, icon)
		}
		return nil
	}
	if path, ok := strings.CutPrefix(icon, iconShell); ok {
		if path == "" {
			return i18n.Errorf(`icon "%s" names no file or folder`, icon)
		}
		return nil
	}
	if _, _, ok := app.ParseFileIcon(icon); !ok {
		return i18n.Errorf(`icon "%s" is neither %s<name>, %s<path> nor <file>,<index>`, icon, app.IconTabler, iconShell)
	}
	return nil
}

// iconShell prefixes the icon the shell shows for a file or folder, as in
// the lister ("shell:C:\Tools\app.exe").
const iconShell = "shell:" //i18n:skip a prefix in the file

// checkLines reports why command lines c cannot run; with several lines
// the message names the line.
func checkLines(c cmdLines) error {
	if len(c) == 0 {
		return i18n.Errorf("no command")
	}
	for i, line := range c {
		var err error
		switch {
		case strings.ContainsAny(line, "\r\n"):
			err = i18n.Errorf("only one command line; use a list for several")
		case strings.TrimSpace(line) == "" && len(c) == 1:
			err = i18n.Errorf("no command")
		case strings.TrimSpace(line) == "":
			err = i18n.Errorf("empty")
		default:
			err = commands.Validate(line)
		}
		if err != nil && len(c) > 1 {
			err = i18n.Errorf("line %d: %w", i+1, err)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
