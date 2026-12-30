package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// logsCommands captures the log at level Debug and returns a check that
// line ran exactly once since the last check.
func logsCommands(t *testing.T) func(line string) {
	t.Helper()
	b := captureLog(t)
	dlog.SetLevel(dlog.Debug)
	b.take()
	return func(line string) {
		t.Helper()
		if s := b.take(); strings.Count(s, "command: "+line) != 1 {
			t.Errorf("want one %q in:\n%s", line, s)
		}
	}
}

// TestPathBarRunsGo: a click on a segment and Enter in the path field run
// Go, with any name; a path that cannot be told is still "Cannot open".
func TestPathBarRunsGo(t *testing.T) {
	d := newFileDriver(t, "file.txt")
	u, l := d.u, d.u.lister()
	root := l.Path
	odd := filepath.Join(root, "a {name} 'b' %x")
	if err := os.Mkdir(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	d.settle()
	logged := logsCommands(t)
	enter := func(text string) {
		t.Helper()
		d.settleFocus()
		d.key("L", key.ModShortcut)
		d.frame()
		d.typeText(text)
		d.key(key.NameReturn, 0)
	}
	at := func(path string) {
		t.Helper()
		d.waitFor("navigation to "+path, func() bool { return l.Path == path && !l.Loading })
		d.settleFocus()
	}

	enter(odd)
	at(odd)
	logged("Go PATH=" + command.Quote(odd) + " (key)")

	segs := d.tv().crumb.Segments()
	i := slices.IndexFunc(segs, func(s widget.CrumbSegment) bool { return s.Path == root })
	if i < 0 {
		t.Fatalf("no segment of %s in %v", root, segs)
	}
	d.click(widget.Center(segs[i].Rect.Add(u.panes[0].crumbRect.Min).Add(u.paneOrigin[0])))
	at(root)
	logged("Go PATH=" + command.Quote(root) + " (mouse)")

	enter(filepath.Base(odd)) // relative
	at(odd)
	logged("Go PATH=" + command.Quote(odd) + " (key)")
	enter(`"` + root + `"`)
	at(root)
	logged("Go PATH=" + command.Quote(root) + " (key)")

	l.Navigate(app.ThisPC)
	at(app.ThisPC)
	enter("nowhere")
	d.frame()
	if q := d.tq(); !q.IsOpen() || q.Title != "Cannot open" || !strings.Contains(q.Text, "not a full path") {
		t.Fatalf("relative in This PC: %v %q %q", q.IsOpen(), q.Title, q.Text)
	}
}

// TestPatternBarRunsSelect: the bar runs Select PATTERN; a bad pattern is
// a hint at the field, which stays open.
func TestPatternBarRunsSelect(t *testing.T) {
	d := newFileDriver(t, "a.go", "b.go", "c {x}.txt")
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()
	logged := logsCommands(t)
	open := func(k key.Name, line string) {
		t.Helper()
		d.key(k, key.ModShortcut)
		d.frame()
		logged(line)
	}
	open("+", "Select PROMPT (key)")
	d.typeText("re:(")
	d.key(key.NameReturn, 0)
	d.frame()
	if !tv.pattern.Open || tv.pattern.Hint == "" || l.Message != "" || tv.pattern.Text() != "re:(" {
		t.Fatalf("bad pattern: open %v, hint %q, message %q, text %q", tv.pattern.Open, tv.pattern.Hint, l.Message, tv.pattern.Text())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	open("+", "Select PROMPT (key)")
	d.typeText("* {x}.txt")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if got := l.SelectedNames(); !slices.Equal(got, []string{"c {x}.txt"}) || tv.pattern.Open || !tv.listFocused {
		t.Fatalf("selected %v, open %v, list focused %v", got, tv.pattern.Open, tv.listFocused)
	}
	logged(`Select PATTERN="* {{x}.txt" (key)`)
	l.SelectAll()
	open("-", "Select PROMPT DESELECT (key)")
	d.typeText("*.go")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if got := l.SelectedNames(); !slices.Equal(got, []string{"c {x}.txt"}) {
		t.Fatalf("after deselect: %v", got)
	}
	logged(`Select PATTERN="*.go" DESELECT (key)`)
}

// TestUpdateButtonsRunCommands: the links of About, the line of a newer
// release and the buttons of the settings run About and Update.
func TestUpdateButtonsRunCommands(t *testing.T) {
	updateServer(t, false, nil)
	opener := useFakeOpener(t)
	d, _ := updateDriver(t, `{"version": 1, "update": {"check": false}}`)
	u, p := d.u, &d.u.setPanel
	// INSTALL only says why it does nothing.
	updateAsAdminHook.use(t, func() bool { return true })
	update, news := buttonOf(t, "Update"), buttonOf(t, "What's new")
	pages := 0
	opened := func() {
		t.Helper()
		pages++
		d.waitFor("the page", func() bool { return len(opener.got()) == pages })
		if o := opener.got(); o[pages-1] != testPage(testNewer) {
			t.Fatalf("opened %v", o)
		}
	}
	refused := func() {
		t.Helper()
		d.waitFor("the message", func() bool { return u.dlg.IsOpen() && u.dlg.Title == "Update" })
		d.key(key.NameReturn, 0)
		d.settle()
	}

	d.updatesPage()
	if !p.actionOff[update] || !p.actionOff[news] {
		t.Fatalf("without a release: Update off %v, What's new off %v", p.actionOff[update], p.actionOff[news])
	}
	u.startUpdateCheck(true)
	d.waitFor("the release", func() bool { return u.upd.news.text != "" })
	d.clickRect("×", u.upd.news.closeRect) // clickAction counts without the line
	d.frame()
	logged := logsCommands(t)
	if p.actionOff[update] || p.actionOff[news] {
		t.Fatalf("with a release: Update off %v, What's new off %v", p.actionOff[update], p.actionOff[news])
	}
	d.clickAction(news)
	opened()
	logged("Update PAGE (button)")
	d.clickAction(update)
	refused()
	logged("Update INSTALL (button)")
	d.clickAbout()
	d.dialogIs(i18n.T(aboutTip))
	logged("About (button)")

	d.frame()
	d.clickRect("What's new", u.about.newsAt.Add(u.dlg.BodyOrigin()))
	opened()
	logged("Update PAGE (button)")
	d.clickRect("Update", u.about.installAt.Add(u.dlg.BodyOrigin()))
	refused()
	logged("Update INSTALL (button)")

	u.upd.dismissed, u.settings.Update.Dismissed = "", ""
	d.frame()
	d.clickRect("What's new", u.upd.news.pageRect)
	opened()
	logged("Update PAGE (button)")
	d.clickRect("Update", u.upd.news.actRect)
	refused()
	logged("Update INSTALL (button)")
}

// TestPanelCloseRunsCommand: × of the panels runs PANEL CLOSE, that of
// "Rename" also while the tab shows a question.
func TestPanelCloseRunsCommand(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.settleFocus()
	u, tv := d.u, d.tv()
	logged := logsCommands(t)

	d.runBar("Search PANEL")
	d.settleFocus()
	d.tabTo(&tv.search.close.Clickable)
	logged("Search PANEL (command line)")
	d.key(key.NameSpace, 0)
	d.settleFocus()
	if tv.search.open {
		t.Fatal("Search: still open")
	}
	logged("Search PANEL CLOSE (button)")

	d.runBar("Filter PANEL")
	d.settleFocus()
	d.tabTo(&tv.adv.close.Clickable)
	logged("Filter PANEL (command line)")
	d.key(key.NameSpace, 0)
	d.settleFocus()
	if tv.adv.open {
		t.Fatal("Filter: still open")
	}
	logged("Filter PANEL CLOSE (button)")

	d.runBar("Rename PANEL")
	d.settleFocus()
	logged("Rename PANEL (command line)")
	u.askTab(u.lister(), widget.Dialog{Title: "Q", Buttons: []string{"Yes", "No"}, Cancel: 1}, 0, nil)
	d.settle()
	u.renamePanel.closeBtn.Click()
	d.settle()
	if u.renamePanel.show || !u.tabAsking(u.lister()) {
		t.Fatalf("Rename: shown %v, question %v", u.renamePanel.show, u.tabAsking(u.lister()))
	}
	logged("Rename PANEL CLOSE (button)")

	x := cmdTarget{p: u.pane(0)}
	for line, want := range map[string]bool{
		"Rename PANEL CLOSE": false, "Filter PANEL CLOSE": false, "Search PANEL CLOSE": false,
		"Rename PANEL": true, "Filter PANEL": true, "Search PANEL": true, "Filter CLEAR": true,
	} {
		if got := u.blockedByQuestion(x, line); got != want {
			t.Errorf("%s with a question: blocked %v, want %v", line, got, want)
		}
	}
}
