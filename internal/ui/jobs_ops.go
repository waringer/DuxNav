package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform/clip"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// targets returns the selected entries of l, or the one under the cursor;
// entries busy with a job (app.Lister.Busy) are left out. Search hits are
// real files; This PC and the recycle bin have none.
func targets(l *app.Lister) []string {
	if app.IsPseudo(l.Path) && !app.IsSearch(l.Path) || l.Len() == 0 {
		return nil
	}
	names := l.SelectedNames()
	if len(names) == 0 {
		if e, ok := l.CursorEntry(); ok && !l.Busy(l.Cursor) {
			names = []string{e.Name}
		}
	}
	paths := make([]string, len(names))
	for i, n := range names {
		paths[i] = l.Join(n)
	}
	return paths
}

// hasTargets reports whether targets has any, without collecting them: it
// is asked in every frame (Enabled).
func hasTargets(l *app.Lister) bool {
	return (!app.IsPseudo(l.Path) || app.IsSearch(l.Path)) && l.HasTarget()
}

// clipPaths puts paths on the clipboard as files to copy or (cut) move;
// kinds tells whether all of them are known as folders or files (which
// links the menus offer).
func (u *Window) clipPaths(paths []string, cut bool, kinds clipKinds) {
	if len(paths) == 0 {
		return
	}
	u.onClip(func() func(bool) {
		err := osClip.WriteFiles(paths, cut)
		seq := osClip.Sequence()
		return func(late bool) {
			if err != nil {
				if !late { // else reported
					u.showError(i18n.T("Clipboard"), i18n.ErrText(err))
				}
				return
			}
			u.clipOwn = clipOwn{seq: seq, set: true, kinds: kinds}
			switch {
			case cut: // also late: the clipboard holds it now
				u.cut.set(paths, seq)
			default:
				u.cut.clear()
			}
		}
	})
}

// canPaste reports whether the clipboard holds something to paste.
func canPaste() bool { return osClip.Available().Any() }

// paste pastes the clipboard into dest: files are copied or (cut) moved,
// text and images become new files.
func (u *Window) paste(l *app.Lister, dest string) {
	if app.IsPseudo(dest) {
		return
	}
	u.onClip(func() func(bool) {
		var (
			spec job.Spec
			err  error
		)
		f := jobFollow{l: l, dir: dest}
		c := osClip.Available()
		switch {
		case c.Files:
			f.cutSeq = osClip.Sequence()
			var paths []string
			paths, f.cut, err = osClip.ReadFiles()
			spec = job.Spec{Kind: transferKind(f.cut), Sources: paths, Dest: dest}
		case c.Text:
			var s string
			s, err = osClip.ReadText()
			spec = job.Spec{Kind: job.Create, Dest: dest, Names: []string{"Clipboard.txt"}, Data: []byte(s)}
		case c.Image:
			var data []byte
			data, err = osClip.ReadImage()
			spec = job.Spec{Kind: job.Create, Dest: dest, Names: []string{"Clipboard.png"}, Data: data}
		default:
			return nil
		}
		return func(late bool) {
			switch {
			case late: // reported; nobody waits for it any more
			case err != nil:
				u.showError(i18n.T("Clipboard"), i18n.ErrText(err))
			default:
				u.addJob(spec, f)
			}
		}
	})
}

// canPasteLinks reports whether the clipboard holds files to link to.
func canPasteLinks() bool { return osClip.Available().Files }

// pasteLinks creates shortcuts (or hard links, typ) to the files on the
// clipboard in dest.
func (u *Window) pasteLinks(l *app.Lister, dest string, typ job.LinkType, relative bool) {
	if app.IsPseudo(dest) {
		return
	}
	u.onClip(func() func(bool) {
		paths, _, err := osClip.ReadFiles()
		if errors.Is(err, clip.ErrEmpty) {
			return nil // no files on the clipboard: nothing to link to
		}
		return func(late bool) {
			switch {
			case late: // reported
			case err != nil:
				u.showError(i18n.T("Clipboard"), i18n.ErrText(err))
			default:
				u.addJob(job.Spec{Kind: job.Link, LinkType: typ, Relative: relative, Sources: paths, Dest: dest}, jobFollow{l: l, dir: dest})
			}
		}
	})
}

// remove moves paths into the recycle bin (asking first if the setting
// lister.confirmRecycle says so), or deletes them permanently after asking.
func (u *Window) remove(l *app.Lister, paths []string, permanent bool) {
	if len(paths) == 0 {
		return
	}
	if !permanent {
		recycle := func() { u.addJob(job.Spec{Kind: job.Recycle, Sources: paths}, jobFollow{l: l}) }
		if !u.settings.Lister.ConfirmRecycle {
			recycle()
			return
		}
		text := i18n.N(len(paths), "Move %d item to the recycle bin?", "Move %d items to the recycle bin?", len(paths))
		if len(paths) == 1 {
			text = i18n.Tf("Move \"%s\" to the recycle bin?", filepath.Base(paths[0]))
		}
		u.askTab(l, widget.Dialog{
			Title:   i18n.T("Move to recycle bin"),
			Text:    text,
			Buttons: []string{i18n.T("Move"), i18n.T("Cancel")},
			Cancel:  1,
		}, 1, func(r widget.DialogResult) {
			if r.Button == 0 {
				recycle()
			}
		})
		return
	}
	u.askDelete(l, len(paths), filepath.Base(paths[0]), func() {
		u.addJob(job.Spec{Kind: job.Delete, Sources: paths}, jobFollow{l: l})
	})
}

