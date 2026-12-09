package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// askDelete asks to delete the cursor entry of the current tab for good:
// the question shows in the tab.
func (d *uiDriver) askDelete() {
	d.t.Helper()
	d.key(key.NameDeleteForward, key.ModShift)
	d.tabDialogIs("Delete permanently")
}

// questionFocused reports whether the question of tab l has the focus.
func (d *uiDriver) questionFocused(l *app.Lister) bool {
	return d.router.Source().Focused(d.u.view(l).ask.dlg.Tag())
}

// A question of a tab locks only that tab: Tab (Focus OTHER) leaves it for
// the other lister, which works; back there the question has the focus
// again and Enter answers it.
func TestTabQuestionOtherListerUsable(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	rec := &fakeRecycle{}
	d.useQueue(rec)
	ws := d.u.ws
	l0 := d.u.lister()
	a := l0.Join("a.txt")
	d.settleFocus()

	d.askDelete()
	if d.u.dlg.IsOpen() || !d.questionFocused(l0) {
		t.Fatalf("window dialog %v, question focused %v", d.u.dlg.IsOpen(), d.questionFocused(l0))
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	if ws.Active != 1 || !d.tv().listFocused {
		t.Fatalf("Tab from the question: active %d, list focused %v", ws.Active, d.tv().listFocused)
	}
	d.key(key.NameDownArrow, 0)
	if ws.Panes[1].Lister().Cursor != 1 {
		t.Fatal("the other lister does not take keys")
	}
	if !d.u.tabAsking(l0) || !d.u.tabItem(d.gtx(), l0).Question {
		t.Fatal("the question went away or is not marked on the tab")
	}

	d.key(key.NameTab, 0)
	d.settleFocus()
	if ws.Active != 0 || !d.questionFocused(l0) {
		t.Fatalf("back: active %d, question focused %v", ws.Active, d.questionFocused(l0))
	}
	d.key(key.NameReturn, 0)
	d.waitFor("deleted", func() bool { return !exists(a) })
	d.settleFocus()
	if d.u.tabAsking(l0) || !d.tv().listFocused {
		t.Fatal("the list should get the focus back after the answer")
	}
}

// Ctrl+Tab leaves a tab with a question, which waits; back there it has
// the focus. Ctrl+W closes the tab from the question: nothing is deleted.
func TestTabQuestionLeaveAndClose(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	rec := &fakeRecycle{}
	d.useQueue(rec)
	ws := d.u.ws
	p := ws.Panes[0]
	l0 := d.u.lister()
	a := l0.Join("a.txt")
	d.key("T", key.ModShortcut) // Tab DUPLICATE
	d.settle()
	d.key(key.NameTab, key.ModShortcut|key.ModShift) // back to the first tab
	d.settleFocus()
	if p.Current != 0 || len(p.Tabs) != 2 {
		t.Fatalf("tab %d of %d", p.Current, len(p.Tabs))
	}

	d.askDelete()
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if p.Current != 1 || !d.tv().listFocused || !d.u.tabAsking(l0) {
		t.Fatalf("Ctrl+Tab: tab %d, list focused %v, asking %v", p.Current, d.tv().listFocused, d.u.tabAsking(l0))
	}
	d.key(key.NameTab, key.ModShortcut|key.ModShift)
	d.settleFocus()
	if p.Current != 0 || !d.questionFocused(l0) {
		t.Fatalf("back: tab %d, question focused %v", p.Current, d.questionFocused(l0))
	}

	d.key("W", key.ModShortcut)
	d.settle()
	if len(p.Tabs) != 1 || p.Index(l0) >= 0 {
		t.Fatal("Ctrl+W in the question did not close the tab")
	}
	if !exists(a) || len(rec.got()) != 0 || d.u.queue().Active() != 0 {
		t.Fatal("closing the tab answered the question")
	}
}

// Closing a tab ends its question and the ones waiting behind it with
// their cancel buttons.
func TestTabQuestionCloseCancels(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u := d.u
	l0 := u.lister()
	d.key("T", key.ModShortcut) // Tab DUPLICATE
	d.settle()
	var got []int
	ask := func() {
		u.askTab(l0, widget.Dialog{Title: "Q", Buttons: []string{"Yes", "No"}, Cancel: 1}, 0,
			func(r widget.DialogResult) { got = append(got, r.Button) })
	}
	ask()
	ask() // waits behind the first
	d.frame()
	if !u.tabAsking(l0) || len(u.view(l0).ask.queue) != 1 {
		t.Fatal("the second question should wait")
	}
	u.closeTab(0, u.ws.Panes[0].Index(l0))
	if len(got) != 2 || got[0] != 1 || got[1] != 1 {
		t.Fatalf("answers %v, want both cancelled", got)
	}
}

// Ctrl+Shift+Q (Tab QUESTION) goes to the tab with a question, also in the
// other lister, and gives it the focus; without a question it is disabled.
func TestTabQuestionGoto(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{})
	u := d.u
	ws := u.ws
	l0 := u.lister()
	if !u.commandDisabled(u.toolbarTarget(), "Tab QUESTION") {
		t.Fatal("Tab QUESTION without a question should be disabled")
	}
	d.settleFocus()
	d.askDelete()
	d.key(key.NameTab, 0)
	d.settleFocus()
	if ws.Active != 1 {
		t.Fatal("Tab did not leave the question")
	}
	if u.commandDisabled(u.toolbarTarget(), "Tab QUESTION") {
		t.Fatal("Tab QUESTION should be enabled")
	}
	d.key("Q", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if ws.Active != 0 || u.lister() != l0 || !d.questionFocused(l0) {
		t.Fatalf("Ctrl+Shift+Q: active %d, question focused %v", ws.Active, d.questionFocused(l0))
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.tabAsking(l0) {
		t.Fatal("Esc did not close the question")
	}
}

// Commands on a tab with a question are disabled, those of the window not;
// drops on the tab and clicks in the folder tree do not reach it.
func TestTabQuestionBlocks(t *testing.T) {
	root := t.TempDir()
	mkdir(t, filepath.Join(root, "sub"))
	// A file: Copy and Move have something to work on.
	if err := os.WriteFile(filepath.Join(root, "sub", "f.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(filepath.Join(root, "sub"))
	d.settle()
	u := d.u
	l0 := u.lister()
	path := l0.Path
	u.askTab(l0, widget.Dialog{Title: "Q", Buttons: []string{"Yes", "No"}, Cancel: 1}, 0, nil)
	d.settleFocus()

	x0 := cmdTarget{p: u.pane(0)}
	x1 := cmdTarget{p: u.pane(1)}
	for _, line := range []string{"Go UP", "Delete", "Copy TO=x", "Move TO=x", "Focus PATH", "Set VIEW=list", "Select ALL", "CommandLine", "Run PATH=x.exe"} {
		if !u.commandDisabled(x0, line) {
			t.Errorf("%s on the asking tab should be disabled", line)
		}
	}
	for _, line := range []string{"Tab NEXT", "Tab NEW", "Focus OTHER", "Settings", "Set DUAL=toggle", "Favorite MANAGE"} {
		if u.commandDisabled(x0, line) {
			t.Errorf("%s should stay enabled", line)
		}
	}
	if u.commandDisabled(x1, "Go UP") {
		t.Error("Go UP in the other lister should stay enabled")
	}
	_ = u.runCommandOn(d.gtx(), x0, "Go UP", nil)
	d.settle()
	if l0.Path != path {
		t.Fatalf("Go UP navigated the asking tab to %s", l0.Path)
	}

	u.treeOpen(&app.Node{Kind: app.NodeDir, Path: root})
	d.settle()
	if l0.Path != path {
		t.Fatalf("a tree click navigated the asking tab to %s", l0.Path)
	}

	m := u.drop.zones.Load()
	pv := u.pane(0).pv
	mid := func(r image.Rectangle) image.Point { return r.Min.Add(r.Max).Div(2) }
	for _, r := range []struct {
		what string
		at   image.Point
	}{
		{"list", mid(pv.listRect.Add(u.paneOrigin[0]))},
		{"path bar", mid(pv.crumbRect.Add(u.paneOrigin[0]))},
		{"tab", mid(pv.tabs.TabRect(0).Add(pv.tabsRect.Min).Add(u.paneOrigin[0]))},
	} {
		if z, ok := m.at(r.at); ok && z.l == l0 {
			t.Errorf("drop zone of the asking tab on its %s", r.what)
		}
	}
	if z, ok := m.at(mid(u.pane(1).pv.listRect.Add(u.paneOrigin[1]))); !ok || z.l != u.ws.Panes[1].Lister() {
		t.Error("the other lister lost its drop zone")
	}
}

// A question of a tab in the background takes neither the tab nor the
// focus; it is marked on the tab and takes the focus when the tab comes.
func TestTabQuestionBackground(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u := d.u
	p := u.ws.Panes[0]
	l0 := u.lister()
	d.key("T", key.ModShortcut) // Tab DUPLICATE
	d.settle()
	d.settleFocus()
	u.askTab(l0, widget.Dialog{Title: "Q", Buttons: []string{"Yes", "No"}, Cancel: 1}, 0, nil)
	d.settleFocus()
	if p.Current != 1 || !d.tv().listFocused || d.questionFocused(l0) {
		t.Fatalf("tab %d, list focused %v, question focused %v", p.Current, d.tv().listFocused, d.questionFocused(l0))
	}
	if !u.tabItem(d.gtx(), l0).Question || u.tabItem(d.gtx(), u.lister()).Question {
		t.Fatal("only the asking tab should be marked")
	}
	d.key(key.NameTab, key.ModShortcut|key.ModShift)
	d.settleFocus()
	if p.Current != 0 || !d.questionFocused(l0) {
		t.Fatalf("tab %d, question focused %v", p.Current, d.questionFocused(l0))
	}
}

// A sequence waits for the question in its tab.
func TestTabQuestionSequence(t *testing.T) {
	d, root := seqDriver(t, "Delete PERMANENT", "CreateFolder NAME=x")
	d.run("Select PATTERN=a.txt")
	d.click(d.toolPoint("Seq"))
	d.tabDialogIs("Delete permanently")
	d.settle()
	if exists(filepath.Join(root, "x")) {
		t.Fatal("the next line did not wait for the question")
	}
	d.key(key.NameReturn, 0)
	d.waitFor("x", func() bool { return isDir(filepath.Join(root, "x")) })
	if exists(filepath.Join(root, "a.txt")) {
		t.Fatal("a.txt not deleted")
	}
}

// A failed navigation is a message in its tab (U3c): the other lister
// stays usable, Return closes it.
func TestTabMessageNavigation(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	ws := d.u.ws
	l0 := d.u.lister()
	d.settleFocus()
	l0.Navigate(filepath.Join(l0.Path, "bad<name"))
	d.tabDialogIs("Error")
	if d.u.dlg.IsOpen() || !d.questionFocused(l0) || !d.u.tabItem(d.gtx(), l0).Question {
		t.Fatalf("window dialog %v, focused %v", d.u.dlg.IsOpen(), d.questionFocused(l0))
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.key(key.NameDownArrow, 0)
	if ws.Active != 1 || ws.Panes[1].Lister().Cursor != 1 {
		t.Fatalf("other lister: active %d, cursor %d", ws.Active, ws.Panes[1].Lister().Cursor)
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if d.u.tabAsking(l0) || !d.tv().listFocused {
		t.Fatal("not closed, or the list has no focus")
	}
}

// "Command failed" comes in the tab of the target; for a command from the
// folder tree in the window.
func TestTabMessageCommandFailed(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u := d.u
	d.settleFocus()
	x := cmdTarget{p: u.pane(u.ws.Active)}
	u.runReported(d.gtx(), x, "Diagnostics")
	d.tabDialogIs("Command failed")
	if u.dlg.IsOpen() || !strings.HasPrefix(d.tq().Text, "Diagnostics\n") {
		t.Fatalf("window dialog %v, text %q", u.dlg.IsOpen(), d.tq().Text)
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()

	x.tree = true
	u.runReported(d.gtx(), x, "Diagnostics")
	d.dialogIs("Command failed")
	if d.tq().IsOpen() {
		t.Fatal("a command from the tree in the tab")
	}
}

// Without a tab a message is a window dialog: no lister (a drop zone of
// the tree) or a tab closed meanwhile.
func TestTabMessageWithoutTab(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u := d.u
	d.settleFocus()
	u.tabError(nil, "Cannot drop", "no lister")
	d.dialogIs("Cannot drop")
	d.key(key.NameReturn, 0)
	d.settleFocus()

	closed := new(app.Lister) // in no pane
	u.tabError(closed, "Error", "closed")
	d.dialogIs("Error")
	if d.tq().IsOpen() {
		t.Fatal("in the tab")
	}
}

// A message in a tab in the background takes neither the tab nor the focus.
func TestTabMessageBackground(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u := d.u
	p := u.ws.Panes[0]
	l0 := u.lister()
	d.key("T", key.ModShortcut) // Tab DUPLICATE
	d.settle()
	d.settleFocus()
	u.tabError(l0, "Error", "in the background")
	d.settleFocus()
	if p.Current != 1 || !d.tv().listFocused || d.questionFocused(l0) || !u.tabAsking(l0) {
		t.Fatalf("tab %d, list focused %v, message focused %v", p.Current, d.tv().listFocused, d.questionFocused(l0))
	}
}

// conflictTabs prepares a copy of a.txt from the active lister into the
// folder of the other lister, where a.txt exists: the job waits for the
// conflict question.
func conflictTabs(t *testing.T) (d *uiDriver, dst string) {
	t.Helper()
	d = newFileDriver(t, "a.txt", "b.txt")
	d.useQueue(&fakeRecycle{})
	dst = t.TempDir()
	if err := os.WriteFile(filepath.Join(dst, "a.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.u.ws.Panes[1].Lister().Navigate(dst)
	d.settle()
	d.settleFocus()
	return d, dst
}

// copyA copies a.txt of the current tab of the active lister with F5.
func (d *uiDriver) copyA() {
	l := d.u.lister()
	l.SelectNames(map[string]bool{"a.txt": true})
	d.u.transfer(d.u.pane(d.u.ws.Active), false)
}

// A conflict of F5 asks in the source tab (U3d), not in the window nor in
// the target; the other lister stays usable.
func TestTabJobConflict(t *testing.T) {
	d, dst := conflictTabs(t)
	ws := d.u.ws
	l0 := d.u.lister()
	d.copyA()
	d.tabDialogIs("File already exists")
	if d.u.dlg.IsOpen() || !d.questionFocused(l0) || d.u.tabAsking(ws.Panes[1].Lister()) {
		t.Fatalf("window dialog %v, focused %v", d.u.dlg.IsOpen(), d.questionFocused(l0))
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	if ws.Active != 1 || !d.tv().listFocused {
		t.Fatal("the other lister does not take the focus")
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.key(key.NameReturn, 0) // Skip
	d.waitFor("job done", func() bool { return d.u.queue().Active() == 0 })
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(b) != "old" || d.u.tabAsking(l0) {
		t.Fatalf("a.txt %q, still asking %v", b, d.u.tabAsking(l0))
	}
}

// Closing the tab does not cancel the job: its question moves to the
// window.
func TestTabJobCloseMovesToWindow(t *testing.T) {
	d, dst := conflictTabs(t)
	d.key("T", key.ModShortcut) // Tab DUPLICATE: the closable tab
	d.settle()
	d.settleFocus()
	d.copyA()
	d.tabDialogIs("File already exists")
	d.key("W", key.ModShortcut) // Tab CLOSE from the question
	d.dialogIs("File already exists")
	if d.u.queue().Active() != 1 || len(d.u.jobs.tabAsks) != 0 {
		t.Fatalf("active %d, in tabs %v", d.u.queue().Active(), d.u.jobs.tabAsks)
	}
	d.key(key.NameReturn, 0) // Skip
	d.waitFor("job done", func() bool { return d.u.queue().Active() == 0 })
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(b) != "old" || d.u.dlg.IsOpen() {
		t.Fatalf("a.txt %q, dialog %v", b, d.u.dlg.IsOpen())
	}
}

// Jobs of two tabs ask at the same time, each in its tab; a job that no
// longer waits (answered elsewhere, cancelled) takes its question back.
func TestTabJobTwoTabs(t *testing.T) {
	d, _ := conflictTabs(t)
	u := d.u
	l0 := u.lister()
	d.copyA()
	d.tabDialogIs("File already exists")
	first := u.queue().LastID()
	d.key("T", key.ModShortcut)
	d.settle()
	d.settleFocus()
	l1 := u.lister()
	d.copyA()
	second := u.queue().LastID()
	d.waitFor("second started", func() bool { return u.queue().StartNow(second) }) // past the lane of the volume
	d.tabDialogIs("File already exists")
	if !u.tabAsking(l0) || !u.tabAsking(l1) || u.dlg.IsOpen() {
		t.Fatalf("asking %v %v, window %v", u.tabAsking(l0), u.tabAsking(l1), u.dlg.IsOpen())
	}
	u.jw.markAnswered(u.jobs.tabAsks[first].key) // as if answered in its window
	u.jobsChanged()
	if u.tabAsking(l0) || !u.tabAsking(l1) {
		t.Fatalf("answered elsewhere: asking %v %v", u.tabAsking(l0), u.tabAsking(l1))
	}
	u.queue().Cancel(second)
	d.waitFor("withdrawn", func() bool { return !u.tabAsking(l1) })
	u.queue().Cancel(first)
	d.waitFor("jobs done", func() bool { return u.queue().Active() == 0 })
	if u.dlg.IsOpen() || len(u.jobs.tabAsks) != 0 {
		t.Fatalf("window %v, in tabs %v", u.dlg.IsOpen(), u.jobs.tabAsks)
	}
}

// A job without a tab (from the folder tree) asks in the window.
func TestTabJobWithoutTab(t *testing.T) {
	d, _ := conflictTabs(t)
	u := d.u
	u.transferTo([]string{u.lister().Join("a.txt")}, u.ws.Panes[1].Lister().Path, false, nil)
	d.waitFor("window dialog", func() bool { return u.dlg.IsOpen() })
	if d.tq().IsOpen() || u.dlg.Title != "File already exists" {
		t.Fatalf("in the tab %v, window %q", d.tq().IsOpen(), u.dlg.Title)
	}
}
