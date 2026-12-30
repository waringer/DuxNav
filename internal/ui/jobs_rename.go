package ui

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
)

// startRename opens the rename editor on row i of pane p, with the name
// selected without its extension.
func (u *Window) startRename(p paneParts, i int) { u.renameEntry(p, i, "", "") }

// renameEntry opens the rename editor on row i of pane p with text (empty:
// the name) and an error message below it (may be empty).
func (u *Window) renameEntry(p paneParts, i int, text, errMsg string) {
	l := p.l
	if app.IsPseudo(l.Path) && !app.IsSearch(l.Path) || i < 0 || i >= l.Len() {
		return
	}
	e := l.Entry(i)
	if text == "" {
		text = e.DisplayName() // a search hit: its name, not its path
	}
	sel := utf8.RuneCountInString(text)
	if !e.IsDir() {
		if ext := filepath.Ext(text); ext != "" && ext != text {
			sel -= utf8.RuneCountInString(ext)
		}
	}
	p.tv.renaming = e.Name
	p.tv.list.StartRename(i, text, sel)
	if errMsg != "" {
		p.tv.list.SetRenameError(errMsg)
	}
}

// finishRename renames the entry the editor was opened for. move (Tab,
// Shift+Tab) continues with the next or previous entry: among the selected
// ones if several are selected, else in the list.
func (u *Window) finishRename(p paneParts, text string, move int) {
	l, old := p.l, p.tv.renaming
	p.tv.renaming = ""
	if old == "" {
		return
	}
	next := ""
	if move != 0 {
		next = u.renameNext(l, old, move)
		if i := l.IndexOf(old); next == "" && i >= 0 {
			// Nothing to go to: Tab and the arrows never end renaming.
			p.tv.renaming = old
			p.tv.list.ResumeRename(i)
			return
		}
	}
	text = cutLineBreak(text)
	if text != shownName(l, old) && job.BlankName(text) {
		// Not a silent cancel (that is Esc): back to the old name with a hint.
		u.renameEntry(p, l.IndexOf(old), "", i18n.T("The name must not be empty"))
		return
	}
	if text != shownName(l, old) {
		if err := job.ValidName(text); err != nil {
			u.renameEntry(p, l.IndexOf(old), text, i18n.ErrText(err)) // stay on it
			return
		}
		i := l.IndexOf(old)
		cur, _ := l.CursorEntry()
		u.addJob(job.Spec{Kind: job.Rename, Sources: []string{l.Join(old)}, Names: []string{text}}, jobFollow{
			l: l, renameFrom: old, renameTo: text,
			renameSel: i >= 0 && l.IsSelected(i), renameCur: cur.Name == old,
		})
	}
	if next != "" {
		u.renameEntry(p, l.IndexOf(next), "", "")
	}
}

// cutLineBreak removes a line break pasted behind a name. The editors of one
// line turn "\r\n" into "\r ", which nobody can type or see.
func cutLineBreak(name string) string {
	if i := strings.IndexByte(name, '\r'); i >= 0 && job.BlankName(name[i:]) {
		return name[:i]
	}
	return name
}

// shownName is the name the entry name of l shows: a search hit is named
// by its full path.
func shownName(l *app.Lister, name string) string {
	if app.IsSearch(l.Path) {
		return filepath.Base(name)
	}
	return name
}

// renamedName is the entry name of l after name was renamed to newName (a
// name, no path).
func renamedName(l *app.Lister, name, newName string) string {
	if app.IsSearch(l.Path) {
		return filepath.Join(filepath.Dir(name), newName)
	}
	return newName
}

// renameNext is the entry after (move > 0) or before old to rename next;
// entries whose rename is still running are skipped (they would vanish
// under the editor).
func (u *Window) renameNext(l *app.Lister, old string, move int) string {
	pending := map[string]bool{}
	for _, f := range u.jobs.follow {
		if f.l == l && f.renameFrom != "" {
			pending[f.renameFrom] = true
		}
	}
	i := l.IndexOf(old)
	if i < 0 {
		return ""
	}
	multi := l.SelectedUpTo(2) > 1
	for j := i + move; j >= 0 && j < l.Len(); j += move {
		if (!multi || l.IsSelected(j)) && !pending[l.Entry(j).Name] && !l.Busy(j) {
			return l.Entry(j).Name
		}
	}
	return ""
}

// renameAgain opens the editor again after a failed rename, with the
// rejected name and the error below it. It reports false if that is not
// possible (entry gone, another rename open); the caller shows a dialog.
func (u *Window) renameAgain(f jobFollow, e job.Error) bool {
	if f.treeFrom != "" {
		return u.treeRenameAgain(f, e)
	}
	p, ok := u.paneOf(f.l)
	if !ok || p.tv.list.Renaming() {
		return false
	}
	i := f.l.IndexOf(f.renameFrom)
	if i < 0 {
		return false
	}
	u.renameEntry(p, i, f.renameTo, i18n.ErrText(e.Reason()))
	return true
}

// followRename keeps the rename editor on its entry when the list changes
// (re-sorting, entries appearing or vanishing).
func (u *Window) followRename(p paneParts) {
	tv, l := p.tv, p.l
	if tv.renaming != "" {
		if !tv.list.Renaming() {
			tv.renaming = ""
		} else if i := l.IndexOf(tv.renaming); i != tv.list.RenameRow() {
			tv.list.MoveRename(i)
			if i < 0 {
				tv.renaming = ""
			}
		}
	}
}

// paneOf returns the pane showing l.
func (u *Window) paneOf(l *app.Lister) (paneParts, bool) {
	for i, pane := range u.ws.Panes {
		if pane.Lister() == l {
			return u.pane(i), true
		}
	}
	return paneParts{}, false
}
