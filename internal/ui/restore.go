package ui

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// binItems returns the entries of the recycle bin a command of c works on,
// as their $R paths: the entries its menu was opened for, else the
// selection or the entry under the cursor (targets gives none inside it).
// Elsewhere these are files without a record, which restoreItems drops.
func binItems(c *cmdCtx) []string {
	l := c.p.l
	if c.tree {
		return nil
	}
	if c.items != nil {
		return c.items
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

// hasBinItems reports whether binItems has any with ok (nil: any), without
// collecting the selection: it is asked in every frame (Enabled).
func hasBinItems(c *cmdCtx, ok func(e *vfs.Entry) bool) bool {
	l := c.p.l
	switch {
	case c.tree:
		return false
	case c.items == nil:
		return l.HasTargetWith(ok)
	case ok == nil:
		return len(c.items) > 0
	}
	return slices.ContainsFunc(l.IndexesOf(c.items), func(i int) bool { return i >= 0 && ok(l.Entry(i)) })
}

// restoreItems returns what Restore moves back: each of paths still
// listed in l with its original place ($I record), to that place. Only
// the list is read, not the disk.
func restoreItems(l *app.Lister, paths []string) []job.Item {
	var items []job.Item
	for k, i := range l.IndexesOf(paths) {
		if i < 0 || !hasOrigin(l.Entry(i)) {
			continue
		}
		e := l.Entry(i)
		items = append(items, job.Item{Src: paths[k], Dst: filepath.Join(e.Ext.Origin, e.DisplayName())})
	}
	return items
}

// hasOrigin reports whether e is an entry of the recycle bin whose original
// place is known ($I record): restoreItems moves it back.
func hasOrigin(e *vfs.Entry) bool { return e.Ext != nil && e.Ext.Origin != "" }

// isBinItem reports whether e is an entry of the recycle bin (restoreInto).
func isBinItem(e *vfs.Entry) bool { return e.Ext != nil }

// restoreInto returns what a restore into folder dir moves: each of paths
// still listed in l as an entry of the recycle bin, to dir by the name it
// had (with dir "" the name alone). An entry without a record goes too, by
// its $R name. Only the list is read, not the disk.
func restoreInto(l *app.Lister, paths []string, dir string) []job.Item {
	var items []job.Item
	for k, i := range l.IndexesOf(paths) {
		if i < 0 || !isBinItem(l.Entry(i)) {
			continue // gone or not in the recycle bin
		}
		items = append(items, job.Item{Src: paths[k], Dst: filepath.Join(dir, l.Entry(i).DisplayName())})
	}
	return items
}

// restoreTo restores items into folder dir; what came back is selected
// there if a visible lister shows it, as after Copy and Move.
func (u *Window) restoreTo(items []job.Item, dir string, from *app.Lister) {
	if len(items) == 0 || app.IsPseudo(dir) || !filepath.IsAbs(dir) {
		return
	}
	for _, it := range items {
		if !filepath.IsAbs(it.Dst) {
			return // never into the working directory
		}
	}
	u.addJob(job.RestoreSpec(items), jobFollow{l: u.visibleAt(dir), from: from, windowAsks: from == nil, dir: dir})
}

// binDeleteItems returns the entries of the recycle bin Delete removes
// there ($R paths, see binItems); nil outside the bin, with explicit
// FILES, or if there are none.
func binDeleteItems(c *cmdCtx, a command.Args) []string {
	if len(a.Values("FILES")) > 0 || c.p.l.Path != app.RecycleBin {
		return nil
	}
	if paths := binItems(c); len(paths) > 0 {
		return paths
	}
	return nil
}

// removeFromBin deletes the recycle bin items paths of l permanently,
// with their records, after asking; the question names them as shown.
func (u *Window) removeFromBin(l *app.Lister, paths []string) {
	name := filepath.Base(paths[0])
	if i := l.IndexOf(paths[0]); i >= 0 {
		name = l.Entry(i).DisplayName()
	}
	u.askDelete(l, len(paths), name, func() {
		u.addJob(job.Spec{Kind: job.Delete, Sources: paths, Bin: true}, jobFollow{l: l})
	})
}

// emptyBin deletes everything in the recycle bin permanently, after
// asking (Cancel is the default). It reads the bin itself, off the UI
// thread: a filter in a tab there does not limit it. The question shows in
// the tab of the command.
func (u *Window) emptyBin(c *cmdCtx) error {
	list, l := binSource(u), c.p.l
	return c.laterWait(func() (func() error, error) {
		paths, err := list(context.Background())
		if err != nil {
			return nil, err
		}
		return func() error {
			u.askEmptyBin(l, paths)
			return nil
		}, nil
	})
}

// askEmptyBin is the question of emptyBin about the items paths, all there
// are.
func (u *Window) askEmptyBin(l *app.Lister, paths []string) {
	if len(paths) == 0 {
		u.showError(i18n.T("Empty recycle bin"), i18n.T("The recycle bin is already empty."))
		return
	}
	text := i18n.T("Permanently delete the item in the recycle bin?\nThis cannot be undone.")
	if n := len(paths); n > 1 {
		text = i18n.N(n, "Permanently delete %d item in the recycle bin?\nThis cannot be undone.",
			"Permanently delete all %d items in the recycle bin?\nThis cannot be undone.", n)
	}
	u.askTab(l, widget.Dialog{
		Title:   i18n.T("Empty recycle bin"),
		Text:    text,
		Buttons: []string{i18n.T("Delete"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(r widget.DialogResult) {
		if r.Button == 0 {
			u.addJob(job.Spec{Kind: job.Delete, Sources: paths, Bin: true}, jobFollow{from: l})
		}
	})
}
