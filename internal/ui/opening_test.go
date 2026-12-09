package ui

import (
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
)

// frameAt renders a frame skew in the future.
func (d *uiDriver) frameAt(skew time.Duration) {
	d.skew = skew
	d.frame()
	d.skew = 0
}

func (d *uiDriver) noneOpening() bool { _, _, ok := d.u.lister().Unopened(); return !ok }

// heldOpener replaces how files are opened: it counts and waits for a value
// in answer.
func heldOpener(t *testing.T) (n *atomic.Int32, answer chan error) {
	n, answer = &atomic.Int32{}, make(chan error)
	app.SetFileOpener(func(string) error { n.Add(1); return <-answer })
	t.Cleanup(func() { app.SetFileOpener(func(string) error { return nil }) })
	return n, answer
}

// checkOpening checks the indicator at once, after openBarAfter and after
// openTextAfter for the name being opened.
func (d *uiDriver) checkOpening(what, name string) {
	d.t.Helper()
	if openBarAfter != 2*time.Second || openTextAfter != 10*time.Second {
		d.t.Fatal(openBarAfter, openTextAfter)
	}
	s, tabs := &d.tv().loading, &d.u.panes[0].tabs
	d.frameAt(openBarAfter - 500*time.Millisecond)
	if s.bar || s.unopened != "" || tabs.BusyShown(0) {
		d.t.Fatalf("%s, early: %+v, tab %v", what, *s, tabs.BusyShown(0))
	}
	if s.openWoken.IsZero() {
		d.t.Fatalf("%s: no redraw asked for", what)
	}
	d.frameAt(openBarAfter + 50*time.Millisecond)
	if !s.bar || s.unopened != "" || s.opening != "" || !tabs.BusyShown(0) {
		d.t.Fatalf("%s, bar: %+v, tab %v", what, *s, tabs.BusyShown(0))
	}
	d.frameAt(openTextAfter + 50*time.Millisecond)
	if !s.bar || s.unopened != "Windows has not opened "+name+" yet…" || s.opening != "" || s.box.Empty() || !tabs.BusyShown(0) {
		d.t.Fatalf("%s, text: %+v, tab %v", what, *s, tabs.BusyShown(0))
	}
	if list := d.u.panes[0].listRect; s.box.Min.Y < d.tv().list.HeaderHeight() || s.box.Max.X > list.Dx() || s.box.Max.Y > list.Dy() {
		d.t.Fatalf("%s: box %v in a list of %v", what, s.box, list.Size())
	}
	if d.u.dlg.IsOpen() {
		d.t.Fatalf("%s: dialog %q", what, d.u.dlg.Text)
	}
}

func (d *uiDriver) checkNotOpening(what string) {
	d.t.Helper()
	d.waitFor(what+" answered", d.noneOpening)
	d.frameAt(time.Minute)
	if s := d.tv().loading; s.bar || s.unopened != "" || !s.box.Empty() || d.u.panes[0].tabs.BusyShown(0) {
		d.t.Fatalf("%s, ended: %+v", what, s)
	}
}

// While Windows does not open a file, the bar and then a text show it; the
// list stays usable and both go with the answer, an error is a dialog.
func TestOpeningIndicator(t *testing.T) {
	d, root := runDriver(t, "a.txt", "b.txt")
	n, answer := heldOpener(t)
	l := d.u.lister()
	l.Activate(l.IndexOf("a.txt"))
	d.waitFor("opening", func() bool { return n.Load() == 1 })
	d.checkOpening("activate", "a.txt")
	// Clicks reach the list under the text.
	d.skew = openTextAfter + time.Second
	d.click(d.rowPoint(l.IndexOf("b.txt")))
	d.skew = 0
	if l.Cursor != l.IndexOf("b.txt") || l.SelFiles != 1 {
		t.Fatalf("cursor %d, %d selected", l.Cursor, l.SelFiles)
	}
	// It stays in another folder.
	l.Navigate(filepath.Join(root, "sub"))
	d.settle()
	if d.noneOpening() {
		t.Fatal("ended by navigating")
	}
	d.frameAt(openTextAfter + time.Second)
	if d.tv().loading.unopened == "" {
		t.Fatal("not shown in another folder")
	}
	answer <- errors.New("fake")
	d.checkNotOpening("activate")
	if !d.tq().IsOpen() || !strings.Contains(d.tq().Text, "Cannot open a.txt: fake") {
		t.Fatalf("dialog %q", d.tq().Text)
	}
}

