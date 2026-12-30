package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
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
const IconTabler = "tabler:" //i18n:skip a prefix in the file

// systemRootVar stands for the Windows folder in stored icon paths, so
// favorites.json fits other machines.
const systemRootVar = "%SystemRoot%" //i18n:skip the variable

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

	// Err is why favorites.json cannot be read, nil if it can. Until it can
	// be read again (Apply) the favorites cannot be changed: saving them
	// would write over the file.
	Err error

	// OnChange is called after every change, before it is saved (the tree
	// rebuilds); if it sets Err, the change is not saved.
	OnChange func()

	// OnMove is called for each item whose folder was moved or renamed
	// (MovedInOrder, MovedAll), before OnChange: item i was at from and is at
	// to now.
	OnMove func(i int, from, to string)

	// OnSaveError is called on the saving goroutine when favorites.json
	// cannot be written; the change stays in Items.
	OnSaveError func(error)

	persist bool
	own     OwnDocs    // the documents last saved (Own)
	mu      sync.Mutex // guards next and busy; never held while writing
	next    *favoritesFile
	busy    bool
	saving  sync.WaitGroup
}

type favoritesFile struct {
	Version int        `json:"version"`
	Items   []Favorite `json:"items"`
}

// favoritesSave writes favorites.json; a variable for tests.
var favoritesSave = config.Save

// key returns ff as FavoritesRead.key.
func (ff favoritesFile) key() string {
	data, err := json.Marshal(ff)
	if err != nil {
		return ""
	}
	var doc map[string]any
	if json.Unmarshal(data, &doc) != nil {
		return ""
	}
	return DocKey(doc)
}

// FavoritesRead is favorites.json as read (ReadFavorites).
type FavoritesRead struct {
	Exists bool
	Err    error // the file exists but cannot be used
	items  []Favorite
	key    string // DocKey of the file
}

// ReadFavorites reads favorites.json. A missing file is an empty list; one
// without "items" (a typing error) cannot be used. It reads the disk: not
// on the UI goroutine (but at the start).
func ReadFavorites() FavoritesRead {
	var doc map[string]any
	err := config.Load(FavoritesFile, &doc, favoritesMigrations)
	if errors.Is(err, fs.ErrNotExist) {
		return FavoritesRead{}
	}
	r := FavoritesRead{Exists: true, Err: err}
	if err != nil {
		return r
	}
	raw, ok := doc["items"]
	if !ok {
		r.Err = errors.New(`no "items"`)
		return r
	}
	data, err := json.Marshal(raw)
	if err == nil {
		err = json.Unmarshal(data, &r.items)
	}
	if err != nil {
		r.items, r.Err = nil, fmt.Errorf(`"items": %w`, err)
		return r
	}
	for i := range r.items {
		it := &r.items[i]
		it.Path = normalize(it.Path)
		if it.Name == "" {
			it.Name = FavoriteName(it.Path)
		}
	}
	r.key = DocKey(doc)
	return r
}

// CheckFavorites reports why this version cannot read data, a favorites.json
// from elsewhere (a backup). data stays as it is.
func CheckFavorites(data []byte) error {
	var doc map[string]any
	return config.Decode(bytes.Clone(data), &doc, favoritesMigrations)
}

// LoadFavorites reads favorites.json (ReadFavorites); changes are saved
// back. A file that cannot be read gives an empty list and Err.
func LoadFavorites() (*Favorites, error) {
	r := ReadFavorites()
	return &Favorites{Items: r.items, Err: r.Err, persist: true}, r.Err
}

// Own reports whether r is a document saved from here, read back: it may
// be older than Items. Call it once for each r, in the order read
// (OwnDocs.Read).
func (f *Favorites) Own(r FavoritesRead) bool {
	return r.Exists && r.Err == nil && f.Err == nil && f.own.Read(r.key, f.Idle())
}

