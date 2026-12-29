package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// wsHarness drives a Workspace like the UI: Update all listers on invalidate.
type wsHarness struct {
	w     *Workspace
	dirty chan struct{}
}

func newWS(t *testing.T) *wsHarness {
	h := &wsHarness{dirty: make(chan struct{}, 1)}
	h.w = NewWorkspace(func() *Lister {
		return NewLister(local.FS{}, func() {
			select {
			case h.dirty <- struct{}{}:
			default:
			}
		})
	})
	t.Cleanup(h.w.Close)
	return h
}

func (h *wsHarness) settle(t *testing.T) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		busy := false
		for _, p := range h.w.Panes {
			for _, l := range p.Tabs {
				l.Update()
				busy = busy || l.Loading || l.Sorting || l.wantSelect != ""
			}
		}
		if !busy {
			return
		}
		select {
		case <-h.dirty:
		case <-deadline:
			t.Fatal("workspace did not settle")
		}
	}
}

func tabPaths(p *Pane) []string {
	out := make([]string, len(p.Tabs))
	for i, l := range p.Tabs {
		out[i] = l.Path
	}
	return out
}

func TestWorkspaceTabs(t *testing.T) {
	root := makeTree(t, 2)
	a, b := filepath.Join(root, "alpha"), filepath.Join(root, "beta")
	h := newWS(t)
	w := h.w
	w.AddTab(0, root, -1, true)
	w.AddTab(1, b, -1, true)
	w.AddTab(0, a, -1, false) // deferred
	h.settle(t)

	p := w.Panes[0]
	if !slices.Equal(tabPaths(p), []string{root, a}) || p.Current != 0 {
		t.Fatalf("tabs %v current %d", tabPaths(p), p.Current)
	}
	if !p.Tabs[1].Deferred() || p.Tabs[1].Len() != 0 {
		t.Fatal("inactive tab must not load")
	}
	if w.Lister().Path != root || w.Other().Path != b {
		t.Fatalf("source %q destination %q", w.Lister().Path, w.Other().Path)
	}

	w.SelectTab(0, 1)
	h.settle(t)
	if p.Tabs[1].Deferred() || !p.Tabs[1].hasPath || p.Tabs[1].Path != a {
		t.Fatalf("selected tab not loaded: %q", p.Tabs[1].Path)
	}
	if !p.Tabs[0].suspended || p.Tabs[1].suspended {
		t.Fatal("only the current tab may be live")
	}

	multi := SortSpec{Key: BySize}.Added(ByName)
	p.Tabs[1].Sort = multi
	p.Tabs[1].FolderSizes = true
	p.Tabs[1].View = ViewList
	w.DuplicateTab(0, 1)
	if !slices.Equal(tabPaths(p), []string{root, a, a}) || p.Current != 2 {
		t.Fatalf("duplicate: %v current %d", tabPaths(p), p.Current)
	}
	if p.Tabs[2].Sort != multi || !p.Tabs[2].FolderSizes || p.Tabs[2].View != ViewList {
		t.Fatalf("duplicate sort %v", p.Tabs[2].Sort.Levels())
	}
	w.MoveTab(0, 0, 2)
	if !slices.Equal(tabPaths(p), []string{a, a, root}) || p.Current != 1 {
		t.Fatalf("move: %v current %d", tabPaths(p), p.Current)
	}
	w.CloseTab(0, 1)
	if !slices.Equal(tabPaths(p), []string{a, root}) || p.Current != 1 { // right neighbour
		t.Fatalf("close: %v current %d", tabPaths(p), p.Current)
	}
	p.Tabs[1].SetLock(LockHard)
	w.CloseOthers(0, 0)
	if len(p.Tabs) != 2 {
		t.Fatal("close others must keep locked tabs")
	}
	w.CloseTab(0, 1)
	if w.CloseTab(0, 0) || len(p.Tabs) != 1 {
		t.Fatal("the last tab must stay")
	}
	h.settle(t)
}

// A new tab for a file shows its folder with the cursor on it, also one
// that loads later; a tab of a saved session does not look for a file.
func TestWorkspaceAddTabFile(t *testing.T) {
	root := makeTree(t, 5)
	file := filepath.Join(root, "file3.txt")
	h := newWS(t)
	w := h.w
	w.AddTab(0, filepath.Join(root, "alpha"), -1, true)
	w.AddTab(1, root, -1, true)
	check := func(what string, l *Lister) {
		t.Helper()
		h.settle(t)
		if e, ok := l.CursorEntry(); l.Missing || l.Path != root || !ok || e.Name != "file3.txt" {
			t.Fatalf("%s: missing %v, path %q, cursor %v %v", what, l.Missing, l.Path, ok, e)
		}
	}
	check("current", w.AddTab(0, file, -1, true))
	l := w.AddTab(0, file, -1, false)
	if !l.Deferred() {
		t.Fatal("background tab loaded")
	}
	w.SelectTab(0, 2)
	check("background", l)

	if runtime.GOOS != "windows" {
		return // open for Linux: listing a file is "not a directory" there, not "not found", and the tab gets no path
	}
	l = w.SetTabs(0, []TabSpec{{Path: file}}, 0)[0]
	h.settle(t)
	if l.Path != file {
		t.Fatalf("session tab: path %q", l.Path)
	}
}

