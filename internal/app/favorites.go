package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/vfs"
)

// FavoritesFile is the name of the favorites in the configuration directory.
const FavoritesFile = "favorites.json"

var favoritesMigrations = []config.Migration{
	func(map[string]any) error { return nil },
}

// Favorite is a folder the user marked, with its display name and icon.
type Favorite struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// Icon is the chosen icon: "" for the folder's own icon, IconTabler
	// followed by the name of a built-in icon, or an icon inside a file
	// (see FileIcon).
	Icon string `json:"icon,omitempty"`
}

// IconTabler prefixes a built-in (Tabler) icon in Favorite.Icon.
const IconTabler = "tabler:"

// systemRootVar stands for the Windows folder in stored icon paths, so
// favorites.json fits other machines.
const systemRootVar = "%SystemRoot%"

// FileIcon formats icon index (counted from 0) of file for Favorite.Icon:
// "<file>,<index>", with a file in the Windows folder relative to
// %SystemRoot%.
func FileIcon(file string, index int) string {
	return fileIcon(file, index, os.Getenv("SystemRoot"))
}

// ParseFileIcon returns the file (%SystemRoot% expanded) and index of a
// file icon in Favorite.Icon; ok is false for other icons.
func ParseFileIcon(icon string) (file string, index int, ok bool) {
	return parseFileIcon(icon, os.Getenv("SystemRoot"))
}

func fileIcon(file string, index int, root string) string {
	if rel, ok := underRoot(file, root); ok {
		file = systemRootVar + rel
	}
	return file + "," + strconv.Itoa(index)
}

func parseFileIcon(icon, root string) (string, int, bool) {
	if strings.HasPrefix(icon, IconTabler) {
		return "", 0, false
	}
	i := strings.LastIndexByte(icon, ',')
	if i <= 0 {
		return "", 0, false
	}
	index, err := strconv.Atoi(icon[i+1:])
	if err != nil || index < 0 {
		return "", 0, false
	}
	file := icon[:i]
	if len(file) >= len(systemRootVar) && strings.EqualFold(file[:len(systemRootVar)], systemRootVar) {
		root = strings.TrimRight(root, `\/`)
		if root == "" {
			return "", 0, false
		}
		file = root + file[len(systemRootVar):]
	}
	return file, index, true
}

// underRoot returns the rest of file after folder root (starting with the
// separator) if file is inside it, comparing case-insensitively.
func underRoot(file, root string) (string, bool) {
	root = strings.TrimRight(root, `\/`)
	if root == "" || len(file) <= len(root) || !strings.EqualFold(file[:len(root)], root) {
		return "", false
	}
	if c := file[len(root)]; c != '\\' && c != '/' {
		return "", false
	}
	return file[len(root):], true
}

// Favorites is the user's list of favorite folders. It belongs to the UI
// goroutine; every change is saved in the background.
type Favorites struct {
	Items []Favorite

	// OnChange is called after every change (the tree rebuilds).
	OnChange func()

	persist bool
	mu      sync.Mutex // serializes saves
	next    *favoritesFile
	saving  sync.WaitGroup
}

type favoritesFile struct {
	Version int        `json:"version"`
	Items   []Favorite `json:"items"`
}

// LoadFavorites reads favorites.json; changes are saved back. A missing
// file gives an empty list. A file that cannot be read gives an empty list
// that is not saved, so the file is not overwritten.
func LoadFavorites() (*Favorites, error) {
	f := &Favorites{}
	var ff favoritesFile
	err := config.Load(FavoritesFile, &ff, favoritesMigrations)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return f, err
	}
	f.persist = true
	for _, it := range ff.Items {
		it.Path = normalize(it.Path)
		if it.Name == "" {
			it.Name = FavoriteName(it.Path)
		}
		f.Items = append(f.Items, it)
	}
	return f, nil
}

// FavoriteName is the default name of a favorite: the folder name, the
// drive (`C:`) or the share or server name.
func FavoriteName(path string) string {
	if path == ThisPC {
		return "This PC"
	}
	if n := VirtualName(path); n != "" {
		return n
	}
	if server, share, ok := vfs.SplitUNC(path); ok {
		if parent, _ := parentOf(path); parent == ThisPC {
			return server
		} else if parent == `\\`+server {
			return share
		}
	}
	if vol := filepath.VolumeName(path); vol != "" && len(path) <= len(vol)+1 {
		return vol
	}
	return filepath.Base(path)
}

// Index returns the position of path in the list, or -1.
func (f *Favorites) Index(path string) int {
	return slices.IndexFunc(f.Items, func(it Favorite) bool { return samePath(it.Path, path) })
}