// Idle reports whether no save is running or waiting.
func (f *Favorites) Idle() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.busy
}

// Apply takes over favorites.json as read after a change of the file,
// without saving. A file that cannot be read keeps the items and only sets
// Err.
func (f *Favorites) Apply(r FavoritesRead) {
	if f.Err = r.Err; r.Err != nil {
		return
	}
	f.Items = slices.Clone(r.items)
	// The file going back to what was saved here is a change now.
	f.own = nil
	if f.OnChange != nil {
		f.OnChange()
	}
}

// FavoriteName is the default name of a favorite: the folder name, the
// drive (`C:`) or the share or server name.
func FavoriteName(path string) string {
	if path == ThisPC {
		return i18n.T(ThisPCLabel)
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

// isFavoriteName reports whether name is the default name of path, in
// English or the language of the interface.
func isFavoriteName(name, path string) bool {
	return name == FavoriteName(path) || path == ThisPC && name == ThisPCLabel || path == RecycleBin && name == RecycleBinLabel
}

// Index returns the position of path in the list, or -1.
func (f *Favorites) Index(path string) int {
	return slices.IndexFunc(f.Items, func(it Favorite) bool { return samePath(it.Path, path) })
}

// Add appends path unless it is already a favorite.
func (f *Favorites) Add(path string) bool {
	path = normalize(path)
	if f.Err != nil || f.Index(path) >= 0 {
		return false
	}
	f.Items = append(f.Items, Favorite{Name: FavoriteName(path), Path: path})
	f.changed()
	return true
}

// Remove deletes item i.
func (f *Favorites) Remove(i int) {
	if f.Err != nil || i < 0 || i >= len(f.Items) {
		return
	}
	f.Items = slices.Delete(f.Items, i, i+1)
	f.changed()
}

// Rename sets the display name of item i; an empty name restores the
// default.
func (f *Favorites) Rename(i int, name string) {
	if f.Err != nil || i < 0 || i >= len(f.Items) {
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

// FavoriteError is why a favorite cannot be changed. Errors can be
// compared.
type FavoriteError struct {
	msg  i18n.Msg
	name string // the favorite msg has a placeholder for; "" if it has none
}

func (e FavoriteError) in(text string) string {
	if e.name == "" {
		return text
	}
	return fmt.Sprintf(text, e.name)
}

func (e FavoriteError) Error() string {
	_, text := i18n.Split(e.msg)
	return e.in(text)
}

// ErrText is the reason in the language of the interface (i18n.ErrText).
func (e FavoriteError) ErrText() string { return e.in(i18n.T(e.msg)) }

var (
	ErrFavoriteNoPath   = FavoriteError{msg: "Enter a folder."}
	ErrFavoriteRelative = FavoriteError{msg: "Enter a full path."}
)

// errFavoriteTwice is why a folder cannot be the favorite called name (never
// "", ReadFavorites) once more.
func errFavoriteTwice(name string) FavoriteError {
	return FavoriteError{"%s is already a favorite.", name}
}

// CheckPath returns path as typed in the form it is stored: it is
// normalized and must be a full path (drive, UNC, "This PC" or a virtual
// location) and no favorite but item except (-1 for a new one); blank is
// refused (not ThisPC).
func (f *Favorites) CheckPath(path string, except int) (string, error) {
	if strings.Trim(strings.Trim(path, `"`), " \t\r\n") == "" {
		return "", ErrFavoriteNoPath
	}
	path = normalize(path)
	if !IsPseudo(path) && !isUNC(path) && !filepath.IsAbs(path) {
		return "", ErrFavoriteRelative
	}
	if j := f.Index(path); j >= 0 && j != except {
		return "", errFavoriteTwice(f.Items[j].Name)
	}
	return path, nil
}

// SetPath points item i at another folder, path as typed (CheckPath). A
// default name follows the new folder; a chosen one stays.
func (f *Favorites) SetPath(i int, path string) error {
	if f.Err != nil {
		return f.Err
	}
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
	if isFavoriteName(it.Name, it.Path) {
		it.Name = FavoriteName(path)
	}
	it.Path = path
	f.changed()
	return nil
}

// Insert adds fav at position i (clamped to the list), its path as typed
// (CheckPath); a blank name is the folder's.
func (f *Favorites) Insert(i int, fav Favorite) error {
	if f.Err != nil {
		return f.Err
	}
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
	if f.Err != nil || i < 0 || i >= len(f.Items) || f.Items[i].Icon == icon {
		return
	}
	f.Items[i].Icon = icon
	f.changed()
}

// Move moves item from to position to.
func (f *Favorites) Move(from, to int) {
	if f.Err != nil || from == to || from < 0 || to < 0 || from >= len(f.Items) || to >= len(f.Items) {
		return
	}
	it := f.Items[from]
	f.Items = slices.Delete(f.Items, from, from+1)
	f.Items = slices.Insert(f.Items, to, it)
	f.changed()
}

// MovedInOrder lets the favorites follow folders moved one after the other
// (a→b, then b→c): a favorite in one of them points at the new place. A
// default name follows, a chosen one stays.
func (f *Favorites) MovedInOrder(moves []Move) { f.follow(newPathIndex(moves).inOrder) }

// MovedAll is MovedInOrder for folders renamed at once, by a bulk rename
// (pathIndex.atOnce).
func (f *Favorites) MovedAll(moves []Move) { f.follow(newPathIndex(moves).atOnce) }

func (f *Favorites) follow(moved func(string) (string, bool)) {
	if f.Err != nil {
		return
	}
	to := make([]string, len(f.Items))
	moves := false
	for i, it := range f.Items {
		to[i] = it.Path
		if np, ok := moved(it.Path); ok && np != it.Path {
			to[i], moves = np, true
		}
	}
	if !moves {
		return
	}
	// A folder is a favorite only once: one that would be the second stays
	// where it was, which may take the place of a further one.
	for again := true; again; {
		again = false
		for i := range to {
			if to[i] == f.Items[i].Path {
				continue
			}
			for k := range to {
				if k != i && samePath(to[k], to[i]) && (k < i || to[k] == f.Items[k].Path) {
					to[i], again = f.Items[i].Path, true
					break
				}
			}
		}
	}
	changed := false
	for i := range f.Items {
		it := &f.Items[i]
		from := it.Path
		if to[i] == from {
			continue
		}
		if isFavoriteName(it.Name, from) {
			it.Name = FavoriteName(to[i])
		}
		it.Path, changed = to[i], true
		if f.OnMove != nil {
			f.OnMove(i, from, to[i])
		}
	}
	if changed {
		f.changed()
	}
}

func (f *Favorites) changed() {
	if f.OnChange != nil {
		f.OnChange()
	}
	if !f.persist || f.Err != nil {
		return
	}
	ff := favoritesFile{Version: len(favoritesMigrations), Items: slices.Clone(f.Items)}
	f.own.Note(ff.key())
	f.save(ff)
}

// save writes ff in the background, one write at a time, always the latest
// state: the UI goroutine never waits for the disk.
func (f *Favorites) save(ff favoritesFile) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next = &ff
	if f.busy {
		return
	}
	f.busy = true
	f.saving.Add(1)
	failed := f.OnSaveError
	go func() {
		defer f.saving.Done()
		for {
			f.mu.Lock()
			n := f.next
			f.next = nil
			if n == nil {
				f.busy = false
				f.mu.Unlock()
				return
			}
			f.mu.Unlock()
			if err := favoritesSave(FavoritesFile, n); err != nil {
				dlog.Errorf("favorites: %v", err)
				if failed != nil {
					failed(err)
				}
			}
		}
	}()
}

// Wait blocks until all changes are saved.
func (f *Favorites) Wait() { f.saving.Wait() }
