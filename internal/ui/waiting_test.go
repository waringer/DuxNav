package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"
)

// heldStat replaces the check of TO: it counts the checks, each waits for a
// value in answer: nil lets it look, an error is its result.
func heldStat(t *testing.T) (n *atomic.Int32, answer chan error) {
	n, answer = &atomic.Int32{}, make(chan error)
	statPathHook.use(t, func(p string) (os.FileInfo, error) {
		n.Add(1)
		err, ok := <-answer
		if !ok {
			// A check that outlives its test ends here: a second look would
			// count in the next test.
			return nil, errors.New("the test has ended")
		}
		if err != nil {
			return nil, err
		}
		return os.Stat(p)
	})
	t.Cleanup(func() { close(answer) })
	return n, answer
}

// waitDriver is a driver with the files a.txt (under the cursor) and b.txt
// and the folder sub.
func waitDriver(t *testing.T) (*uiDriver, string) {
	d, root := runDriver(t, "a.txt", "b.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l := d.u.lister()
	l.Click(l.IndexOf("a.txt"), false, false)
	d.settle()
	return d, root
}

// Enter in the command bar while the line runs starts nothing more, also
// after the line was edited.
func TestCommandBarEnterTwice(t *testing.T) {
	d, root := waitDriver(t)
	n, answer := heldStat(t)
	d.runBar("Copy TO=sub")
	for range 3 {
		d.key(key.NameReturn, 0)
		d.settleFocus()
	}
	d.typeText("x")
	d.key(key.NameReturn, 0)
	d.frames(100 * time.Millisecond)
	if n.Load() != 1 {
		t.Fatalf("%d checks", n.Load())
	}
	answer <- nil
	d.waitFor("copied", func() bool { return exists(filepath.Join(root, "sub", "a.txt")) })
	d.waitFor("bar closed", func() bool { return !d.tv().cmdBar.Open })
}

// The same for the answer of a prompt.
func TestPromptEnterTwice(t *testing.T) {
	d, root := waitDriver(t)
	n, answer := heldStat(t)
	d.runBar("Copy TO={prompt:To}")
	d.answerPrompt("To", "", "sub")
	for range 3 {
		d.key(key.NameReturn, 0)
		d.settleFocus()
	}
	d.typeText("x")
	d.key(key.NameReturn, 0)
	d.frames(100 * time.Millisecond)
	if h := d.tv().promptBar.Hint; n.Load() != 1 || h != "" {
		t.Fatalf("%d checks, hint %q", n.Load(), h)
	}
	answer <- nil
	d.waitFor("copied", func() bool { return exists(filepath.Join(root, "sub", "a.txt")) })
	d.waitFor("bar closed", func() bool { return !d.tv().promptBar.Open && d.u.prompt == nil })
}

// The outcome of a line whose bar lost the focus leaves a bar opened since
// alone.
func TestCommandBarOldOutcome(t *testing.T) {
	d, root := waitDriver(t)
	_, answer := heldStat(t)
	d.runBar("Copy TO=sub")
	d.click(d.rowPoint(d.u.lister().IndexOf("b.txt")))
	d.settleFocus()
	tv := d.tv()
	if tv.cmdBar.Open {
		t.Fatal("open without the focus")
	}
	d.openBar()
	d.typeText("Go UP")
	answer <- nil
	d.waitFor("copied", func() bool { return exists(filepath.Join(root, "sub", "a.txt")) })
	d.frames(100 * time.Millisecond)
	if !tv.cmdBar.Open || tv.cmdBar.Text() != "Go UP" || tv.cmdBar.Hint != "" {
		t.Fatalf("open %v, %q, hint %q", tv.cmdBar.Open, tv.cmdBar.Text(), tv.cmdBar.Hint)
	}
	d.key(key.NameReturn, 0) // it is free to run
	d.settle()
	if d.u.lister().Path != filepath.Dir(root) {
		t.Fatalf("in %q", d.u.lister().Path)
	}
}

// Esc drops the line: neither a job nor a message follows, whatever the
// check answers, and the same line may start again at once.
func TestCommandBarEsc(t *testing.T) {
	for _, c := range []struct {
		name  string
		err   error
		limit time.Duration
	}{{"success", nil, 0}, {"error", errors.New("fake"), 0}, {"time limit", nil, 300 * time.Millisecond}} {
		t.Run(c.name, func(t *testing.T) {
			if c.limit > 0 {
				setLaterLimit(t, c.limit)
			}
			d, root := waitDriver(t)
			n, answer := heldStat(t)
			d.runBar("Copy TO=sub")
			d.waitFor("check", func() bool { return n.Load() == 1 })
			d.closeBar()
			if d.tv().cmdBar.Open || !d.tv().listFocused {
				t.Fatalf("Esc: open %v, list focused %v", d.tv().cmdBar.Open, d.tv().listFocused)
			}
			if c.limit > 0 {
				d.frames(c.limit + 200*time.Millisecond)
			} else {
				answer <- c.err
				d.frames(200 * time.Millisecond)
			}
			if d.tq().IsOpen() || d.u.dlg.IsOpen() || exists(filepath.Join(root, "sub", "a.txt")) {
				t.Fatalf("after Esc: dialog %q, copied %v", d.tq().Text, exists(filepath.Join(root, "sub", "a.txt")))
			}
		})
	}
	d, root := waitDriver(t)
	n, answer := heldStat(t)
	d.runBar("Copy TO=sub")
	d.closeBar()
	d.runBar("Copy TO=sub")
	d.waitFor("second check", func() bool { return n.Load() == 2 })
	answer <- nil
	answer <- nil
	d.waitFor("copied", func() bool { return exists(filepath.Join(root, "sub", "a.txt")) })
	d.waitFor("bar closed", func() bool { return !d.tv().cmdBar.Open })
}

// Enter and Esc in one frame: Esc counts, also with the list of completions
// open. The other way round Esc closes the list and Enter runs the line.
func TestCommandBarEnterEsc(t *testing.T) {
	enter := key.Event{Name: key.NameReturn, State: key.Press}
	esc := key.Event{Name: key.NameEscape, State: key.Press}
	for _, c := range []struct {
		name   string
		list   bool
		first  key.Event
		second key.Event
		open   bool
		checks int32
	}{
		{"no list", false, enter, esc, false, 0},
		{"list", true, enter, esc, false, 0},
		{"list, Esc first", true, esc, enter, true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := waitDriver(t)
			n, _ := heldStat(t)
			d.openBar()
			d.typeText("Copy TO=sub")
			d.waitFor("list", func() bool { l, _ := d.compLabels(); return len(l) > 0 })
			if !c.list {
				d.key(key.NameEscape, 0)
				d.settleFocus()
				if l, _ := d.compLabels(); len(l) != 0 || !d.tv().cmdBar.Open {
					t.Fatalf("list %v, open %v", l, d.tv().cmdBar.Open)
				}
			}
			d.router.Queue(c.first, c.second)
			d.frames(200 * time.Millisecond)
			if d.tv().cmdBar.Open != c.open || n.Load() != c.checks {
				t.Fatalf("open %v, %d checks", d.tv().cmdBar.Open, n.Load())
			}
		})
	}
}

