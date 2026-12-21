package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

func TestSessionRoundTrip(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, p := range []string{a, b} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	ws := d.u.ws
	ws.AddTab(0, a, -1, false).Lock = app.LockHard
	ws.AddTab(1, b, -1, true)
	ws.Panes[1].Lister().SetSort(app.BySize)
	ws.Panes[1].Lister().SetFolderSizes(true)
	ws.Panes[1].Lister().SetView(app.ViewList)
	ws.Horizontal, ws.Split, ws.Active = true, 0.3, 1
	d.tv().list.Columns[colName].Width = 300
	d.settle()
	fav := d.u.tree.model.Group(app.GroupFavorites)
	if fav == nil {
		t.Fatal("no favorites group")
	}
	d.u.tree.model.Collapse(fav)

	s := d.u.Snapshot()
	if err := config.Save(sessionFile, s); err != nil {
		t.Fatal(err)
	}

	// A new window restores it; the start path, not open yet, opens as a new
	// tab.
	c := filepath.Join(root, "c")
	if err := os.Mkdir(c, 0o755); err != nil {
		t.Fatal(err)
	}
	d2 := newDriver(t)
	d2.u.Start([]string{c}, "home-not-used")
	d2.waitFor("the new tab", func() bool { return len(d2.u.ws.Panes[1].Tabs) == 3 })
	d2.settle()
	ws2 := d2.u.ws
	if !ws2.Horizontal || ws2.Split != 0.3 || ws2.Active != 1 {
		t.Fatalf("layout not restored: %+v", ws2)
	}
	p0, p1 := ws2.Panes[0], ws2.Panes[1]
	if len(p0.Tabs) != 2 || p0.Tabs[1].Lock != app.LockHard || !p0.Tabs[1].Deferred() || p0.Tabs[0].Path != root {
		t.Fatalf("pane 0: %v", tabPathsUI(p0))
	}
	if len(p1.Tabs) != 3 || p1.Current != 2 || p1.Tabs[2].Path != c || p1.Tabs[1].Sort.Key != app.BySize {
		t.Fatalf("pane 1: %v current %d", tabPathsUI(p1), p1.Current)
	}
	// The new tab takes the switch of the tab it opened from.
	if !p1.Tabs[1].FolderSizes || !p1.Tabs[2].FolderSizes || p0.Tabs[0].FolderSizes {
		t.Fatal("folder sizes switch not restored")
	}
	if p1.Tabs[1].View != app.ViewList || p1.Tabs[2].View != app.ViewList || p0.Tabs[0].View != app.ViewDetails {
		t.Fatal("view not restored")
	}
	if w := d2.u.view(p1.Tabs[1]).list.Columns[colName].Width; w != 300 {
		t.Fatalf("column width %v", w)
	}
	if got := d2.u.tree.model.CollapsedGroups(); len(got) != 1 || got[0] != app.GroupFavorites {
		t.Fatalf("collapsed groups %v", got)
	}
	// Without the extra tab the snapshots are equal.
	d2.u.closeTab(1, 2)
	s2 := d2.u.Snapshot()
	if !reflect.DeepEqual(s, s2) {
		t.Fatalf("snapshot differs:\n%+v\n%+v", s, s2)
	}
}

func TestSessionStartWithoutFile(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	home := t.TempDir()
	d := newDriver(t)
	d.u.Start(nil, home)
	d.settle()
	if p := d.u.ws.Panes; p[0].Lister().Path != home || p[1].Lister().Path != home || !d.u.ws.Dual {
		t.Fatalf("fresh start: %q %q", p[0].Lister().Path, p[1].Lister().Path)
	}
}

