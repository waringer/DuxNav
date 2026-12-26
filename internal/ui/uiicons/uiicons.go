// Package uiicons renders the UI icons of the theme: monochrome SVG icons
// (Tabler by default) tinted with theme colors.
//
// theme.json maps UI element IDs to icon files. Icons render on first use
// per pixel size into a coverage mask; each color gets its own image. Both
// are cached, so drawing an icon is a map lookup.
package uiicons

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"path"
	"slices"
	"strings"

	"gioui.org/op/paint"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"

	"github.com/waringer/DuxNav/internal/config"
)

//go:embed theme.json tabler/*.svg
var files embed.FS

// Icon IDs used by the widgets.
const (
	NavBack        = "nav.back"
	NavForward     = "nav.forward"
	NavUp          = "nav.up"
	NavRefresh     = "nav.refresh"
	NavFavorite    = "nav.favorite"
	NavFavoriteOn  = "nav.favorite.on"
	TabNew         = "tab.new"
	TabClose       = "tab.close"
	TabScrollLeft  = "tab.scroll.left"
	TabScrollRight = "tab.scroll.right"
	TabLocked      = "tab.locked"
	TabLockedSoft  = "tab.locked.soft"
	TabQuestion    = "tab.question"

	TreeCollapsed      = "tree.collapsed"
	TreeExpanded       = "tree.expanded"
	TreeGroupFavorites = "tree.group.favorites"
	TreeGroupKnown     = "tree.group.known"
	TreeGroupThisPC    = "tree.group.thispc"
	TreeGroupNetwork   = "tree.group.network"
	TreeCollapseAll    = "tree.collapse.all"
	TreeFollow         = "tree.follow"
	TreeHide           = "tree.hide"
	CrumbSeparator     = "crumb.separator"
	MenuCheck          = "menu.check"
	MenuSubmenu        = "menu.submenu"
	MenuScrollUp       = "menu.scroll.up"
	MenuScrollDown     = "menu.scroll.down"
	ListSortAsc        = "list.sort.asc"
	ListSortDesc       = "list.sort.desc"
	ListMissing        = "list.missing"    // a location not found (Lister.Missing)
	ListDenied         = "list.denied"     // a location without the rights to list it (Lister.Denied)
	ListFilter         = "list.filter"     // an advanced filter hides hits of a search
	ListHardLink       = "list.hardlink"   // a file with more than one name (hard links)
	LocationSearch     = "location.search" // the location of a search (tab, path bar)
	JobUp              = "job.up"
	JobDown            = "job.down"
	JobStart           = "job.start"
	JobCancel          = "job.cancel"
	JobGrip            = "job.grip"
	About              = "settings.about"   // the About button of the panel "Settings"
	SettingsWarning    = "settings.warning" // a setting that puts something at risk

	MenuOpen            = "menu.open"
	MenuOpenTab         = "menu.open.tab"
	MenuOpenOther       = "menu.open.other"
	MenuCut             = "menu.cut"
	MenuCopy            = "menu.copy"
	MenuPaste           = "menu.paste"
	MenuCopyOther       = "menu.copy.other"
	MenuMoveOther       = "menu.move.other"
	MenuRename          = "menu.rename"
	MenuDelete          = "menu.delete"
	MenuDeletePermanent = "menu.delete.permanent"
	MenuRestore         = "menu.restore"
	MenuEmptyBin        = "menu.recyclebin.empty"
	MenuRefresh         = "menu.refresh"
	MenuCopyPath        = "menu.copy.path"
	MenuNewFolder       = "menu.new.folder"
	MenuSelectAll       = "menu.select.all"
	MenuTabLock         = "menu.tab.lock"
	MenuTabDuplicate    = "menu.tab.duplicate"
	MenuTabClose        = "menu.tab.close"
	MenuFavoriteAdd     = "menu.favorite.add"
	MenuFavoriteRemove  = "menu.favorite.remove"
	MenuFavoriteManage  = "menu.favorite.manage"
	MenuFavoriteIcon    = "menu.favorite.icon"
	MenuMoveUp          = "menu.move.up"
	MenuMoveDown        = "menu.move.down"
	MenuTreeHide        = "menu.tree.hide"
	MenuGroupOne        = "menu.group.one"
	MenuGroupBoth       = "menu.group.both"
	MenuView            = "menu.view"
	MenuSort            = "menu.sort"
	MenuGroupBy         = "menu.groupby"
	MenuFilter          = "menu.filter"
	MenuFilterClear     = "menu.filter.clear"
	MenuSearch          = "menu.search"
	MenuPresets         = "menu.presets"
	MenuSave            = "menu.save"
	MenuTabGroups       = "menu.tab.groups"
	MenuSize            = "menu.size"
	MenuExpand          = "menu.expand"
	MenuCollapse        = "menu.collapse"
	MenuRemove          = "menu.remove"
	MenuReset           = "menu.reset"
	MenuDownload        = "menu.download"
	MenuColumnFit       = "menu.column.fit"
)