// Esc closes an open list of completions first; the line runs on.
func TestCommandBarEscList(t *testing.T) {
	d, root := waitDriver(t)
	_, answer := heldStat(t)
	d.runBar("Copy TO=sub")
	d.key(key.NameSpace, key.ModCtrl)
	d.waitFor("list", func() bool { l, _ := d.compLabels(); return len(l) > 0 })
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if l, _ := d.compLabels(); len(l) != 0 || !d.tv().cmdBar.Open {
		t.Fatalf("first Esc: list %v, open %v", l, d.tv().cmdBar.Open)
	}
	answer <- nil
	d.waitFor("copied", func() bool { return exists(filepath.Join(root, "sub", "a.txt")) })
}

// Without the focus the bar closes and the line runs on: an error is a
// dialog.
func TestCommandBarFocusLost(t *testing.T) {
	d, _ := waitDriver(t)
	_, answer := heldStat(t)
	d.runBar("Copy TO=sub")
	d.click(d.rowPoint(d.u.lister().IndexOf("b.txt")))
	d.settleFocus()
	answer <- errors.New("fake")
	d.waitFor("dialog", d.tq().IsOpen)
	if !strings.Contains(d.tq().Text, "Copy TO=sub\n") || !strings.Contains(d.tq().Text, "fake") {
		t.Fatalf("dialog %q", d.tq().Text)
	}
}

