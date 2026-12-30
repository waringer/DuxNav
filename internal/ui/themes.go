package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// themesDir is the folder of the own themes in the configuration
// directory, one folder per theme with its theme.json.
//
//i18n:skip a folder
const themesDir = "themes"

// customTheme is an own theme (themes/<id>/theme.json) as read.
type customTheme struct {
	id, label string
	base      string // the theme it starts from (theme.Dark, theme.Light)
	colors    theme.Colors
	problems  []string // entries of the file left out
	err       error    // the file cannot be read or used
	icons     *uiicons.Overrides
}

// maxThemeIcon is the largest SVG file an own theme can use as an icon.
const maxThemeIcon = 256 << 10

// readThemeIcons reads the icons f names from the folder dir of its theme
// (on the reading goroutine): Tabler names as they are, SVG files into
// memory, checked that they can be drawn. problems are the entries left
// out.
func readThemeIcons(dir string, f theme.File) (o *uiicons.Overrides, problems []string) {
	named := map[string]string{}
	svgs := map[string][]byte{}
	ids := make([]string, 0, len(f.Icons))
	for id := range f.Icons {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		v := f.Icons[id]
		if n, ok := strings.CutPrefix(v, theme.IconTabler); ok {
			named[id] = n
			continue
		}
		data, err := readThemeIcon(dir, v)
		if err == nil {
			err = uiicons.NewOverrides(nil, map[string][]byte{id: data}).Check(id, v)
		}
		if err != nil {
			//i18n:skip the reason, in English as in the log
			problems = append(problems, fmt.Sprintf("icons.%s: %v", id, err))
			continue
		}
		svgs[id] = data
	}
	return uiicons.NewOverrides(named, svgs), problems
}

// readThemeIcon reads the SVG file rel (with slashes) of the theme folder
// dir, at most maxThemeIcon bytes.
func readThemeIcon(dir, rel string) ([]byte, error) {
	name := filepath.Join(dir, filepath.FromSlash(rel))
	fi, err := os.Stat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%s: there is no such file in the theme's folder", rel)
	case err != nil:
		return nil, err
	case fi.IsDir() || fi.Size() > maxThemeIcon:
		return nil, fmt.Errorf("%s is not a file of at most %d KB", rel, maxThemeIcon>>10)
	}
	return os.ReadFile(name)
}

// themeIcons returns the icons of the own theme chosen in s; nil for a
// built-in one or one that cannot be used.
func themeIcons(s *app.Settings, themes []customTheme) *uiicons.Overrides {
	if t, ok := findTheme(themes, themeName(s)); ok && t.err == nil {
		return t.icons
	}
	return nil
}

// themeList is the folder themes as read: the own themes by label, and
// the names of all its folders (also those without a theme.json).
type themeList struct {
	themes []customTheme
	dirs   []string
	// incomplete: a folder has no theme.json or it cannot be read, maybe for
	// a moment while an editor saves it or its folder is being deleted.
	incomplete bool
}

// customThemes are the own themes last read; only on the UI goroutine
// (applyThemeList, loadSettings). The options of the panel read them.
var customThemes []customTheme

// findTheme returns own theme id of themes.
func findTheme(themes []customTheme, id string) (customTheme, bool) {
	i := slices.IndexFunc(themes, func(t customTheme) bool { return t.id == id })
	if i < 0 {
		return customTheme{}, false
	}
	return themes[i], true
}

// reservedTheme reports whether id cannot be the folder of an own theme:
// it is the name of a built-in choice.
func reservedTheme(id string) bool {
	switch strings.ToLower(id) {
	case app.ThemeSystem, app.ThemeDark, app.ThemeLight:
		return true
	}
	return false
}

// readThemeList reads the own themes, creating the folder themes if there
// is none. It reads the disk: not on the UI goroutine, except at start.
func readThemeList() themeList {
	var l themeList
	dir, err := config.Dir()
	if err != nil {
		return l
	}
	td := filepath.Join(dir, themesDir)
	if err := os.MkdirAll(td, 0o755); err != nil {
		dlog.Errorf("themes: %v", err)
	}
	es, err := os.ReadDir(td)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			dlog.Errorf("themes: %v", err)
		}
		return l
	}
	for _, e := range es {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		l.dirs = append(l.dirs, id)
		if reservedTheme(id) {
			dlog.Printf("themes: the folder %s is left out: %q is a built-in choice", id, id)
			continue
		}
		data, err := os.ReadFile(filepath.Join(td, id, theme.FileName))
		if errors.Is(err, fs.ErrNotExist) {
			l.incomplete = true
			continue
		}
		t := customTheme{id: id, label: id}
		if err != nil {
			l.incomplete = true
		} else {
			var f theme.File
			f, t.problems, err = theme.Parse(data)
			t.base, t.colors = f.Base, f.Colors
			if f.Name != "" {
				t.label = f.Name
			}
			if err == nil {
				var ps []string
				t.icons, ps = readThemeIcons(filepath.Join(td, id), f)
				t.problems = append(t.problems, ps...)
			}
		}
		t.err = err
		if err != nil {
			dlog.Errorf("themes: %s: %v", themeFile(id), err)
		}
		for _, p := range t.problems {
			dlog.Printf("themes: %s: %s", themeFile(id), p)
		}
		l.themes = append(l.themes, t)
	}
	slices.SortFunc(l.themes, func(a, b customTheme) int {
		if c := strings.Compare(strings.ToLower(a.label), strings.ToLower(b.label)); c != 0 {
			return c
		}
		return strings.Compare(a.id, b.id)
	})
	return l
}