// askDelete asks in l whether to delete n entries permanently, the only one
// of them being name, and then calls yes.
func (u *Window) askDelete(l *app.Lister, n int, name string, yes func()) {
	text := i18n.N(n, "Permanently delete %d item?\nThis cannot be undone.", "Permanently delete %d items?\nThis cannot be undone.", n)
	if n == 1 {
		text = i18n.Tf("Permanently delete \"%s\"?\nThis cannot be undone.", name)
	}
	u.askTab(l, widget.Dialog{
		Title:   i18n.T("Delete permanently"),
		Text:    text,
		Buttons: []string{i18n.T("Delete"), i18n.T("Cancel")},
		Cancel:  1,
	}, 0, func(r widget.DialogResult) {
		if r.Button == 0 {
			yes()
		}
	})
}

// transfer copies or moves the selection of pane p into the folder of the
// other pane.
func (u *Window) transfer(p paneParts, move bool) {
	o := u.ws.Panes[1-p.idx].Lister()
	u.transferTo(targets(p.l), o.Path, move, p.l)
}

// transferTo copies or moves paths into the folder dest. The new entries
// are selected in a lister that shows dest.
func (u *Window) transferTo(paths []string, dest string, move bool, from *app.Lister) {
	if len(paths) == 0 || app.IsPseudo(dest) {
		return
	}
	u.addJob(job.Spec{Kind: transferKind(move), Sources: paths, Dest: dest}, jobFollow{l: u.visibleAt(dest), from: from, windowAsks: from == nil, dir: dest})
}

// transferAs copies or moves src to the path target (a new name, or a file
// to replace), like cp and mv with a target that is not a folder.
func (u *Window) transferAs(src, target string, move bool, from *app.Lister) {
	dir := filepath.Dir(target)
	u.addJob(job.Spec{Kind: transferKind(move), Sources: []string{src}, Dest: dir,
		Items: []job.Item{{Src: src, Dst: target}}}, jobFollow{l: u.visibleAt(dir), from: from, windowAsks: from == nil, dir: dir})
}

func transferKind(move bool) job.Kind {
	if move {
		return job.Move
	}
	return job.Copy
}

// visibleAt returns the visible lister showing folder dir (the results of a
// job there get selected in it), or nil.
func (u *Window) visibleAt(dir string) *app.Lister {
	var follow *app.Lister
	for i := range u.ws.Panes {
		if l := u.ws.Panes[i].Lister(); u.ws.Visible(i) && app.SamePath(l.Path, dir) {
			follow = l
		}
	}
	return follow
}

// newFoldersDialog asks for the names of one or more new folders (Ctrl+N).
func (u *Window) newFoldersDialog(l *app.Lister) {
	if app.IsPseudo(l.Path) {
		return
	}
	u.newFoldersAsk(l, l.Path, u.newFoldersMulti, i18n.T("New folder"), "")
}

// newFoldersAsk shows the new folders dialog for dest in mode multi, with
// text (selected) in the field and errMsg (may be empty) below it.
func (u *Window) newFoldersAsk(l *app.Lister, dest string, multi bool, text, errMsg string) {
	u.askInit(widget.Dialog{
		Title:     i18n.T("New folders"),
		Text:      newFoldersText(multi),
		Buttons:   []string{i18n.T("Create"), i18n.T("Cancel")},
		Cancel:    1,
		Option:    i18n.T("Multiple folders, one per line"),
		OptionKey: "M",
		Checked:   multi,
		OnOption:  u.newFoldersMode,
		Validate:  validateFolders,

		MarkBlanks: u.settings.Lister.MarksBlanks(),
	}, 0, func(r widget.DialogResult) {
		if r.Button != 0 {
			return
		}
		names := newFolderNames(r.Text, r.Checked)
		if len(names) == 0 {
			return
		}
		f := jobFollow{l: l, dir: dest, folders: names, foldersMulti: r.Checked}
		if r.Ctrl {
			f.enter = filepath.Join(dest, names[0])
		}
		u.addJob(job.Spec{Kind: job.Mkdir, Dest: dest, Names: names}, f)
	}, func() {
		u.dlg.SetMultiline(multi)
		u.dlg.SetInput(text, utf8.RuneCountInString(text))
		u.dlg.SetError(errMsg)
	})
}