// loseFocus clicks a row: the open bar closes, its line runs on.
func (d *uiDriver) loseFocus() {
	d.t.Helper()
	d.click(d.rowPoint(d.u.lister().IndexOf("a.txt")))
	d.settleFocus()
	if d.tv().cmdBar.Open || d.tv().promptBar.Open {
		d.t.Fatal("a bar is open without the focus")
	}
}

// The bar tells that its line runs, after busyCursorDelay; the list shows
// nothing then, only the tab is marked. An old error does not hide it.
func TestCommandBarInfo(t *testing.T) {
	d, _ := waitDriver(t)
	_, answer := heldStat(t)
	tv, tabs := d.tv(), &d.u.panes[0].tabs
	d.runBar("Copy TO=sub")
	answer <- errors.New("fake")
	d.waitFor("hint", func() bool { return tv.cmdBar.Hint != "" })
	if strings.Contains(tv.cmdBar.Info, "Running") {
		t.Fatalf("info after the end: %q", tv.cmdBar.Info)
	}
	d.key(key.NameReturn, 0)
	d.frame()
	d.frameAt(-time.Second)
	if tv.cmdBar.Hint != "" || !strings.HasPrefix(tv.cmdBar.Info, "Copy ") || tabs.BusyShown(0) {
		t.Fatalf("early: hint %q, info %q, tab %v", tv.cmdBar.Hint, tv.cmdBar.Info, tabs.BusyShown(0))
	}
	if !tv.cmdRun.woken || tv.loading.waitWoken.IsZero() {
		t.Fatal("no redraw asked for")
	}
	d.frameAt(waitTextAfter + time.Second)
	if s := tv.loading; tv.cmdBar.Info != string(runningInfo) || s.bar || s.waiting != "" || !tabs.BusyShown(0) {
		t.Fatalf("info %q, %+v, tab %v", tv.cmdBar.Info, s, tabs.BusyShown(0))
	}
	d.loseFocus() // now the list shows it
	d.frameAt(waitTextAfter + time.Second)
	if s := tv.loading; !s.bar || s.waiting != "Running Copy TO=sub…" {
		t.Fatalf("closed bar: %+v", s)
	}
}

