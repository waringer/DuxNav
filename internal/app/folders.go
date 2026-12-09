package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Folder is a subfolder found by ListFolders.
type Folder struct {
	Name string // display name (drives: "Data (F:)")
	Path string
	Attr vfs.Attr // attributes of the listed folder (for its icon)
	Mod  int64    // modification time, Unix seconds
	File bool     // a file (ListFolderFiles), not a folder
}

// JoinChild returns the location of child name in dir: a drive root in
// This PC, a share below a server, else a path below dir.
func JoinChild(dir, name string) string {
	if IsPseudo(dir) {
		return name
	}
	if server, share, ok := vfs.SplitUNC(dir); ok && share == "" {
		return `\\` + server + `\` + name
	}
	return filepath.Join(dir, name)
}

// ListFolders returns the subfolders of dir, sorted naturally; hidden and
// system folders only as vis allows. In This PC it lists the drives. It
// blocks, possibly long on network paths: call it in the background.
func ListFolders(ctx context.Context, p vfs.Provider, dir string, vis Visibility) ([]Folder, error) {
	return ListFolderFiles(ctx, p, dir, vis, nil)
}

// AllFiles as exts of ListFolderFiles returns all files.
var AllFiles = []string{"*"}

// ListFolderFiles is ListFolders that also returns the files whose
// extension is one of exts (lower case, with the dot), after the folders;
// all files for AllFiles.
func ListFolderFiles(ctx context.Context, p vfs.Provider, dir string, vis Visibility, exts []string) ([]Folder, error) {
	all := slices.Contains(exts, "*")
	if dir == ThisPC {
		var out []Folder
		for _, d := range platform.Drives() {
			out = append(out, Folder{Name: d.DisplayName(), Path: d.Root})
		}
		return out, nil
	}
	var out []Folder
	err := p.List(ctx, dir, func(es []vfs.Entry) {
		for _, e := range es {
			if !vis.Shows(&e) {
				continue
			}
			file := !e.IsDir()
			if file && !all && !slices.Contains(exts, strings.ToLower(filepath.Ext(e.Name))) {
				continue
			}
			out = append(out, Folder{Name: e.Name, Path: JoinChild(dir, e.Name), Attr: e.Attr, Mod: e.ModTime, File: file})
		}
	})
	slices.SortFunc(out, func(a, b Folder) int {
		if a.File != b.File {
			if a.File {
				return 1
			}
			return -1
		}
		if a.File { // like the list: name without extension first
			return compareByKey(a.Name, b.Name, EntryKey(&vfs.Entry{Name: a.Name}).s, EntryKey(&vfs.Entry{Name: b.Name}).s)
		}
		return CompareNames(a.Name, b.Name)
	})
	return out, err
}
