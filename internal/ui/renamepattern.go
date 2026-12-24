package ui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/vfs"
)

// maxConflictRows is the number of conflicting rows an error lists.
const maxConflictRows = 10

var errNothingToRename = errors.New("nothing to rename: every name stays as it is")

// renameByPattern renames the targets of the lister (the selection, else
// the entry under the cursor) by the rename pattern src, as one bulk rename
// job. The names come from the lister, not the disk, except those in the
// folders of search hits; a syntax error or a conflict is returned and
// nothing is renamed.
func (c *cmdCtx) renameByPattern(src string) error {
	p, err := patternPipeline(src)
	if err != nil {
		return err
	}
	return c.renameByPipeline(p)
}

// patternPipeline is the pipeline of the rename pattern src.
func patternPipeline(src string) (rename.Pipeline, error) {
	p, err := rename.NewPattern(src)
	if err != nil {
		return nil, fmt.Errorf("pattern %s", err)
	}
	return rename.Pipeline{p}, nil
}

// renameByPipeline renames the targets of the lister by p as one bulk
// rename job; a conflict is returned and nothing is renamed. The names are
// computed in the background: with very many it takes a while.
func (c *cmdCtx) renameByPipeline(p rename.Pipeline) error {
	u, l := c.u, c.p.l
	if app.IsSearch(l.Path) {
		return c.renameHits(p)
	}
	dir, items, names := l.Path, renameItems(l), l.AllNames()
	return c.later(func() (func() error, error) {
		rows := p.Preview(items, names)
		return func() error {
			if l.Path != dir {
				return errors.New("the list changed while the new names were computed, nothing was renamed")
			}
			return u.renameRows(l, rows)
		}, nil
	})
}

// renameRows starts the bulk rename of rows unless names conflict.
func (u *Window) renameRows(l *app.Lister, rows []rename.Row) error {
	if n := rename.Blocking(rows); n > 0 {
		return conflictError(rows, n)
	}
	return u.startBulkRename(l, rows, nil)
}

// renameHits is renameByPipeline for search hits, counted in the order of
// the list across their folders. The names in those folders are read in
// the background; if one cannot be read, or l shows something else by
// then, nothing is renamed.
func (c *cmdCtx) renameHits(p rename.Pipeline) error {
	u, l := c.u, c.p.l
	items := renameItems(l)
	dir, base, fs, folders := l.Path, renameBase(l.Path), l.Provider(), itemFolders(items)
	return c.later(func() (func() error, error) {
		existing, unreadable := app.FolderNames(context.Background(), fs, base, folders)
		if len(unreadable) > 0 {
			return nil, unreadableError(unreadable)
		}
		return func() error {
			if l.Path != dir {
				return errors.New("the list changed while the folders of the hits were read, nothing was renamed")
			}
			return u.renameRows(l, p.PreviewFolders(items, existing))
		}, nil
	})
}

// itemFolders are the folders of items, each as often as items lie in it.
func itemFolders(items []rename.Item) []string {
	folders := make([]string, len(items))
	for i, it := range items {
		folders[i] = it.Folder
	}
	return folders
}

// renameBase is the folder Item.Folder is relative to in a lister at dir:
// dir, or where its search starts.
func renameBase(dir string) string {
	if q, err := app.ParseSearchPath(dir); err == nil {
		return q.From
	}
	return dir
}

// renameTree renames by p like renameByPipeline, but the selected folders
// stand for the files in them and in their subfolders (app.RenameTree);
// the folders keep their names, and each folder counts on its own. Without
// selected folders it is renameByPipeline. The subfolders are read in the
// background; if one cannot be read, or l shows something else by then,
// nothing is renamed.
func (c *cmdCtx) renameTree(p rename.Pipeline) error {
	u, l := c.u, c.p.l
	tg := listerEntries(l, renameItems(l))
	if !slices.ContainsFunc(tg, func(e vfs.Entry) bool { return e.IsDir() }) {
		return c.renameByPipeline(p)
	}
	dir := l.Path
	read := renameTreeReader(l, dir, l.AllNames(), tg)
	return c.later(func() (func() error, error) {
		res := read(context.Background(), nil)
		if len(res.Unreadable) > 0 {
			return nil, unreadableError(res.Unreadable)
		}
		return func() error {
			if l.Path != dir {
				return errors.New("the list changed while the subfolders were read, nothing was renamed")
			}
			if len(res.Items) == 0 {
				return errors.New("nothing to rename: there are no files in the selected folders")
			}
			return u.renameRows(l, p.PreviewTree(res.Items, res.Existing))
		}, nil
	})
}