// All lists the IDs the widgets use; the built-in theme has each.
var All = []string{NavBack, NavForward, NavUp, NavRefresh, NavFavorite, NavFavoriteOn,
	TabNew, TabClose, TabScrollLeft, TabScrollRight, TabLocked, TabLockedSoft, TabQuestion,
	TreeCollapsed, TreeExpanded, TreeGroupFavorites, TreeGroupKnown, TreeGroupThisPC, TreeGroupNetwork,
	TreeCollapseAll, TreeFollow, TreeHide,
	CrumbSeparator, MenuCheck, MenuSubmenu, MenuScrollUp, MenuScrollDown, ListSortAsc, ListSortDesc, ListMissing, ListDenied, ListFilter, ListHardLink, LocationSearch,
	JobUp, JobDown, JobStart, JobCancel, JobGrip, About, SettingsWarning,
	MenuOpen, MenuOpenTab, MenuOpenOther, MenuCut, MenuCopy, MenuPaste, MenuCopyOther, MenuMoveOther,
	MenuRename, MenuDelete, MenuDeletePermanent, MenuRefresh, MenuCopyPath, MenuNewFolder, MenuSelectAll,
	MenuTabLock, MenuTabDuplicate, MenuTabClose,
	MenuFavoriteAdd, MenuFavoriteRemove, MenuFavoriteManage, MenuFavoriteIcon, MenuMoveUp, MenuMoveDown, MenuTreeHide,
	MenuGroupOne, MenuGroupBoth,
	MenuView, MenuSort, MenuGroupBy, MenuFilter, MenuFilterClear, MenuSearch, MenuPresets, MenuSave, MenuTabGroups,
	MenuSize, MenuExpand, MenuCollapse, MenuRemove, MenuReset, MenuDownload, MenuColumnFit}

// FavoriteIcons are the built-in Tabler icons a favorite can show (see
// Set.Named), in the order of the picker.
var FavoriteIcons = []string{
	"folder", "folder-star", "folder-heart", "folder-code", "folder-cog", "folder-bolt", "folder-down", "folder-up",
	"folder-share", "home", "star", "heart", "bookmark", "flag", "tag", "briefcase",
	"archive", "package", "code", "terminal-2", "git-branch", "brand-github", "bug", "database",
	"server", "cloud", "download", "upload", "photo", "camera", "movie", "music",
	"file-text", "book", "notebook", "school", "tools", "settings", "user", "users",
	"mail", "calendar", "clock", "device-gamepad-2", "device-laptop", "device-desktop", "device-mobile", "usb",
	"disc", "world", "network", "link", "lock", "key", "shield", "flask",
	"rocket", "bulb", "palette", "chart-bar", "currency-euro", "shopping-cart", "car", "plane",
}

// namedPrefix marks the mask IDs of Named icons, apart from theme IDs.
const namedPrefix = "tabler:"

// themeFile is the format of theme.json.
type themeFile struct {
	Version int               `json:"version"`
	Icons   map[string]string `json:"icons"`
}

// migrations of theme.json; version 1 is the first.
var migrations = []config.Migration{func(map[string]any) error { return nil }}

type maskKey struct {
	id string
	px int
}

type tintKey struct {
	maskKey
	c color.NRGBA
}

// Set is a loaded icon theme. It belongs to the UI goroutine.
type Set struct {
	fsys  fs.FS
	files map[string]string // ID → file in fsys
	masks map[maskKey]*image.Alpha
	tints map[tintKey]paint.ImageOp
	bad   map[string]bool // IDs whose file failed to render
	over  *Overrides      // icons of an own theme, before those of files
	// overBad are the IDs whose override failed to render; they draw the
	// icon of files.
	overBad map[string]bool
}

// Overrides are the icons an own theme puts in place of built-in ones: by
// ID a built-in Tabler icon or an SVG file read into memory. They do not
// change once made, so the windows of all goroutines can share them.
type Overrides struct {
	named map[string]string // ID → Tabler name (Named)
	svgs  map[string][]byte // ID → SVG
}

