package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// writeThemeFile writes the file rel of the folder of own theme id.
func writeThemeFile(t *testing.T, id, rel, data string) {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, themesDir, id, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// wantIcons fails unless the window and its job windows have the icons of
// the own theme ids (none: the built-in ones).
func wantIcons(t *testing.T, u *Window, what string, ids ...string) *uiicons.Overrides {
	t.Helper()
	o := u.th.Icons.Overrides()
	if got := o.IDs(); !slices.Equal(got, ids) || u.iconOverrides.Load() != o {
		t.Fatalf("%s: icons %v (job windows the same: %v), want %v", what, got, u.iconOverrides.Load() == o, ids)
	}
	return o
}

// TestThemeIcons: an own theme replaces UI icons by Tabler names and SVG
// files of its folder, in the main and the job windows; files that are
// missing or cannot be drawn are named in a dialog and keep the built-in
// icon; another theme has the built-in icons again.
func TestThemeIcons(t *testing.T) {
	icons := `{"base": "light", "icons": {"nav.favorite": "tabler:heart", "nav.back": "icons/back.svg", "tab.close": "broken.svg", "nav.up": "gone.svg"}}`
	d, file := themeDriver(t, `{"version": 1, "appearance": {"theme": "mine"}}`, map[string]string{"mine": icons})
	u := d.u
	// At start without the SVG files: only the Tabler name.
	wantIcons(t, u, "start", uiicons.NavFavorite)
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Text, "icons.nav.back: icons/back.svg: there is no such file") {
		t.Fatalf("start dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	u.dlg.Close()

	writeThemeFile(t, "mine", "icons/back.svg", `<svg viewBox="0 0 24 24"><path d="M2 2h20v20H2z" fill="currentColor"/></svg>`)
	writeThemeFile(t, "mine", "broken.svg", `<svg viewBox="0 0 24 24"></svg>`)
	l := readThemeList()
	u.applyThemeList(l)
	first := wantIcons(t, u, "with files", uiicons.NavBack, uiicons.NavFavorite)
	// The dialog of the start stays the report of the file; the problems
	// are those of the files now.
	mine, _ := findTheme(l.themes, "mine")
	want := []string{"icons.nav.up: gone.svg: there is no such file in the theme's folder", "icons.tab.close: broken.svg: nothing drawn"}
	if !slices.Equal(mine.problems, want) {
		t.Fatalf("problems %q, want %q", mine.problems, want)
	}

	// A changed file is read again.
	writeThemeFile(t, "mine", "icons/back.svg", `<svg viewBox="0 0 24 24"><path d="M4 4h16v16H4z" fill="currentColor"/></svg>`)
	u.applyThemeList(readThemeList())
	if o := wantIcons(t, u, "changed", uiicons.NavBack, uiicons.NavFavorite); o == first {
		t.Fatal("the changed file was not read again")
	}

	writeSettings(t, file, `{"version": 1, "appearance": {"theme": "dark"}}`)
	u.reloadSettings(readSettings())
	wantIcons(t, u, "dark")
}