// Loading wins over opening: only one text.
func TestOpeningWhileLoading(t *testing.T) {
	d, slow, g := loadDriver(t)
	_, answer := heldOpener(t)
	l := d.u.lister()
	end, _ := l.BeginOpen("x.txt", true)
	g.hold()
	l.Navigate(slow)
	d.frameAt(openTextAfter + time.Second)
	if s := d.tv().loading; !s.bar || s.opening != slow || s.unopened != "" {
		t.Fatalf("%+v", s)
	}
	g.release()
	end()
	close(answer)
	d.settle()
	d.checkNotOpening("loading")
}

// A hidden tab keeps its mark; the shown one has no bar.
func TestOpeningOtherTab(t *testing.T) {
	d, root := runDriver(t, "a.txt")
	u := d.u
	end, _ := u.lister().BeginOpen(filepath.Join(root, "a.txt"), true)
	u.addTab(0, root, 0, true, u.lister())
	d.settle()
	d.frameAt(openTextAfter + time.Second)
	tabs := &u.panes[0].tabs
	if s := d.tv().loading; s.bar || !tabs.BusyShown(0) || tabs.BusyShown(1) {
		t.Fatalf("%+v, tabs %v %v", s, tabs.BusyShown(0), tabs.BusyShown(1))
	}
	end()
	d.frameAt(openTextAfter + time.Second)
	if tabs.BusyShown(0) {
		t.Fatal("mark stays")
	}
}

// Open PATH shows the same and does not open twice, also not after Enter;
// with NEWTAB, which never opens a file, it runs each time.
func TestOpenPathWaits(t *testing.T) {
	d, root := runDriver(t, "a.txt")
	n, answer := heldOpener(t)
	file := filepath.Join(root, "a.txt")
	line := "Open PATH=" + command.Quote(file)
	for range 3 {
		d.runReported(line)
	}
	l := d.u.lister()
	l.Activate(l.IndexOf("a.txt"))
	d.waitFor("opening", func() bool { return n.Load() == 1 })
	d.checkOpening("Open PATH", "a.txt")
	if n.Load() != 1 {
		t.Fatalf("opened %d times", n.Load())
	}
	d.runReported(line + " NEWTAB")
	d.waitFor("error", func() bool { return d.tq().IsOpen() })
	if !strings.Contains(d.tq().Text, "need a folder") {
		t.Fatalf("dialog %q", d.tq().Text)
	}
	d.key(key.NameReturn, 0) // the message in the tab blocks Open (U3c)
	d.frame()
	answer <- nil
	d.checkNotOpening("Open PATH")
	d.runReported(line)
	d.waitFor("again", func() bool { return n.Load() == 2 })
	answer <- nil
	d.checkNotOpening("again")
}

// Run shows it too, starts as often as asked to; not with ADMIN, which
// waits for the UAC prompt.
func TestRunWaits(t *testing.T) {
	d, _ := runDriver(t, "a.txt")
	release := make(chan struct{})
	calls := holdRun(t, func() error { <-release; return nil })
	d.runReported("Run PATH=x.exe ADMIN")
	d.waitFor("admin", func() bool { return len(calls()) == 1 })
	if !d.noneOpening() {
		t.Fatal("ADMIN shown")
	}
	d.frameAt(time.Minute)
	if d.tv().loading.bar {
		t.Fatal("ADMIN: bar")
	}
	for range 2 {
		d.runReported("Run PATH=tool.exe")
	}
	d.waitFor("started", func() bool { return len(calls()) == 3 })
	d.checkOpening("Run", "tool.exe")
	close(release)
	d.checkNotOpening("Run")
}