// Add appends path unless it is already a favorite.
func (f *Favorites) Add(path string) bool {
	path = normalize(path)
	if f.Index(path) >= 0 {
		return false
	}
	f.Items = append(f.Items, Favorite{Name: FavoriteName(path), Path: path})
	f.changed()
	return true
}

// Remove deletes item i.
func (f *Favorites) Remove(i int) {
	if i < 0 || i >= len(f.Items) {
		return
	}
	f.Items = slices.Delete(f.Items, i, i+1)
	f.changed()
}

// Rename sets the display name of item i; an empty name restores the
// default.
func (f *Favorites) Rename(i int, name string) {
	if i < 0 || i >= len(f.Items) {
		return
	}
	if name == "" {
		name = FavoriteName(f.Items[i].Path)
	}
	if f.Items[i].Name == name {
		return
	}
	f.Items[i].Name = name
	f.changed()
}

// FavoriteError is why a favorite cannot be changed, said as is to the
// user.
type FavoriteError string

func (e FavoriteError) Error() string { return string(e) }

const (
	ErrFavoriteNoPath   FavoriteError = "Enter a folder."
	ErrFavoriteRelative FavoriteError = "Enter a full path."
)

// CheckPath returns path as typed in the form it is stored: it is
// normalized and must be a full path (drive, UNC, "This PC" or a virtual
// location) and no favorite but item except (-1 for a new one); blank is
// refused (not ThisPC).
func (f *Favorites) CheckPath(path string, except int) (string, error) {
	if strings.Trim(strings.Trim(path, `"`), " \t\r\n") == "" {
		return "", ErrFavoriteNoPath
	}
	path = normalize(strings.TrimRight(path, " \t\r\n"))
	if !IsPseudo(path) && !isUNC(path) && !filepath.IsAbs(path) {
		return "", ErrFavoriteRelative
	}
	if j := f.Index(path); j >= 0 && j != except {
		return "", FavoriteError(f.Items[j].Name + " is already a favorite.")
	}
	return path, nil
}

// SetPath points item i at another folder, path as typed (CheckPath). A
// default name follows the new folder; a chosen one stays.
func (f *Favorites) SetPath(i int, path string) error {
	if i < 0 || i >= len(f.Items) {
		return nil
	}
	path, err := f.CheckPath(path, i)
	if err != nil {
		return err
	}
	it := &f.Items[i]
	if it.Path == path {
		return nil
	}
	if it.Name == FavoriteName(it.Path) {
		it.Name = FavoriteName(path)
	}
	it.Path = path
	f.changed()
	return nil
}

// Insert adds fav at position i (clamped to the list), its path as typed
// (CheckPath); a blank name is the folder's.
func (f *Favorites) Insert(i int, fav Favorite) error {
	path, err := f.CheckPath(fav.Path, -1)
	if err != nil {
		return err
	}
	fav.Path = path
	if fav.Name = strings.TrimSpace(fav.Name); fav.Name == "" {
		fav.Name = FavoriteName(path)
	}
	f.Items = slices.Insert(f.Items, min(max(i, 0), len(f.Items)), fav)
	f.changed()
	return nil
}

// SetIcon sets the icon of item i (see Favorite.Icon); "" restores the
// folder's own icon.
func (f *Favorites) SetIcon(i int, icon string) {
	if i < 0 || i >= len(f.Items) || f.Items[i].Icon == icon {
		return
	}
	f.Items[i].Icon = icon
	f.changed()
}

// Move moves item from to position to.
func (f *Favorites) Move(from, to int) {
	if from == to || from < 0 || to < 0 || from >= len(f.Items) || to >= len(f.Items) {
		return
	}
	it := f.Items[from]
	f.Items = slices.Delete(f.Items, from, from+1)
	f.Items = slices.Insert(f.Items, to, it)
	f.changed()
}

func (f *Favorites) changed() {
	if f.OnChange != nil {
		f.OnChange()
	}
	if !f.persist {
		return
	}
	ff := favoritesFile{Version: len(favoritesMigrations), Items: slices.Clone(f.Items)}
	f.mu.Lock()
	f.next = &ff
	f.mu.Unlock()
	f.saving.Add(1)
	go func() {
		defer f.saving.Done()
		f.mu.Lock()
		defer f.mu.Unlock()
		n := f.next // the latest state; later goroutines find nil
		f.next = nil
		if n == nil {
			return
		}
		if err := config.Save(FavoritesFile, n); err != nil {
			dlog.Errorf("favorites: %v", err)
		}
	}()
}

// Wait blocks until all changes are saved.
func (f *Favorites) Wait() { f.saving.Wait() }
