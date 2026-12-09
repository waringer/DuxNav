package ui

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// The UI goroutine never reads or writes the disk (DESIGN §1). These tests
// make the disk hang and check that the UI does not wait for it.

// gate is a hanging disk: wait blocks until open (also at the end of the
// test).
type gate struct {
	ch   chan struct{}
	once sync.Once
}

func newGate(t *testing.T) *gate {
	g := &gate{ch: make(chan struct{})}
	t.Cleanup(g.open)
	return g
}

func (g *gate) open() { g.once.Do(func() { close(g.ch) }) }
func (g *gate) wait() { <-g.ch }

// returnsWhile runs f (work of the UI goroutine) and fails if it does not
// return while g is closed: it waited for the disk.
func returnsWhile(t *testing.T, what string, g *gate, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		g.open()
		<-done
		t.Fatalf("%s waited for the disk on the UI goroutine", what)
	}
}

// fakeConfigSave replaces configSave for the tab groups file by save.
func fakeConfigSave(t *testing.T, save func(file string, v any) error) {
	old := configSave
	configSave = func(file string, v any) error {
		if file == tabGroupsFile {
			return save(file, v)
		}
		return old(file, v)
	}
	t.Cleanup(func() { configSave = old })
}

// Saving, renaming and deleting tab groups do not wait for the disk; the
// groups change in memory at once and reach the file later.
func TestTabGroupsSavedInBackground(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "a")
	d.u.setGroups([]TabGroup{{Name: "one", Panes: []PaneState{d.u.paneState(0)}}, {Name: "two", Panes: []PaneState{d.u.paneState(0)}}})
	d.u.groupsSaver.wait()

	g := newGate(t)
	fakeConfigSave(t, func(file string, v any) error {
		g.wait()
		return config.Save(file, v)
	})
	returnsWhile(t, "tab group actions", g, func() {
		d.u.deleteGroupAsk("one")
		d.dialogIs("Delete tab group")
		d.key(key.NameLeftArrow, 0)
		d.key(key.NameReturn, 0)
		d.frame()
		d.u.renameGroupDialog("two")
		d.answer("Rename tab group", "zwei", 0)
		d.u.saveGroupDialog(0, false, nil)
		d.answer("Save tabs", "three", 0)
	})
	var names []string
	for _, gr := range d.u.groups {
		names = append(names, gr.Name)
	}
	if !slices.Equal(names, []string{"three", "zwei"}) {
		t.Fatalf("in memory: %v", names)
	}
	g.open()
	if got := groupNames(t, d.u); !slices.Equal(got, []string{"three", "zwei"}) {
		t.Fatalf("saved: %v", got)
	}
}

// A failed save is reported in a dialog.
func TestTabGroupsSaveError(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "a")
	fakeConfigSave(t, func(string, any) error { return errors.New("disk full") })
	d.u.setGroups([]TabGroup{{Name: "one", Panes: []PaneState{d.u.paneState(0)}}})
	d.u.groupsSaver.wait()
	d.dialogIs("Tab groups")
	if !strings.Contains(d.u.dlg.Text, "disk full") {
		t.Fatalf("dialog %q", d.u.dlg.Text)
	}
}

// The source menu of the icon panel does not check the system's icon
// files: they are found in the background when the panel opens.
func TestIconSourceMenuInBackground(t *testing.T) {
	d, root := newTreeDriver(t, "a")
	u := d.u
	a := filepath.Join(root, "a")
	u.favorites.Add(a)
	d.frame()
	g := newGate(t)
	sys := filepath.Join(root, "system.dll")
	old := existingSystemIconFiles
	existingSystemIconFiles = func() []string {
		g.wait()
		return []string{sys}
	}
	t.Cleanup(func() { existingSystemIconFiles = old })
	has := func() bool {
		return slices.ContainsFunc(u.menu.Menu(0).Items, func(it widget.MenuItem) bool { return it.Label == "system.dll" })
	}
	returnsWhile(t, "the icon source menu", g, func() {
		u.openIconPanel(a)
		d.frame()
		u.iconSourceMenu()
		d.frame()
	})
	if has() {
		t.Fatal("system files listed before they were found")
	}
	u.menu.Close()
	g.open()
	d.waitFor("system files", func() bool { return u.iconPanel.system != nil })
	u.iconSourceMenu()
	d.frame()
	if !has() {
		t.Fatalf("system file missing: %+v", u.menu.Menu(0).Items)
	}
	u.menu.Close()
}

// The path field's suggestions take the known folders asked for at the
// start; typing does not ask the shell again.
func TestRootSuggestionsKnownFoldersCached(t *testing.T) {
	var asked int
	old := knownFolders
	knownFolders = func() []platform.KnownFolder {
		asked++
		return []platform.KnownFolder{{Name: "Docs", Path: `X:\Docs`}}
	}
	t.Cleanup(func() { knownFolders = old })
	d := newDriver(t)
	if asked != 1 {
		t.Fatalf("asked %d times at the start", asked)
	}
	for range 3 {
		ss := d.u.rootSuggestions("do")
		if !slices.ContainsFunc(ss, func(s widget.Suggestion) bool { return s.Path == `X:\Docs` }) {
			t.Fatalf("suggestions %+v", ss)
		}
	}
	d.u.initTree() // as loadSettings does at the start
	if asked != 1 {
		t.Fatalf("asked %d times", asked)
	}
}