func TestWorkspaceLockedTab(t *testing.T) {
	root := makeTree(t, 2)
	h := newWS(t)
	w := h.w
	l := w.AddTab(0, root, -1, true)
	w.AddTab(1, root, -1, true)
	h.settle(t)

	l.SetLock(LockHard)
	l.Activate(l.findName("beta"))
	h.settle(t)
	p := w.Panes[0]
	if l.Path != root || len(p.Tabs) != 2 || p.Current != 1 || p.Lister().Path != filepath.Join(root, "beta") {
		t.Fatalf("locked: path %q, tabs %v, current %d", l.Path, tabPaths(p), p.Current)
	}
	l.Refresh() // allowed
	h.settle(t)
	if l.Path != root {
		t.Fatal("refresh of a locked tab must work")
	}
}

// A soft locked tab navigates freely and returns to its folder when it is
// left (another tab, a new tab, close others); Back goes where it was.
func TestWorkspaceSoftLock(t *testing.T) {
	root := makeTree(t, 2)
	beta := filepath.Join(root, "beta")
	h := newWS(t)
	w := h.w
	l := w.AddTab(0, root, -1, true)
	other := w.AddTab(0, root, -1, false)
	w.AddTab(1, root, -1, true)
	h.settle(t)
	p := w.Panes[0]

	l.SetLock(LockSoft)
	if l.LockPath != root || !l.Locked() {
		t.Fatalf("lock path %q", l.LockPath)
	}
	l.Activate(l.findName("beta"))
	h.settle(t)
	if l.Path != beta || len(p.Tabs) != 2 {
		t.Fatalf("soft lock must navigate in place: %q, %v", l.Path, tabPaths(p))
	}
	w.SelectTab(0, p.Index(other))
	h.settle(t)
	if l.Path != root {
		t.Fatalf("left: path %q, want %q", l.Path, root)
	}
	if back, _ := l.History(); len(back) == 0 || back[0] != beta {
		t.Fatalf("back list %v", back)
	}
	// Selecting the same tab again, or a tab already at its folder: nothing.
	w.SelectTab(0, p.Index(l))
	if l.ReturnToLock() {
		t.Fatal("return at the lock folder")
	}
	// Opening a new tab leaves it too.
	l.Activate(l.findName("beta"))
	h.settle(t)
	w.DuplicateTab(0, p.Index(l))
	h.settle(t)
	if l.Path != root || p.Lister().Path != beta {
		t.Fatalf("new tab: %q, new %q", l.Path, p.Lister().Path)
	}
	// Close others keeps it (and returns it when it was current).
	w.CloseOthers(0, p.Index(other))
	if p.Index(l) < 0 || p.Index(other) < 0 || len(p.Tabs) != 2 {
		t.Fatalf("close others: %v", tabPaths(p))
	}
	// Locked to This PC, whose path is "".
	w.SelectTab(0, p.Index(l))
	l.Navigate(ThisPC)
	h.settle(t)
	l.SetLock(LockSoft)
	l.Navigate(root)
	h.settle(t)
	w.SelectTab(0, p.Index(other))
	h.settle(t)
	if l.Path != ThisPC {
		t.Fatalf("This PC lock: path %q", l.Path)
	}
	l.SetLock(LockOff)
	if l.LockPath != "" || l.Locked() {
		t.Fatal("unlock")
	}
	h.settle(t)
}

func TestLockNames(t *testing.T) {
	for _, m := range []LockMode{LockOff, LockHard, LockSoft} {
		if LockOf(m.String()) != m {
			t.Errorf("%v: %q", m, m.String())
		}
	}
	if LockOf("bogus") != LockOff {
		t.Error("unknown name")
	}
}

