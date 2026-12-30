package ui

import (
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
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
)

// contextMenuFile holds the user's own entries of the context menu of
// list entries; without it the menu has none.
const contextMenuFile = "contextmenu.json"

// ctxMenuMigrations upgrade older files (see config.Load).
var ctxMenuMigrations = []config.Migration{
	func(map[string]any) error { return nil },
}

// ctxMenuEntry is an entry of contextmenu.json: a menu item as in
// toolbars.json (a command, a submenu or a separator) and for which
// entries it shows.
type ctxMenuEntry struct {
	toolButton
	// Match are name patterns (app.ParsePattern) of the files the entry is
	// for: nil (missing) is every file, an empty list none.
	Match *[]string `json:"match,omitempty"`
	// Folders shows the entry for folders (and drives) too.
	Folders bool `json:"folders,omitempty"`

	pats  []app.Pattern // Match parsed
	index int           // the place in the file, for the key of its sequence
}

// matches reports whether the entry is for an entry called name, a folder
// if dir.
func (e *ctxMenuEntry) matches(name string, dir bool) bool {
	if dir {
		return e.Folders
	}
	if e.Match == nil {
		return true
	}
	for i := range e.pats {
		if e.pats[i].Match(name) {
			return true
		}
	}
	return false
}

// ctxMenuState is what was read from contextmenu.json, all of it, to be
// written back (doc).
type ctxMenuState struct {
	path     string                     // of the file; "" if the folder is unknown
	exists   bool                       // the file exists, or was written since
	readErr  error                      // the file exists but cannot be read
	key      string                     // canonKey of the file as read
	plain    bool                       // the file has no comments or trailing commas
	rawOther map[string]json.RawMessage // unknown fields, as written
	entries  []ctxEntryState
	draft    *toolRow // the new entry being edited (menuDoc.draft)
	notice   error    // what the last move tells beyond its effect (menuDoc.takeNotice)
}

// ctxEntryState is an entry of contextmenu.json as read.
type ctxEntryState struct {
	raw     json.RawMessage
	def     ctxMenuEntry
	decoded bool  // def holds the entry; else only raw
	err     error // why it is left out; nil if it is used
}

// good returns the entries that are used, for the menus: a new list, that
// an open menu may keep. Each is keyed by its place in the file (index)
// and has its patterns parsed anew.
func (s *ctxMenuState) good() []ctxMenuEntry {
	var es []ctxMenuEntry
	for i, e := range s.entries {
		if e.err == nil {
			d := cloneCtxEntry(e.def)
			d.index = i
			checkCtxMenuEntry(&d)
			es = append(es, d)
		}
	}
	return es
}

// doc returns contextmenu.json to save: the reference to its schema, the
// entries that cannot be decoded and the unknown fields as written, the
// others from their definitions.
func (s *ctxMenuState) doc() map[string]any {
	d := map[string]any{}
	for k, v := range s.rawOther {
		d[k] = v
	}
	d["$schema"] = config.SchemaRef(contextMenuFile)
	d["version"] = len(ctxMenuMigrations)
	es := make([]any, 0, len(s.entries))
	for _, e := range s.entries {
		if e.decoded {
			es = append(es, e.def)
		} else {
			es = append(es, e.raw)
		}
	}
	d["entries"] = es
	return d
}

// loadContextMenu reads contextmenu.json: its good entries, what was read
// and the problems to report (nil if none). A missing file has no entries
// and is no problem.
func loadContextMenu() ([]ctxMenuEntry, ctxMenuState, []error) {
	st := ctxMenuState{plain: true}
	if dir, err := config.Dir(); err == nil {
		st.path = filepath.Join(dir, contextMenuFile)
	}
	var f map[string]json.RawMessage
	plain, err := config.LoadPlain(contextMenuFile, &f, ctxMenuMigrations)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, st, nil
	}
	st.exists, st.plain = true, plain
	if err == nil && f["entries"] == nil {
		err = errors.New(`no "entries"`)
	}
	var raws []json.RawMessage
	if err == nil {
		if e := json.Unmarshal(f["entries"], &raws); e != nil {
			err = fmt.Errorf(`"entries" is not a list: %w`, e)
		}
	}
	if err != nil {
		st.readErr = err
		return nil, st, []error{i18n.Errorf("%s cannot be read:\n%v\nNo own entries are shown; the file is left as it is.", contextMenuFile, err)}
	}
	st.key = canonKey(f)
	var ps []string
	st.entries, ps = parseContextMenu(raws)
	for _, k := range slices.Sorted(maps.Keys(f)) {
		if k != "version" && k != "entries" && k != "$schema" { // "$schema" is written by doc
			//i18n:skip the reason, in English as in the log
			ps = append(ps, fmt.Sprintf(`unknown field "%s"`, k))
			if st.rawOther == nil {
				st.rawOther = map[string]json.RawMessage{}
			}
			st.rawOther[k] = f[k]
		}
	}
	if len(ps) > 0 {
		return st.good(), st, []error{i18n.Errorf("%s has errors; these entries are skipped:\n%s", contextMenuFile, strings.Join(ps, "\n"))}
	}
	return st.good(), st, nil
}