func TestSessionSavedAfterDelay(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "x")
	u := d.u
	u.persist = true
	u.saved = u.Snapshot()
	u.pending = u.saved

	t0 := time.Now()
	tick := func(at time.Duration) { u.sessionTick(layout.Context{Now: t0.Add(at)}) }
	u.ws.ToggleDual()
	tick(0)
	tick(time.Second) // unchanged for 1 s: not yet
	u.saver.wait()
	if _, err := config.Dir(); err != nil {
		t.Fatal(err)
	}
	var s Session
	if err := config.Load(sessionFile, &s, sessionMigrations); err == nil {
		t.Fatal("saved too early")
	}
	tick(3 * time.Second)
	u.saver.wait()
	if err := config.Load(sessionFile, &s, sessionMigrations); err != nil || s.Dual {
		t.Fatalf("not saved: %v (dual %v)", err, s.Dual)
	}
}

func tabPathsUI(p *app.Pane) []string {
	out := make([]string, len(p.Tabs))
	for i, l := range p.Tabs {
		out[i] = l.Path
	}
	return out
}

type fakeHook struct {
	p, set    *WindowPlacement
	activated int
}

func (f *fakeHook) placement() *WindowPlacement    { return f.p }
func (f *fakeHook) setPlacement(p WindowPlacement) { f.set = &p }
func (f *fakeHook) activate()                      { f.activated++ }

func TestSessionWindowPlacement(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "x")
	u := d.u
	u.persist = true
	f := &fakeHook{}
	u.hook = f
	u.saved = u.Snapshot()
	u.pending = u.saved
	if u.saved.Window != nil {
		t.Fatalf("no placement known yet: %+v", u.saved.Window)
	}

	t0 := time.Now()
	u.lastSnap = t0
	f.p = &WindowPlacement{X: 10, Y: 20, Width: 800, Height: 600, Maximized: true}
	u.moved.Store(true)
	u.sessionTick(layout.Context{Now: t0.Add(100 * time.Millisecond)}) // throttled
	u.sessionTick(layout.Context{Now: t0.Add(time.Second)})
	u.sessionTick(layout.Context{Now: t0.Add(4 * time.Second)})
	u.saver.wait()
	var s Session
	if err := config.Load(sessionFile, &s, sessionMigrations); err != nil || s.Window == nil || *s.Window != *f.p {
		t.Fatalf("placement not saved: %v %+v", err, s.Window)
	}

	// A new window keeps it for viewEvent, which applies it to the native
	// window (covered by the win package test).
	u2 := New(func() {}, func(string) {})
	u2.Restore(s)
	if u2.placement == nil || *u2.placement != *f.p {
		t.Fatalf("restored placement %+v", u2.placement)
	}
}

