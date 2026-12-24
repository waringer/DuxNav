package ui

import (
	"path/filepath"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// cutSet are the paths we put on the clipboard with Cut: their icons are
// drawn faded until the clipboard changes (pasted, replaced by us or by
// another program).
type cutSet struct {
	seq   uint32
	paths map[string]struct{}
}

// cutKey makes paths comparable (see app.SamePath).
func cutKey(path string) string { return winpath.Key(filepath.Clean(path)) }

// set remembers paths as cut; seq is the clipboard's sequence number right
// after writing them.
func (c *cutSet) set(paths []string, seq uint32) {
	c.seq = seq
	c.paths = make(map[string]struct{}, len(paths))
	for _, p := range paths {
		c.paths[cutKey(p)] = struct{}{}
	}
}

func (c *cutSet) clear() { c.paths = nil }

// has reports whether path is cut and still on the clipboard.
func (c *cutSet) has(path string) bool {
	if len(c.paths) == 0 {
		return false
	}
	if osClip.Sequence() != c.seq {
		c.clear()
		return false
	}
	_, ok := c.paths[cutKey(path)]
	return ok
}

// clipKinds tells what paths put on the clipboard are, as far as the lister
// knew it: all folders, all files, or (both false) mixed or not known.
type clipKinds struct{ folders, files bool }

// clipOwn remembers what our own last copy or cut put on the clipboard, so
// that menus need not read the clipboard.
type clipOwn struct {
	seq   uint32 // the clipboard's sequence number right after writing
	set   bool
	kinds clipKinds
}

// current returns what the clipboard holds if it still is our own copy;
// the zero value (nothing known) otherwise.
func (c *clipOwn) current() clipKinds {
	if !c.set || osClip.Sequence() != c.seq {
		return clipKinds{}
	}
	return c.kinds
}

// onlyFolders reports whether the clipboard holds only folders we put
// there; false if it holds something else or we do not know.
func (c *clipOwn) onlyFolders() bool { return c.current().folders }

// onlyFiles reports whether the clipboard holds only files we put there.
func (c *clipOwn) onlyFiles() bool { return c.current().files }

// knownKinds tells whether all paths are folders or all are files as far as
// the lister l (or the folder tree, tree: folders) knows them, without
// touching the disk.
func knownKinds(l *app.Lister, tree bool, paths []string) clipKinds {
	if len(paths) == 0 {
		return clipKinds{}
	}
	if tree {
		return clipKinds{folders: true}
	}
	names := paths
	if !app.IsPseudo(l.Path) {
		names = make([]string, len(paths))
		for k, p := range paths {
			names[k] = filepath.Base(p)
		}
	}
	k := clipKinds{folders: true, files: true}
	for n, i := range l.IndexesOf(names) {
		if i < 0 || !app.SamePath(l.Join(names[n]), paths[n]) {
			return clipKinds{}
		}
		if l.Entry(i).IsDir() {
			k.files = false
		} else {
			k.folders = false
		}
	}
	return k
}