// parseContextMenu decodes and checks the entries of contextmenu.json; it
// returns all of them as read and why the bad ones are left out.
func parseContextMenu(raws []json.RawMessage) ([]ctxEntryState, []string) {
	var es []ctxEntryState
	var ps []string
	for i, raw := range raws {
		e := ctxEntryState{raw: raw}
		e.def.index = i
		e.err = decodeStrict(raw, &e.def)
		if e.decoded = e.err == nil; e.decoded {
			e.err = checkCtxMenuEntry(&e.def)
		}
		if e.err != nil {
			//i18n:skip the reason, in English as in the log
			ps = append(ps, fmt.Sprintf("entry %d (%s): %v", i+1, e.def.label(), e.err))
		}
		es = append(es, e)
	}
	return es, ps
}

// checkCtxMenuEntry reports why e cannot be used and parses its patterns.
func checkCtxMenuEntry(e *ctxMenuEntry) error {
	if e.Separator && (e.Match != nil || e.Folders) {
		return i18n.Errorf("a separator has no other fields")
	}
	// The rules of a menu item in toolbars.json; the message names the
	// entry already, not "item 1".
	if err := checkMenu([]toolButton{e.toolButton}); err != nil {
		var ie *itemError
		if errors.As(err, &ie) && ie.index == 0 {
			err = ie.err
		}
		return err
	}
	if e.Match != nil {
		for _, s := range *e.Match {
			p, err := app.ParsePattern(s)
			if err != nil {
				return i18n.Errorf(`match: "%s": %w`, s, err)
			}
			e.pats = append(e.pats, p)
		}
	}
	return nil
}

// ctxMenuRead is contextmenu.json as read after a change of the file
// (loadContextMenu).
type ctxMenuRead struct {
	es       []ctxMenuEntry
	st       ctxMenuState
	problems []error
}

// readContextMenu reads contextmenu.json (not on the UI goroutine).
func readContextMenu() ctxMenuRead {
	es, st, ps := loadContextMenu()
	return ctxMenuRead{es, st, ps}
}

// reloadContextMenu applies contextmenu.json as read after a change of the
// file: a missing file leaves no own entries; one that cannot be read
// keeps them as they were, with a dialog once until it can be read again;
// skipped entries show a dialog once, the others apply. A file this window
// wrote (ctxMenuOwn) changes nothing. An open menu keeps what it shows
// (u.ctxMenu is replaced, not changed). While an entry is edited
// (ctxMenuBusy) it waits for that to end (applyPendingCtxMenu).
func (u *Window) reloadContextMenu(r ctxMenuRead) {
	if r.st.exists && r.st.readErr == nil && u.ctxMenuState.readErr == nil && u.ctxMenuOwn.Read(r.st.key, u.ctxMenuSaver.idle()) {
		u.ctxMenuPending = nil // the file has what this window wrote again
		return
	}
	if u.ctxMenuBusy() {
		u.ctxMenuPending = &r
		return
	}
	u.ctxMenuPending = nil
	switch {
	case !r.st.exists:
		u.ctxMenu, u.ctxMenuState, u.ctxMenuOwn = nil, r.st, nil
		u.closeConfigError(contextMenuFile)
	case r.st.readErr != nil:
		dlog.Errorf("context menu: %v", r.st.readErr)
		u.ctxMenuState.readErr = r.st.readErr
		u.showConfigError(contextMenuFile, configErrRead, i18n.T("Context menu"), i18n.Tf("%s cannot be read:\n%v\nThe own entries stay as they were until the file can be read again.", contextMenuFile, r.st.readErr))
	default:
		u.ctxMenu, u.ctxMenuState, u.ctxMenuOwn = r.es, r.st, nil
		if len(r.problems) > 0 {
			for _, p := range r.problems {
				dlog.Printf("context menu: %s", p)
			}
			u.showConfigError(contextMenuFile, configErrEntries, i18n.T("Context menu"), problemsText(r.problems))
		} else {
			u.closeConfigError(contextMenuFile)
		}
	}
	if p := &u.ctxPanel; p.show {
		p.setRows(p.loadRows())
	}
	u.invalidate()
}