func TestSessionMigrationTree(t *testing.T) {
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	v1 := `{"version": 1, "dual": true, "split": 0.5, "panes": [{"tabs": [{"path": ""}]}, {"tabs": [{"path": ""}]}]}`
	if err := os.WriteFile(filepath.Join(dir, sessionFile), []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	var s Session
	if err := config.Load(sessionFile, &s, sessionMigrations); err != nil {
		t.Fatal(err)
	}
	if s.Version != 2 || s.Tree == nil || !s.Tree.Show || s.Tree.Width != treeDefaultWidth {
		t.Fatalf("migrated %+v tree %+v", s, s.Tree)
	}
}

func TestOpenRemote(t *testing.T) {
	d := newFileDriver(t, "x")
	u := d.u
	f := &fakeHook{}
	u.hook = f
	dir := t.TempDir()
	pane := u.ws.Panes[u.ws.Active]
	before := len(pane.Tabs)
	u.post(func() { u.openRemote([]string{dir}) })
	d.waitFor("the new tab", func() bool { return len(pane.Tabs) > before })
	if len(pane.Tabs) != before+1 || !app.SamePath(u.lister().Path, dir) || f.activated != 1 {
		t.Fatalf("tabs %d→%d path %s activated %d", before, len(pane.Tabs), u.lister().Path, f.activated)
	}
	// Without paths the window only comes to the front.
	u.post(func() { u.openRemote(nil) })
	d.frame()
	if len(pane.Tabs) != before+1 || f.activated != 2 {
		t.Fatal("empty message opened a tab")
	}
	// A path that a tab already shows, in other case and with a trailing
	// separator, makes that tab current instead of opening another (W1b).
	u.post(func() { u.ws.SelectTab(u.ws.Active, 0) })
	d.frame()
	again := strings.ToUpper(dir) + string(filepath.Separator)
	u.post(func() { u.openRemote([]string{again}) })
	d.waitFor("the tab", func() bool { return pane.Current != 0 })
	if len(pane.Tabs) != before+1 || !app.SamePath(u.lister().Path, dir) || f.activated != 3 {
		t.Fatalf("again: tabs %d→%d path %s activated %d", before, len(pane.Tabs), u.lister().Path, f.activated)
	}
}

func TestSessionShowSystem(t *testing.T) {
	// Older sessions have showHidden only: it meant both.
	var old TabState
	if err := json.Unmarshal([]byte(`{"path":"x","showHidden":true}`), &old); err != nil {
		t.Fatal(err)
	}
	if !tabShowSystem(old) {
		t.Fatal("old session: system files should follow showHidden")
	}
	off := false
	if tabShowSystem(TabState{ShowHidden: true, ShowSystem: &off}) {
		t.Fatal("explicit showSystem ignored")
	}

	d := newFileDriver(t, "a")
	l := d.u.lister()
	l.SetShowHidden(true)
	l.SetShowSystem(false)
	ps := d.u.paneState(0)
	if ts := ps.Tabs[ps.Current]; ts.ShowSystem == nil || *ts.ShowSystem || !ts.ShowHidden {
		t.Fatalf("saved %+v", ts)
	}
}

// Configuration files that cannot be read are reported in one dialog; a
// broken session is set aside as session.json.bad, broken favorites and
// tab groups files stay as they are.
func TestStartReportsBrokenConfig(t *testing.T) {
	for _, session := range []string{`{"version": 1, "panes": [`, `{"version": 999}`} {
		dir := t.TempDir()
		config.SetDir(dir)
		t.Cleanup(func() { config.SetDir("") })
		favs := `{"version": 1, "items": [}`
		groups := `{"version": 1, "groups": [`
		for name, data := range map[string]string{sessionFile: session, app.FavoritesFile: favs, tabGroupsFile: groups} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		home := t.TempDir()
		d := newDriver(t)
		d.u.Start(nil, home)
		d.settle()
		d.dialogIs("Configuration")
		text := d.u.dlg.Text
		for _, want := range []string{sessionFile, "session.json.bad", app.FavoritesFile, tabGroupsFile} {
			if !strings.Contains(text, want) {
				t.Errorf("session %q: message lacks %q:\n%s", session, want, text)
			}
		}
		if got, _ := os.ReadFile(filepath.Join(dir, "session.json.bad")); string(got) != session {
			t.Errorf("session.json.bad holds %q", got)
		}
		if _, err := os.Stat(filepath.Join(dir, sessionFile)); err == nil {
			t.Error("the broken session is still in place")
		}
		if got, _ := os.ReadFile(filepath.Join(dir, app.FavoritesFile)); string(got) != favs {
			t.Errorf("favorites.json changed: %q", got)
		}
		if got, _ := os.ReadFile(filepath.Join(dir, tabGroupsFile)); string(got) != groups {
			t.Errorf("tabgroups.json changed: %q", got)
		}
		if p := d.u.ws.Panes[0].Lister(); p.Path != home {
			t.Errorf("fresh start shows %q", p.Path)
		}
	}
}

// Without problems no dialog comes up.
func TestStartNoConfigDialog(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newDriver(t)
	d.u.Start(nil, t.TempDir())
	d.settle()
	if d.u.dlg.IsOpen() {
		t.Fatalf("dialog %q", d.u.dlg.Title)
	}
}