// NewOverrides makes the overrides of named (ID → Tabler name) and svgs
// (ID → SVG data); an ID in both takes the SVG. nil if both are empty.
func NewOverrides(named map[string]string, svgs map[string][]byte) *Overrides {
	if len(named) == 0 && len(svgs) == 0 {
		return nil
	}
	o := &Overrides{named: map[string]string{}, svgs: map[string][]byte{}}
	for id, n := range named {
		o.named[id] = n
	}
	for id, d := range svgs {
		delete(o.named, id)
		o.svgs[id] = d
	}
	return o
}

// Check renders the SVG of id once; an error (naming the file as name)
// says why it cannot be drawn. It reads nothing from the disk but takes a
// moment: not for the UI goroutine.
func (o *Overrides) Check(id, name string) error {
	d, ok := o.svgs[id]
	if !ok {
		return nil
	}
	_, err := renderData(d, name, 16)
	return err
}

// IDs returns the IDs o replaces, sorted.
func (o *Overrides) IDs() []string {
	if o == nil {
		return nil
	}
	var ids []string
	for id := range o.named {
		ids = append(ids, id)
	}
	for id := range o.svgs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// render draws override id at px; false if o has no such icon.
func (o *Overrides) render(id string, px int) (*image.Alpha, bool, error) {
	if o == nil {
		return nil, false, nil
	}
	if n, ok := o.named[id]; ok {
		m, err := render(files, "tabler/"+n+".svg", px)
		return m, true, err
	}
	if d, ok := o.svgs[id]; ok {
		m, err := renderData(d, id, px)
		return m, true, err
	}
	return nil, false, nil
}

// With returns a set with the icons of s where o has none: each ID takes
// the icon of o, or that of s if o has none or it cannot be drawn. It has
// caches of its own; nil o gives the icons of s.
func (s *Set) With(o *Overrides) *Set {
	return &Set{
		fsys:    s.fsys,
		files:   s.files,
		masks:   map[maskKey]*image.Alpha{},
		tints:   map[tintKey]paint.ImageOp{},
		bad:     map[string]bool{},
		over:    o,
		overBad: map[string]bool{},
	}
}

// Overrides returns the overrides of s (With); nil if it has none.
func (s *Set) Overrides() *Overrides { return s.over }

// BuiltinName returns the Tabler name of the built-in icon id, as an
// override would name it; false if there is none.
func BuiltinName(id string) (string, bool) {
	f, ok := builtin.files[id]
	if !ok {
		return "", false
	}
	return strings.CutSuffix(path.Base(f), ".svg")
}

// builtin is the built-in theme, for BuiltinName (read only).
var builtin = Default()

// Default returns the built-in theme.
func Default() *Set {
	s, err := Load(files, "theme.json")
	if err != nil {
		panic(fmt.Sprintf("built-in UI icons: %v", err)) // covered by tests
	}
	return s
}

// Load reads the theme file name from fsys; icon paths are relative to it.
func Load(fsys fs.FS, name string) (*Set, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	var tf themeFile
	if err := config.Decode(data, &tf, migrations); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	s := &Set{
		fsys:  fsys,
		files: map[string]string{},
		masks: map[maskKey]*image.Alpha{},
		tints: map[tintKey]paint.ImageOp{},
		bad:   map[string]bool{},
	}
	dir := path.Dir(name)
	for id, f := range tf.Icons {
		s.files[id] = path.Join(dir, f)
	}
	return s, nil
}

// IDs returns the icon IDs of the theme.
func (s *Set) IDs() []string {
	ids := make([]string, 0, len(s.files))
	for id := range s.files {
		ids = append(ids, id)
	}
	return ids
}

// Icon returns icon id at px×px pixels in color c, or false if the theme
// has no such icon (the caller falls back to a text symbol).
func (s *Set) Icon(id string, px int, c color.NRGBA) (paint.ImageOp, bool) {
	if strings.HasPrefix(id, namedPrefix) {
		return paint.ImageOp{}, false // only through Named
	}
	return s.icon(id, px, c)
}

// Named returns the built-in Tabler icon name (a file name without
// extension, as in FavoriteIcons) at px×px pixels in color c, independent
// of the theme; false if there is no such icon.
func (s *Set) Named(name string, px int, c color.NRGBA) (paint.ImageOp, bool) {
	if name == "" || strings.ContainsAny(name, `/\.:`) {
		return paint.ImageOp{}, false
	}
	return s.icon(namedPrefix+name, px, c)
}

// NamedIcons returns the names of the built-in Tabler icons for Named,
// sorted.
func NamedIcons() []string {
	es, err := fs.ReadDir(files, "tabler")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range es {
		if name, ok := strings.CutSuffix(e.Name(), ".svg"); ok && !e.IsDir() {
			names = append(names, name)
		}
	}
	return names
}

// HasNamed reports whether name is a built-in Tabler icon for Named,
// without rendering it.
func HasNamed(name string) bool {
	if name == "" || strings.ContainsAny(name, `/\.:`) {
		return false
	}
	_, err := fs.Stat(files, "tabler/"+name+".svg")
	return err == nil
}

func (s *Set) icon(id string, px int, c color.NRGBA) (paint.ImageOp, bool) {
	if s == nil || px <= 0 {
		return paint.ImageOp{}, false
	}
	tk := tintKey{maskKey{id, px}, c}
	if op, ok := s.tints[tk]; ok {
		return op, true
	}
	m, err := s.mask(tk.maskKey)
	if err != nil {
		return paint.ImageOp{}, false
	}
	op := paint.NewImageOp(tint(m, c))
	s.tints[tk] = op
	return op, true
}

// mask renders the coverage of icon k (cached).
func (s *Set) mask(k maskKey) (*image.Alpha, error) {
	if m, ok := s.masks[k]; ok {
		return m, nil
	}
	if !s.overBad[k.id] {
		m, ok, err := s.over.render(k.id, k.px)
		switch {
		case ok && err == nil:
			s.masks[k] = m
			return m, nil
		case ok:
			s.overBad[k.id] = true // the built-in icon instead
		}
	}
	if s.bad[k.id] {
		return nil, fs.ErrInvalid
	}
	fsys := s.fsys
	f, ok := s.files[k.id]
	if name, named := strings.CutPrefix(k.id, namedPrefix); named {
		fsys, f, ok = files, "tabler/"+name+".svg", true
	}
	if !ok {
		return nil, fs.ErrNotExist
	}
	m, err := render(fsys, f, k.px)
	if err != nil {
		s.bad[k.id] = true
		return nil, err
	}
	s.masks[k] = m
	return m, nil
}

// render draws SVG file f of fsys at px×px in white and keeps the alpha
// channel.
func render(fsys fs.FS, f string, px int) (*image.Alpha, error) {
	data, err := fs.ReadFile(fsys, f)
	if err != nil {
		return nil, err
	}
	return renderData(data, f, px)
}

// renderData draws SVG data (of file f, for errors) at px×px in white and
// keeps the alpha channel.
func renderData(data []byte, f string, px int) (m *image.Alpha, err error) {
	defer func() { // files of own themes may be anything
		if r := recover(); r != nil {
			m, err = nil, fmt.Errorf("%s: cannot be drawn: %v", f, r)
		}
	}()
	icon, err := oksvg.ReadReplacingCurrentColor(bytes.NewReader(data), "#ffffff", oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f, err)
	}
	icon.SetTarget(0, 0, float64(px), float64(px))
	rgba := image.NewRGBA(image.Rect(0, 0, px, px))
	scanner := rasterx.NewScannerGV(px, px, rgba, rgba.Bounds())
	icon.Draw(rasterx.NewDasher(px, px, scanner), 1)
	m = image.NewAlpha(rgba.Bounds())
	empty := true
	for i := range m.Pix {
		m.Pix[i] = rgba.Pix[4*i+3]
		empty = empty && m.Pix[i] == 0
	}
	if empty {
		// oksvg skips what it cannot parse; nothing drawn means no icon.
		return nil, fmt.Errorf("%s: nothing drawn", f)
	}
	return m, nil
}

// tint colors coverage m with c (premultiplied RGBA, as Gio takes it).
func tint(m *image.Alpha, c color.NRGBA) *image.RGBA {
	out := image.NewRGBA(m.Rect)
	for i, a := range m.Pix {
		a := uint32(a) * uint32(c.A) / 255
		out.Pix[4*i+0] = uint8(uint32(c.R) * a / 255)
		out.Pix[4*i+1] = uint8(uint32(c.G) * a / 255)
		out.Pix[4*i+2] = uint8(uint32(c.B) * a / 255)
		out.Pix[4*i+3] = uint8(a)
	}
	return out
}