// ctxMenuBusy reports whether an entry of contextmenu.json is being
// edited on the page "Context menu": a reloaded file waits until it ends
// (ctxMenuPending).
func (u *Window) ctxMenuBusy() bool { return u.ctxPanel.edit.on }

// applyPendingCtxMenu applies a reloaded contextmenu.json that waited for
// the editing to end.
func (u *Window) applyPendingCtxMenu() {
	if r := u.ctxMenuPending; r != nil && !u.ctxMenuBusy() {
		u.reloadContextMenu(*r)
	}
}

// takePendingCtxMenu settles a reloaded contextmenu.json that waited
// while an entry was changed here, before the change is saved: the change
// replaces it, with a message, unless it is missing (written again by the
// change) or cannot be read (applied: nothing is written).
func (u *Window) takePendingCtxMenu() {
	r := u.ctxMenuPending
	if r == nil {
		return
	}
	u.ctxMenuPending = nil
	switch {
	case !r.st.exists:
	case r.st.readErr != nil:
		dlog.Errorf("context menu: %v", r.st.readErr)
		u.ctxMenuState.readErr = r.st.readErr
		u.showConfigError(contextMenuFile, configErrRead, i18n.T("Context menu"), i18n.Tf("%s cannot be read:\n%v\nThe own entries stay as they were until the file can be read again.", contextMenuFile, r.st.readErr))
	default:
		dlog.Printf("context menu: changed outside while changed here; replaced")
		u.showError(i18n.T("Context menu"), i18n.Tf("%s was changed outside DuxNav while the context menu was changed here.\nThe change made here replaces it.", contextMenuFile))
	}
}

// ctxMenuChanged applies the entries of ctxMenuState to the menus and
// saves contextmenu.json in the background. A file that cannot be read is
// never written over.
func (u *Window) ctxMenuChanged() {
	st := &u.ctxMenuState
	if st.readErr != nil {
		return
	}
	st.exists, st.plain = true, true
	u.ctxMenu = st.good()
	doc := st.doc()
	u.ctxMenuOwn.Note(canonKey(doc))
	u.ctxMenuSaver.save(doc)
}

// ctxItem is an entry a context menu is opened for.
type ctxItem struct {
	name string
	dir  bool
}

// addOwnEntries adds the entries of contextmenu.json for items (all of
// them must match) to b, after a separator; their commands run on x.
func (u *Window) addOwnEntries(b *menuBuilder, x cmdTarget, items []ctxItem) {
	// The entries of the recycle bin are no files the own entries could
	// work on: their placeholders would name the $R files. Search hits
	// are, the free area of search results is no folder.
	if path := x.p.l.Path; !x.tree && app.IsVirtual(path) && (!app.IsSearch(path) || x.entry == "") {
		return
	}
	first := true
	for i := range u.ctxMenu {
		e := &u.ctxMenu[i]
		if !e.Separator && !slices.ContainsFunc(items, func(it ctxItem) bool { return !e.matches(it.name, it.dir) }) {
			if first {
				b.sep()
				first = false
			}
			key := seqKey{bar: ctxMenuBar, button: e.index}
			it := toolMenuItem(shownText(e.toolButton), u.toolIcon(e.Icon))
			it.Tip = shownTip(e.toolButton)
			it.Checked = u.linesChecked(x, e.Command)
			if e.Menu != nil {
				b.subItem(it, func(sb *menuBuilder) { u.toolMenuItems(sb, x, key, e.Menu) })
			} else {
				u.linesItem(b, it, x, key, e.Command)
			}
			continue
		}
		if e.Separator && !first {
			b.sep()
		}
	}
	if !first {
		b.trimSep()
	}
}
