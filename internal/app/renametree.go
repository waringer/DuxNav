package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/vfs"
)

// RenameTreeResult is what RenameTree found.
type RenameTreeResult struct {
	// Items are the files to rename, in order: the selected files, then the
	// files of each selected folder tree (rename.Item.Folder is set).
	Items []rename.Item
	// Existing are all names in each folder, hidden ones included, keyed by
	// the folder relative to base ("" for base).
	Existing map[string][]string
	// Unreadable are the folders that could not be listed, relative to base.
	Unreadable []string
}

// RenameTree collects the files to rename recursively: targets are the
// selected entries of base. Selected files are taken as they are; selected
// folders are walked depth first (in each folder its files, then its
// subfolders, both by name) and only their files are taken, never folders.
// Links are not followed. Hidden and system files and folders below the
// selection are taken or walked only as far as vis shows them, but are
// among the existing names. baseNames are the names in base (the lister
// knows them). progress, if not nil, gets the number of items found so far
// after each folder. It touches the disk: never call it on the UI
// goroutine. A cancelled ctx stops the walk; the result is then incomplete.
func RenameTree(ctx context.Context, p vfs.Provider, base string, baseNames []string, targets []vfs.Entry, vis Visibility, progress func(items int)) RenameTreeResult {
	w := renameWalk{ctx: ctx, p: p, base: base, vis: vis, progress: progress}
	w.Existing = map[string][]string{"": baseNames}
	parent := filepath.Base(base)
	var folders []string
	for _, e := range targets {
		switch {
		case e.Attr&vfs.AttrLink != 0 && e.IsDir():
		case e.IsDir():
			folders = append(folders, e.Name)
		default:
			w.Items = append(w.Items, renameTreeItem(&e, parent, ""))
		}
	}
	for _, f := range folders {
		w.visit(f)
	}
	return w.RenameTreeResult
}

// RenameTreeHits is RenameTree for hits of a search that starts at base: a
// file or folder that also lies in another selected folder is taken once,
// with that folder. The names in the folders of the other files are read
// too; files in folders that cannot be read are left out.
func RenameTreeHits(ctx context.Context, p vfs.Provider, base string, hits []vfs.Entry, vis Visibility, progress func(items int)) RenameTreeResult {
	w := renameWalk{ctx: ctx, p: p, base: base, vis: vis, progress: progress}
	w.Existing = map[string][]string{}
	var files []rename.Item
	var folders []string
	for i := range hits {
		e := &hits[i]
		folder := Origin(e)
		rel := filepath.Join(folder, e.DisplayName())
		switch {
		case e.Attr&vfs.AttrLink != 0 && e.IsDir():
		case e.IsDir():
			folders = append(folders, rel)
		default:
			files = append(files, renameTreeItem(e, filepath.Base(filepath.Dir(filepath.Join(base, rel))), folder))
		}
	}
	// The outer folders first, so that the files come in the order of their
	// walk; a folder in one of them is walked then only if vis hides it there.
	outer := func(f string) bool {
		return !slices.ContainsFunc(folders, func(o string) bool {
			return strings.HasPrefix(f, o+string(filepath.Separator))
		})
	}
	for _, first := range []bool{true, false} {
		for _, f := range folders {
			if outer(f) == first {
				w.visit(f)
			}
		}
	}

	type place struct{ folder, name string }
	walked := make(map[place]bool, len(w.Items))
	for _, it := range w.Items {
		walked[place{it.Folder, it.Name}] = true
	}
	files = slices.DeleteFunc(files, func(it rename.Item) bool { return walked[place{it.Folder, it.Name}] })
	for _, it := range files {
		w.names(it.Folder)
	}
	files = slices.DeleteFunc(files, func(it rename.Item) bool { return slices.Contains(w.Unreadable, it.Folder) })
	w.Items = append(files, w.Items...)
	return w.RenameTreeResult
}

// renameWalk is a walk of RenameTree with its result so far.
type renameWalk struct {
	RenameTreeResult
	ctx      context.Context
	p        vfs.Provider
	base     string
	vis      Visibility
	progress func(items int)
}

// list lists the folder rel: its names go to Existing, and each gets its
// entries. A folder already listed is not listed again. It reports whether
// the folder was listed; one that cannot be goes to Unreadable.
func (w *renameWalk) list(rel string, each func(*vfs.Entry)) bool {
	if _, ok := w.Existing[rel]; ok || w.ctx.Err() != nil || slices.Contains(w.Unreadable, rel) {
		return false
	}
	var names []string
	err := w.p.List(w.ctx, filepath.Join(w.base, rel), func(b []vfs.Entry) {
		for i := range b {
			names = append(names, b[i].Name)
			each(&b[i])
		}
	})
	switch {
	case w.ctx.Err() != nil:
		return false
	case err != nil:
		w.Unreadable = append(w.Unreadable, rel)
		return false
	}
	w.Existing[rel] = names
	return true
}

// names lists the names in the folder rel.
func (w *renameWalk) names(rel string) { w.list(rel, func(*vfs.Entry) {}) }

// visit takes the files in and below the folder rel.
func (w *renameWalk) visit(rel string) {
	var files, subs []vfs.Entry
	ok := w.list(rel, func(e *vfs.Entry) {
		switch {
		case e.Attr&vfs.AttrLink != 0:
		case !w.vis.Shows(e):
		case e.IsDir():
			subs = append(subs, *e)
		default:
			files = append(files, *e)
		}
	})
	if !ok {
		return
	}
	byName := func(a, b vfs.Entry) int { return CompareNames(a.Name, b.Name) }
	slices.SortFunc(files, byName)
	slices.SortFunc(subs, byName)
	parent := filepath.Base(rel)
	for i := range files {
		w.Items = append(w.Items, renameTreeItem(&files[i], parent, rel))
	}
	if w.progress != nil {
		w.progress(len(w.Items))
	}
	for _, s := range subs {
		w.visit(filepath.Join(rel, s.Name))
	}
}

func renameTreeItem(e *vfs.Entry, parent, folder string) rename.Item {
	return rename.Item{
		Name:    e.DisplayName(),
		Size:    e.Size,
		ModTime: time.Unix(e.ModTime, 0),
		Parent:  parent,
		Folder:  folder,
	}
}

// FolderNames lists folders, given relative to base ("" for base): all
// names in each, hidden ones included, as RenameTreeResult.Existing, and
// the folders that could not be listed, in order. It touches the disk:
// never call it on the UI goroutine. A cancelled ctx stops it; the result
// is then incomplete.
func FolderNames(ctx context.Context, p vfs.Provider, base string, folders []string) (existing map[string][]string, unreadable []string) {
	w := renameWalk{ctx: ctx, p: p, base: base}
	w.Existing = make(map[string][]string, len(folders))
	for _, f := range folders {
		w.names(f)
	}
	return w.Existing, w.Unreadable
}