// renameTreeReader returns the reading of the files of targets, entries of
// l at dir, and of the files below them (app.RenameTree or
// app.RenameTreeHits), for a goroutine. names are those in dir (not for
// hits).
func renameTreeReader(l *app.Lister, dir string, names []string, targets []vfs.Entry) func(ctx context.Context, progress func(int)) app.RenameTreeResult {
	base, vis, fs, search := renameBase(dir), l.Visibility(), l.Provider(), app.IsSearch(dir)
	return func(ctx context.Context, progress func(int)) app.RenameTreeResult {
		if search {
			return app.RenameTreeHits(ctx, fs, base, targets, vis, progress)
		}
		return app.RenameTree(ctx, fs, base, names, targets, vis, progress)
	}
}

// listerEntries returns the entries of l that are items (copies, for a
// goroutine); those no longer in l are left out.
func listerEntries(l *app.Lister, items []rename.Item) []vfs.Entry {
	base, search := renameBase(l.Path), app.IsSearch(l.Path)
	names := make([]string, len(items))
	for k, it := range items {
		names[k] = it.Name
		if search { // hits are named by their path
			names[k] = filepath.Join(base, it.Folder, it.Name)
		}
	}
	var out []vfs.Entry
	for _, i := range l.IndexesOf(names) {
		if i >= 0 {
			out = append(out, *l.Entry(i))
		}
	}
	return out
}

// unreadableError lists the first of the folders that could not be read.
func unreadableError(dirs []string) error {
	var b strings.Builder
	if len(dirs) == 1 {
		b.WriteString("1 folder could not be read, nothing was renamed:")
	} else {
		fmt.Fprintf(&b, "%d folders could not be read, nothing was renamed:", len(dirs))
	}
	for i, d := range dirs {
		if i == maxConflictRows {
			fmt.Fprintf(&b, "\n… and %d more", len(dirs)-i)
			break
		}
		b.WriteString("\n" + d)
	}
	return errors.New(b.String())
}

// renameItems returns the targets of l (the selection, else the entry under
// the cursor) as items of a rename, in the order of the list. They come
// from the lister, not the disk. Search hits have the folder they lie in.
func renameItems(l *app.Lister) []rename.Item {
	paths := targets(l)
	search := app.IsSearch(l.Path)
	names := paths // hits are named by their path
	if !search {
		names = make([]string, len(paths))
		for k, path := range paths {
			names[k] = filepath.Base(path)
		}
	}
	items := make([]rename.Item, 0, len(paths))
	for k, i := range l.IndexesOf(names) {
		if i < 0 {
			continue
		}
		path := paths[k]
		e := l.Entry(i)
		it := rename.Item{
			Name:    e.DisplayName(),
			Dir:     e.IsDir(),
			Size:    e.Size,
			ModTime: time.Unix(e.ModTime, 0),
			Parent:  filepath.Base(filepath.Dir(path)),
		}
		if search {
			it.Folder = app.Origin(e)
		}
		items = append(items, it)
	}
	return items
}

// startBulkRename starts the bulk rename job of the rows of a preview
// without blocking issues, below renameBase; unchanged rows are left
// out. ret, if not nil, brings the rename panel back when the job is
// rolled back.
func (u *Window) startBulkRename(l *app.Lister, rows []rename.Row, ret *renameReturn) error {
	base := renameBase(l.Path)
	s := job.Spec{Kind: job.BulkRename, Dest: base}
	for _, r := range rows {
		if r.Issue == rename.Unchanged {
			continue
		}
		s.Sources = append(s.Sources, filepath.Join(base, r.Folder, r.Old))
		s.Names = append(s.Names, r.New)
	}
	if len(s.Sources) == 0 {
		return errNothingToRename
	}
	u.addJob(s, jobFollow{l: l, dir: l.Path, renamePanel: ret})
	return nil
}

// renameHints are the completions of a rename pattern in the command bar.
func renameHints() []command.Candidate {
	out := make([]command.Candidate, len(rename.Hints))
	for i, h := range rename.Hints {
		out[i] = command.Candidate{Text: h.Text, Label: h.Label}
	}
	return out
}

// conflictError lists the first rows of rows that block the rename; n is
// their number.
func conflictError(rows []rename.Row, n int) error {
	var b strings.Builder
	if n == 1 {
		b.WriteString("1 name conflicts, nothing was renamed:")
	} else {
		fmt.Fprintf(&b, "%d names conflict, nothing was renamed:", n)
	}
	shown := 0
	for _, r := range rows {
		if !r.Issue.Blocks() {
			continue
		}
		if shown == maxConflictRows {
			fmt.Fprintf(&b, "\n… and %d more", n-shown)
			break
		}
		fmt.Fprintf(&b, "\n%s → %s: %s", filepath.Join(r.Folder, r.Old), r.New, r.Detail)
		shown++
	}
	return errors.New(b.String())
}