// themeOptions are the options of appearance.theme: the built-in themes,
// then the own ones by label, and a chosen theme that is missing.
func themeOptions(s *app.Settings) (values, labels []string) {
	values = []string{app.ThemeSystem, app.ThemeDark, app.ThemeLight}
	labels = []string{i18n.T("System"), i18n.T("Dark"), i18n.T("Light")}
	for _, t := range customThemes {
		values = append(values, t.id)
		labels = append(labels, t.label+" ("+themeFile(t.id)+")")
	}
	if v := themeName(s); !slices.Contains(values, v) {
		values = append(values, v)
		labels = append(labels, i18n.Tf("%s (%s, missing)", v, app.SettingsFile))
	}
	return values, labels
}

// applyThemeList takes the own themes as read after a change and colors
// the windows anew (applyTheme).
func (u *Window) applyThemeList(l themeList) {
	customThemes = l.themes
	applyTheme(u)
}

// themeSchemaRef is the "$schema" of a theme file: two folders below the
// configuration directory (themes/<id>/theme.json).
var themeSchemaRef = "../." + config.SchemaRef(theme.FileName)

// themeSchema is the schema of a theme file, with all color tokens.
func themeSchema() *config.Schema {
	colors := &config.Schema{Type: "object", Properties: map[string]*config.Schema{},
		Description: "The colors that differ from the base theme, as #rrggbb or #rrggbbaa (with alpha)."}
	dark := theme.DarkColors()
	for _, tok := range theme.Tokens() {
		v, _ := dark.Token(tok)
		colors.Properties[tok] = &config.Schema{Type: "string", Pattern: `^#([0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`,
			Description: theme.TokenHelp[tok], Examples: []any{v}}
	}
	icons := &config.Schema{Type: "object", Properties: map[string]*config.Schema{},
		Description: "The UI icons that differ from the built-in ones, by the element they are for: an SVG file in the theme's folder (a relative path with /, drawn in the theme's colors) or tabler:<name> for another built-in icon."}
	for _, id := range uiicons.All {
		p := &config.Schema{Type: "string", Pattern: `^(tabler:[a-z0-9-]+|[^:\\]+\.[sS][vV][gG])$`}
		if n, ok := uiicons.BuiltinName(id); ok {
			p.Description = "Built-in: " + theme.IconTabler + n + "."
			p.Examples = []any{theme.IconTabler + n}
		}
		icons.Properties[id] = p
	}
	bases := make([]any, 0, len(theme.Names()))
	for _, n := range theme.Names() {
		bases = append(bases, n)
	}
	return (&config.Schema{
		Draft:       config.SchemaDraft,
		Title:       "DuxNav " + theme.FileName,
		Description: "An own theme: the folder themes/<id> holds it, and appearance.theme in settings.json chooses it by <id>.",
		Type:        "object",
		Properties: map[string]*config.Schema{
			"$schema": {Type: "string", Description: "The JSON schema of this file, for editors; DuxNav writes " + themeSchemaRef + "."},
			"version": versionProperty(theme.FileVersion),
			"name":    {Type: "string", Description: "The name the page Appearance shows; the name of the folder if there is none."},
			"base":    {Enum: bases, Description: "The theme the colors start from; dark if there is none."},
			"colors":  colors.Closed(),
			"icons":   icons.Closed(),
		},
	}).Closed()
}

// themesSettle is how long changes in the folder themes are collected
// before it is read again.
var themesSettle = 200 * time.Millisecond

// watchThemes reads the own themes again when the folder themes or one of
// its folders changes, until the returned stop is called. They are read
// on the watching goroutine; the UI goroutine only applies them.
func (u *Window) watchThemes() (stop func()) {
	if u.settingsPath == "" {
		return func() {}
	}
	td := filepath.Join(filepath.Dir(u.settingsPath), themesDir)
	ctx, cancel := context.WithCancel(context.Background())
	changed := make(chan struct{}, 1)
	notify := func(vfs.Changes) {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	var wg sync.WaitGroup
	watch := func(ctx context.Context, dir string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := (local.FS{}).Watch(ctx, dir, notify); err != nil && ctx.Err() == nil {
				dlog.Errorf("themes: cannot watch %s: %v", dir, err)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		folders := map[string]context.CancelFunc{}
		follow := func(l themeList) {
			for name, stop := range folders {
				if !slices.Contains(l.dirs, name) {
					stop()
					delete(folders, name)
				}
			}
			added := false
			for _, name := range l.dirs {
				if _, ok := folders[name]; !ok {
					fctx, fcancel := context.WithCancel(ctx)
					folders[name] = fcancel
					watch(fctx, filepath.Join(td, name))
					added = true
				}
			}
			if added {
				// A file written into a new folder before its watcher is
				// up has no event: read once more after the settling time.
				notify(vfs.Changes{})
			}
		}
		watch(ctx, td) // the folder is there: loadSettings created it
		l := readThemeList()
		follow(l)
		// What changed since loadSettings read the list.
		u.post(func() { u.applyThemeList(l) })
		for {
			select {
			case <-ctx.Done():
				return
			case <-changed:
			}
			// Collect the events of one save (several writes, a rename).
			select {
			case <-ctx.Done():
				return
			case <-time.After(themesSettle):
			}
			l := readThemeList()
			if l.incomplete {
				select {
				case <-ctx.Done():
					return
				case <-time.After(configGoneRecheck):
				}
				l = readThemeList()
			}
			follow(l)
			u.post(func() { u.applyThemeList(l) })
		}
	}()
	return func() {
		cancel()
		wg.Wait()
	}
}