// validateFolders checks the names of the new folders dialog before any is
// made: the first invalid one is selected and named in the message.
func validateFolders(d *widget.Dialog, r widget.DialogResult) string {
	lines := []string{r.Text}
	if r.Checked {
		lines = strings.Split(r.Text, "\n")
	}
	msg, bad, start := "", 0, 0
	for _, line := range lines {
		if n := cutLineBreak(line); !job.BlankName(n) {
			if err := folderNameError(n); err != nil {
				if bad == 0 {
					msg = i18n.ErrText(badName(n, err))
					end := start + utf8.RuneCountInString(line)
					d.SetCaret(end, start) // the line selected
				}
				bad++
			}
		}
		start += utf8.RuneCountInString(line) + 1
	}
	if bad > 1 {
		msg = andMore(msg, bad-1)
	}
	return msg
}

// andMore is the message msg about the first of several names; n are the
// others.
func andMore(msg string, n int) string { return i18n.Tf("%s (+%d more)", msg, n) }

// folderNameError checks each part of a name like a\b as the job will.
func folderNameError(name string) error {
	parts := strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == filepath.Separator })
	if len(parts) == 0 {
		return job.ValidName("")
	}
	for _, p := range parts {
		if err := job.ValidName(p); err != nil {
			return err
		}
	}
	return nil
}

// badName is err of folderNameError or job.ValidName with name in front in
// place of "invalid name".
func badName(name string, err error) error {
	if ne, ok := errors.AsType[job.NameError](err); ok && ne.Reason != nil {
		err = ne.Reason
	}
	return fmt.Errorf("%s: %w", quoteName(name), err)
}

// quoteName puts name in quotes for a message (%q would double the
// backslashes of a\b).
func quoteName(name string) string { return `"` + name + `"` }

// folderFailure is what newFoldersAsk shows again after the job: the names
// that failed and why (the first, with a count of the others); first is
// set if the first name asked for was not made.
type folderFailure struct {
	names []string
	msg   string
	first bool
}

// failedFolders matches the errors of a new folders job in dest to names:
// an error hits the name ending at its path or below it (the job goes
// through existing folders, so a path in error is no folder). Errors
// skipped in a question were seen: their names do not come back. ok is
// false if an error matches no name (the job window shows it then).
func failedFolders(dest string, names []string, errs []job.Error) (ff folderFailure, ok bool) {
	var failed []string
	for _, e := range errs {
		var hit []string
		for _, n := range names {
			if e.Path == n || filepath.IsAbs(e.Path) && job.Within(filepath.Join(dest, n), e.Path) {
				hit = append(hit, n)
			}
		}
		if len(hit) == 0 {
			if e.Asked {
				continue
			}
			return folderFailure{}, false
		}
		if slices.Contains(hit, names[0]) {
			ff.first = true
		}
		if e.Asked {
			continue
		}
		if ff.msg == "" {
			ff.msg = folderErrorText(dest, hit[0], e)
		}
		failed = append(failed, hit...)
	}
	for _, n := range names { // in the order asked for, each once
		if slices.Contains(failed, n) && !slices.Contains(ff.names, n) {
			ff.names = append(ff.names, n)
		}
	}
	if len(ff.names) > 1 {
		ff.msg = andMore(ff.msg, len(ff.names)-1)
	}
	return ff, true
}

// folderErrorText says why name could not be made in dest.
func folderErrorText(dest, name string, e job.Error) string {
	if !errors.Is(e.Err, fs.ErrExist) {
		return quoteName(name) + ": " + i18n.ErrText(e.Reason())
	}
	if app.SamePath(e.Path, filepath.Join(dest, name)) {
		return i18n.Tf("%s: a file of this name exists", quoteName(name))
	}
	in := e.Path
	if rel, err := filepath.Rel(dest, e.Path); err == nil {
		in = rel
	}
	return i18n.Tf("%s: the file %s is in the way", quoteName(name), quoteName(in))
}

// newFoldersText is the hint of the new folders dialog in one mode.
func newFoldersText(multi bool) string {
	if multi {
		return i18n.T("One name per line; a name like a\\b creates nested folders.\nShift+Enter creates them, Ctrl+Enter also opens the first.")
	}
	return i18n.T("A name like a\\b creates nested folders.\nCtrl+Enter creates it and opens it.")
}

// newFoldersMode follows the check box of the new folders dialog: the field
// takes one or several names. One line keeps only the first name: joining
// the lines would make a wrong one.
func (u *Window) newFoldersMode(d *widget.Dialog) {
	multi := d.OptionChecked()
	u.newFoldersMulti = multi
	d.Text = newFoldersText(multi)
	d.SetMultiline(multi)
	if text := d.InputText(); !multi && strings.Contains(text, "\n") {
		first := ""
		if names := newFolderNames(text, true); len(names) > 0 {
			first = names[0]
		}
		n := utf8.RuneCountInString(first)
		d.SetInput(first, n)
		d.SetCaret(n, n)
	} // else the text and its selection stay
}

// newFolderNames splits the text of the new folders dialog: one name per
// line with multi, else the whole text (";" is part of the name).
func newFolderNames(text string, multi bool) []string {
	lines := []string{text}
	if multi {
		lines = strings.Split(text, "\n")
	}
	var names []string
	for _, n := range lines {
		if n = cutLineBreak(n); !job.BlankName(n) {
			names = append(names, n)
		}
	}
	return names
}
