package ui

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// TestThemeWatchHeld: a theme.json that another program holds for a moment
// is read again, without a dialog.
func TestThemeWatchHeld(t *testing.T) {
	old, oldGone := themesSettle, configGoneRecheck
	themesSettle, configGoneRecheck = 10*time.Millisecond, time.Second
	t.Cleanup(func() { themesSettle, configGoneRecheck = old, oldGone })
	d, _ := themeDriver(t, `{"version": 1, "appearance": {"theme": "mine"}}`,
		map[string]string{"mine": `{"base": "light", "colors": {"fgDir": "#c00000"}}`})
	u := d.u
	d.watchThemes()

	themes := filepath.Join(filepath.Dir(u.settingsPath), themesDir)
	p, err := windows.UTF16PtrFromString(filepath.Join(themes, "mine", theme.FileName))
	if err != nil {
		t.Fatal(err)
	}
	var h windows.Handle
	if err := testtemp.Retry(func() (err error) { // the watcher may still read it
		h, err = windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(func() { windows.CloseHandle(h) })
	t.Cleanup(release)
	if l := readThemeList(); !l.incomplete || len(l.themes) != 1 || l.themes[0].err == nil {
		t.Fatalf("while held: %+v", l)
	}

	writeTheme(t, "other", `{"name": "Other"}`)
	time.AfterFunc(200*time.Millisecond, release)
	d.waitFor("the other theme", func() bool {
		if u.dlg.IsOpen() {
			t.Fatalf("dialog %q", u.dlg.Text)
		}
		_, ok := findTheme(customThemes, "other")
		return ok
	})
	if m, ok := findTheme(customThemes, "mine"); !ok || m.err != nil {
		t.Fatalf("mine: %v, %v", ok, m.err)
	}
	wantTheme(t, u, "after the hold", mineColors())
}