// The same in the prompt bar; Esc drops its line, too.
func TestPromptInfoEsc(t *testing.T) {
	d, root := waitDriver(t)
	_, answer := heldStat(t)
	tv := d.tv()
	d.runBar("Copy TO={prompt:To}")
	d.answerPrompt("To", "", "sub")
	d.frameAt(-time.Second)
	if tv.promptBar.Info != "" {
		t.Fatalf("early: %q", tv.promptBar.Info)
	}
	d.frameAt(waitTextAfter + time.Second)
	if s := tv.loading; tv.promptBar.Info != string(runningInfo) || s.bar {
		t.Fatalf("info %q, %+v", tv.promptBar.Info, s)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.frameAt(waitTextAfter + time.Second)
	if tv.promptBar.Open || d.u.prompt != nil || tv.loading.bar || d.u.panes[0].tabs.BusyShown(0) {
		t.Fatalf("Esc: open %v, prompt %v, %+v", tv.promptBar.Open, d.u.prompt, tv.loading)
	}
	answer <- nil
	d.frames(200 * time.Millisecond)
	if exists(filepath.Join(root, "sub", "a.txt")) || d.tq().IsOpen() {
		t.Fatalf("after Esc: copied, or dialog %q", d.tq().Text)
	}
}

// A command from a key shows a bar and the mark of the tab, then its line,
// without a scrim; the list stays usable. Loading and opening win over it.
func TestWaitingIndicator(t *testing.T) {
	d, _ := waitDriver(t)
	n, answer := heldStat(t)
	l, s, tabs := d.u.lister(), &d.tv().loading, &d.u.panes[0].tabs
	d.runReported("Copy TO=sub")
	d.waitFor("check", func() bool { return n.Load() == 1 })
	d.frameAt(-time.Second)
	if s.bar || tabs.BusyShown(0) || s.waitWoken.IsZero() {
		t.Fatalf("early: %+v, tab %v", *s, tabs.BusyShown(0))
	}
	d.frameAt(busyCursorDelay + 50*time.Millisecond)
	if !s.bar || s.waiting != "" || !tabs.BusyShown(0) {
		t.Fatalf("bar: %+v, tab %v", *s, tabs.BusyShown(0))
	}
	d.frameAt(waitTextAfter + 50*time.Millisecond)
	if !s.bar || s.waiting != "Running Copy TO=sub…" || s.opening != "" || s.box.Empty() {
		t.Fatalf("text: %+v", *s)
	}
	d.skew = time.Minute
	d.click(d.rowPoint(l.IndexOf("b.txt")))
	d.skew = 0
	if l.Cursor != l.IndexOf("b.txt") {
		t.Fatalf("cursor %d", l.Cursor)
	}
	end, _ := l.BeginOpen("x.txt", true)
	d.frameAt(time.Minute)
	if s.unopened == "" || s.waiting != "" {
		t.Fatalf("opening: %+v", *s)
	}
	end()
	answer <- nil
	d.waitFor("ended", func() bool { return len(d.tv().waiting) == 0 })
	d.frameAt(time.Minute)
	if s.bar || s.waiting != "" || !s.box.Empty() || tabs.BusyShown(0) {
		t.Fatalf("ended: %+v", *s)
	}
}

// Loading a folder wins over a waiting command.
func TestWaitingWhileLoading(t *testing.T) {
	d, slow, g := loadDriver(t)
	_, answer := heldStat(t)
	d.runReported(`Copy "` + slow + `" TO=x`)
	g.hold()
	d.u.lister().Navigate(slow)
	d.frameAt(time.Minute)
	if s := d.tv().loading; !s.bar || s.opening != slow || s.waiting != "" {
		t.Fatalf("%+v", s)
	}
	g.release()
	answer <- errors.New("fake")
	d.settle()
}

// The same line on the same entries starts once while it waits, silently;
// on others, or with another folder in the other lister, it starts again.
func TestWaitingOnce(t *testing.T) {
	d, dest := dualFileDriver(t, "a.txt", "b.txt")
	d.settle()
	n, answer := heldStat(t)
	l, o := d.u.lister(), d.u.ws.Panes[1].Lister()
	mkdir(t, filepath.Join(dest, "sub"))
	l.Click(l.IndexOf("a.txt"), false, false)
	const line = "Copy TO={dest}"
	checks := func(want int32) {
		t.Helper()
		d.frames(100 * time.Millisecond)
		if n.Load() != want || d.tq().IsOpen() {
			t.Fatalf("%d checks, want %d; dialog %q", n.Load(), want, d.tq().Text)
		}
	}
	for range 3 {
		d.runReported(line)
	}
	checks(1)
	l.Click(l.IndexOf("b.txt"), false, false)
	d.runReported(line)
	d.runReported(line)
	checks(2)
	o.Navigate(filepath.Join(dest, "sub"))
	d.settle()
	d.runReported(line)
	checks(3)
	for range 3 {
		answer <- errors.New("fake")
	}
	d.waitFor("ended", func() bool { return len(d.tv().waiting) == 0 })
	d.waitFor("dialog", d.tq().IsOpen)
}

// In the bar the second start is refused with its own words.
func TestWaitingHint(t *testing.T) {
	d, _ := waitDriver(t)
	heldStat(t)
	d.runReported("Copy TO=sub")
	d.runBar("Copy TO=sub")
	if h := d.tv().cmdBar.Hint; h != "Copy is still running" {
		t.Fatalf("hint %q", h)
	}
}

// A sequence whose line waits elsewhere already ends silently.
func TestWaitingEndsSequence(t *testing.T) {
	d, root := seqDriver(t, "Copy TO=sub", "CreateFolder NAME=y")
	heldStat(t)
	l := d.u.lister()
	l.Click(l.IndexOf("a.txt"), false, false)
	d.runReported("Copy TO=sub")
	d.u.runLines(d.gtx(), seqKey{}, cmdLines{"Copy TO=sub", "CreateFolder NAME=y"})
	d.frames(100 * time.Millisecond)
	if len(d.u.seqs) != 0 || d.tq().IsOpen() || exists(filepath.Join(root, "y")) {
		t.Fatalf("%d sequences, dialog %q", len(d.u.seqs), d.tq().Text)
	}
}

// A prompt of a sequence: once its line runs, losing the focus lets the
// sequence go on, an error then ends it with a dialog; Esc ends it.
func TestPromptSequenceFocus(t *testing.T) {
	for _, c := range []struct {
		name   string
		err    error
		esc    bool
		folder bool // the line after it ran
		dialog bool
	}{{"success", nil, false, true, false}, {"error", errors.New("fake"), false, false, true}, {"esc", nil, true, false, false}} {
		t.Run(c.name, func(t *testing.T) {
			d, root := seqDriver(t, "Copy TO={prompt:To}", "CreateFolder NAME=y")
			d.settle()
			n, answer := heldStat(t)
			l := d.u.lister()
			l.Click(l.IndexOf("a.txt"), false, false)
			d.click(d.toolPoint("Seq"))
			d.waitFor("prompt", func() bool { return d.tv().promptBar.Open })
			d.settleFocus()
			d.answerPrompt("To", "", "sub")
			d.waitFor("check", func() bool { return n.Load() == 1 })
			if c.esc {
				d.key(key.NameEscape, 0)
				d.settleFocus()
				if len(d.u.seqs) != 0 {
					t.Fatal("Esc: the sequence still runs")
				}
			} else {
				d.loseFocus()
				if len(d.u.seqs) != 1 {
					t.Fatal("the sequence ended with the focus")
				}
			}
			answer <- c.err
			d.waitFor("sequence ended", func() bool { return len(d.u.seqs) == 0 })
			d.frames(200 * time.Millisecond)
			if exists(filepath.Join(root, "y")) != c.folder || d.tq().IsOpen() != c.dialog {
				t.Fatalf("y %v, dialog %v %q", exists(filepath.Join(root, "y")), d.tq().IsOpen(), d.tq().Text)
			}
		})
	}
}

// A prompt that takes the place of one whose line runs leaves its sequence
// alone.
func TestPromptReplacedRunning(t *testing.T) {
	d, root := seqDriver(t, "Copy TO={prompt:To}", "CreateFolder NAME=y")
	d.settle()
	n, answer := heldStat(t)
	l := d.u.lister()
	l.Click(l.IndexOf("a.txt"), false, false)
	d.click(d.toolPoint("Seq"))
	d.waitFor("prompt", func() bool { return d.tv().promptBar.Open })
	d.settleFocus()
	d.answerPrompt("To", "", "sub")
	d.waitFor("check", func() bool { return n.Load() == 1 })
	d.u.runReported(d.gtx(), d.u.toolbarTarget(), "CreateFolder NAME={prompt:Other}")
	if len(d.u.seqs) != 1 || d.u.prompt == nil || d.u.prompt.label != "Other" {
		t.Fatalf("%d sequences, prompt %+v", len(d.u.seqs), d.u.prompt)
	}
	d.settleFocus()
	d.key(key.NameEscape, 0)
	answer <- nil
	d.waitFor("next line", func() bool { return exists(filepath.Join(root, "y")) })
}