func TestWorkspaceDualAndSuspend(t *testing.T) {
	root := makeTree(t, 1)
	h := newWS(t)
	w := h.w
	w.AddTab(0, root, -1, true)
	r := w.AddTab(1, root, -1, true)
	h.settle(t)
	waitWatched(t, root, 2)
	w.SetActive(1)
	w.ToggleDual()
	if w.Dual || w.Active != 1 || w.Other() != nil || w.Panes[0].Lister().suspended != true {
		t.Fatal("single mode shows the active pane only")
	}
	w.SetActive(0)
	if w.Active != 1 {
		t.Fatal("hidden pane must not become active")
	}

	// A change while suspended shows up after Resume.
	if err := os.WriteFile(filepath.Join(root, "new.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	w.ToggleDual()
	h.settle(t)
	if pos := w.Panes[0].Lister().findName("new.txt"); pos < 0 {
		t.Fatal("resume must refresh")
	}
	deadline := time.Now().Add(5 * time.Second)
	for r.findName("new.txt") < 0 {
		if time.Now().After(deadline) {
			t.Fatal("watched pane should see the new file")
		}
		select {
		case <-h.dirty:
		case <-time.After(50 * time.Millisecond):
		}
		r.Update()
	}
}

func TestHistoryJumps(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	l := h.l
	beta, inner := filepath.Join(root, "beta"), filepath.Join(root, "beta", "inner")
	for _, p := range []string{root, beta, inner} {
		l.Navigate(p)
		h.settle(t)
	}
	back, _ := l.History()
	if !slices.Equal(back, []string{beta, root}) {
		t.Fatalf("back list %v", back)
	}
	l.BackTo(1)
	h.settle(t)
	if _, fwd := l.History(); l.Path != root || !slices.Equal(fwd, []string{beta, inner}) {
		t.Fatalf("back to root: %q, forward %v", l.Path, fwd)
	}
	// The cursor returns where it was when root was left (Navigate from the
	// path bar, with the cursor still on the first entry).
	if l.Entry(l.Cursor).Name != "alpha" {
		t.Fatalf("cursor on %q", l.Entry(l.Cursor).Name)
	}
	l.ForwardTo(1)
	h.settle(t)
	if back, fwd := l.History(); l.Path != inner || len(fwd) != 0 || !slices.Equal(back, []string{beta, root}) {
		t.Fatalf("forward: %q back %v fwd %v", l.Path, back, fwd)
	}
}

// TestWorkspaceMoved: tabs in a moved folder or below follow it, keeping
// cursor and filter; history and lock path are rewritten. Other tabs, also
// one in a folder whose name only starts the same, stay.
func TestWorkspaceMoved(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, filepath.Join("a", "sub"), "ab", "b")
	for _, f := range []string{"f1.txt", "f2.txt", "g.txt"} {
		if err := os.WriteFile(filepath.Join(root, "a", f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, sub, ab := filepath.Join(root, "a"), filepath.Join(root, "a", "sub"), filepath.Join(root, "ab")
	h := newWS(t)
	w := h.w
	l := w.AddTab(0, root, -1, true)
	h.settle(t)
	l.Navigate(sub)
	h.settle(t)
	l.Navigate(a)
	h.settle(t)
	l.SetFilter("f")
	h.settle(t)
	l.Click(l.findName("f2.txt"), false, false)
	// Inactive tabs are suspended and watch nothing: Windows does not move
	// a folder while a folder below it is watched.
	locked := w.AddTab(0, sub, -1, false)
	locked.SetLock(LockHard)
	stay := w.AddTab(1, root, -1, true)
	prefix := w.AddTab(1, ab, -1, false)
	h.settle(t)

	na := filepath.Join(root, "b", "a")
	if err := testtemp.Rename(a, na); err != nil {
		t.Fatal(err)
	}
	w.MovedInOrder([]Move{{spelled(a, strings.ToUpper(a)), na}})
	h.settle(t)
	if l.Path != na || l.Message != "" {
		t.Fatalf("active tab: %q (%s), want %q", l.Path, l.Message, na)
	}
	if e, ok := l.CursorEntry(); !ok || e.Name != "f2.txt" || l.Filter != "f" || len(l.view) != 2 ||
		!slices.Equal(l.SelectedNames(), []string{"f2.txt"}) {
		t.Fatalf("cursor %v %v, filter %q, rows %d, selected %v", e, ok, l.Filter, len(l.view), l.SelectedNames())
	}
	nsub := filepath.Join(na, "sub")
	if back, _ := l.History(); !slices.Equal(back, []string{nsub, root}) {
		t.Fatalf("history %v", back)
	}
	if locked.Path != nsub || locked.LockPath != nsub {
		t.Fatalf("locked tab: path %q lock %q", locked.Path, locked.LockPath)
	}
	w.SelectTab(0, 1) // the suspended tab loads at the new place
	h.settle(t)
	if locked.Path != nsub || locked.Message != "" || locked.Loading {
		t.Fatalf("locked tab shown: %q (%s)", locked.Path, locked.Message)
	}
	if stay.Path != root || prefix.Path != ab {
		t.Fatalf("other tabs moved: %q %q", stay.Path, prefix.Path)
	}
}

// TestWorkspaceRemoved: tabs in a deleted folder or below go to the nearest
// folder that still exists, without a history entry; a lock there moves to
// the parent. A tab whose folder was not deleted after all stays.
func TestWorkspaceRemoved(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, filepath.Join("a", "sub"), filepath.Join("a", "x"), "ab", "x")
	for _, f := range []string{"f1.txt", "f2.txt"} {
		if err := os.WriteFile(filepath.Join(root, "x", f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, sub, ab, x := filepath.Join(root, "a"), filepath.Join(root, "a", "sub"), filepath.Join(root, "ab"), filepath.Join(root, "x")
	h := newWS(t)
	w := h.w
	l := w.AddTab(0, root, -1, true)
	h.settle(t)
	l.Navigate(a)
	h.settle(t)
	locked := w.AddTab(0, sub, -1, false)
	locked.SetLock(LockHard)
	// Shown once and left: loaded and suspended (not only deferred).
	w.SelectTab(0, 1)
	h.settle(t)
	w.SelectTab(0, 0)
	h.settle(t)
	if !locked.suspended || locked.deferred || locked.Path != sub {
		t.Fatalf("locked tab: suspended %v deferred %v path %q", locked.suspended, locked.deferred, locked.Path)
	}
	kept := w.AddTab(1, x, -1, true)
	prefix := w.AddTab(1, ab, -1, false)
	h.settle(t)
	kept.Click(kept.findName("f2.txt"), false, false)
	l.Click(l.findName("x"), false, false) // root has an x too

	// The watched folder itself can be deleted; it is gone once the
	// lister lets go of it.
	if err := testtemp.RemoveAll(a); err != nil {
		t.Fatal(err)
	}
	w.RemovedAll([]string{spelled(a, strings.ToUpper(a)), x}) // the deletion of x failed: it is still there
	h.settle(t)
	if l.Path != root || l.Message != "" {
		t.Fatalf("active tab: %q (%s), want %q", l.Path, l.Message, root)
	}
	if back, _ := l.History(); !slices.Equal(back, []string{root}) {
		t.Fatalf("history %v", back)
	}
	// Cursor and selection of the deleted folder do not carry over.
	if e, ok := l.CursorEntry(); !ok || e.Name != "ab" || len(l.SelectedNames()) != 0 {
		t.Fatalf("cursor %v, selected %v", e, l.SelectedNames())
	}
	if e, ok := kept.CursorEntry(); kept.Path != x || kept.Message != "" || !ok || e.Name != "f2.txt" {
		t.Fatalf("kept tab: %q (%s), cursor %v", kept.Path, kept.Message, e)
	}
	if prefix.Path != ab {
		t.Fatalf("prefix tab moved to %q", prefix.Path)
	}
	if locked.LockPath != root {
		t.Fatalf("lock path %q", locked.LockPath)
	}
	w.SelectTab(0, 1)
	h.settle(t)
	if locked.Path != root || locked.Message != "" {
		t.Fatalf("locked tab shown: %q (%s)", locked.Path, locked.Message)
	}
}

func TestSelectNames(t *testing.T) {
	l := newMemLister(files("a.go", "B.txt", "c.go"))
	if n := l.SelectNames(map[string]bool{"a.go": true, spelled("B.txt", "b.txt"): true, "x": true}); n != 2 {
		t.Fatalf("selected %d", n)
	}
	if !slices.Equal(l.SelectedNames(), []string{"a.go", "B.txt"}) {
		t.Fatalf("%v", l.SelectedNames())
	}
}

func TestWorkspaceMoveTabToPane(t *testing.T) {
	root := makeTree(t, 2)
	beta := filepath.Join(root, "beta")
	h := newWS(t)
	w := h.w
	a := w.AddTab(0, root, -1, true)
	b := w.AddTab(0, beta, -1, true)
	r := w.AddTab(1, root, -1, true)
	h.settle(t)
	p0, p1 := w.Panes[0], w.Panes[1]

	if !w.MoveTabToPane(0, 1, 1, 0) {
		t.Fatal("move refused")
	}
	if p0.Index(b) >= 0 || p0.Current != 0 || p1.Index(b) != 0 || p1.Current != 0 || p1.Index(r) != 1 || w.Active != 1 {
		t.Fatalf("move: left %v current %d, right %v current %d, active %d", tabPaths(p0), p0.Current, tabPaths(p1), p1.Current, w.Active)
	}
	if b.suspended || !r.suspended || a.suspended {
		t.Fatal("sync: the current tabs run, the others are suspended")
	}
	if w.MoveTabToPane(0, 0, 1, 0) || len(p0.Tabs) != 1 {
		t.Fatal("the last tab must not move")
	}
	h.settle(t)
}
