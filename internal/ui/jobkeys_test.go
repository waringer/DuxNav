package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// failedJobView shows a delete of n files that all fail (no rights).
func failedJobView(t *testing.T, n int, ask bool) *jobViewDriver {
	dir := t.TempDir()
	var paths []string
	for k := range n {
		p := filepath.Join(dir, fmt.Sprintf("f%02d.txt", k))
		os.WriteFile(p, nil, 0o644)
		paths = append(paths, p)
	}
	q := job.New(job.Config{
		FS:     deniedFS{},
		Volume: func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
	})
	t.Cleanup(func() { q.Close(5 * time.Second) })
	id := q.Add(job.Spec{Kind: job.Delete, AskErrors: ask, Sources: paths})
	return &jobViewDriver{t: t, q: q, id: id, th: theme.New("")}
}

func (d *jobViewDriver) finished() {
	d.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		for _, i := range d.q.Snapshot() {
			if i.ID == d.id && i.State.Finished() {
				return
			}
		}
		if time.Now().After(deadline) {
			d.t.Fatalf("job %d did not end", d.id)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (d *jobViewDriver) key(n key.Name, mods key.Modifiers) {
	d.router.Queue(key.Event{Name: n, Modifiers: mods, State: key.Press},
		key.Event{Name: n, Modifiers: mods, State: key.Release})
	d.frame()
}

func (d *jobViewDriver) selected() string { return d.v.bottom[d.v.btnSel].label }

// TestJobViewKeys: a job window takes the keyboard. The bottom row is
// selected with ← → and Tab and pressed with Enter, Esc closes the window,
// Ctrl+Tab changes the page and the arrows scroll the error list.
func TestJobViewKeys(t *testing.T) {
	d := failedJobView(t, 40, false)
	d.finished()
	d.frame()
	d.frame()
	d.frame()
	if d.v.tab != tabErrors || d.selected() != "Close" {
		t.Fatalf("tab %d, selected %q; want Errors and Close", d.v.tab, d.selected())
	}

	// The error list scrolls.
	d.key(key.NameDownArrow, 0)
	d.frame()
	if d.v.errList.Position.First != 1 {
		t.Fatalf("↓: first row %d, want 1", d.v.errList.Position.First)
	}
	d.key(key.NameEnd, 0)
	d.frame()
	last := d.v.errList.Position.First
	if last < 10 {
		t.Fatalf("End: first row %d", last)
	}
	d.key(key.NameHome, 0)
	d.frame()
	if d.v.errList.Position.First != 0 {
		t.Fatalf("Home: first row %d", d.v.errList.Position.First)
	}

	// The bottom row.
	d.key(key.NameLeftArrow, 0)
	if d.selected() != "Retry failed" {
		t.Fatalf("←: selected %q", d.selected())
	}
	d.key(key.NameTab, 0)
	if d.selected() != "Close" {
		t.Fatalf("Tab: selected %q", d.selected())
	}
	d.key(key.NameTab, key.ModShift)
	d.key(key.NameReturn, 0)
	if !d.v.retry {
		t.Fatal("Enter on Retry failed did nothing")
	}
	d.v.retry = false

	// Pages.
	d.key(key.NameTab, key.ModShortcut)
	if d.v.tab != tabQueue {
		t.Fatalf("Ctrl+Tab: page %d", d.v.tab)
	}
	d.key(key.NameTab, key.ModShortcut|key.ModShift)
	if d.v.tab != tabErrors {
		t.Fatalf("Ctrl+Shift+Tab: page %d", d.v.tab)
	}

	d.key(key.NameEscape, 0)
	if !d.v.closed {
		t.Fatal("Esc did not close the window")
	}
}

// TestJobViewKeysAfterQuestion: after a question answered in the window,
// the window has the keyboard again.
func TestJobViewKeysAfterQuestion(t *testing.T) {
	d := failedJobView(t, 1, true)
	waitQuestion(t, d.q, d.id)
	d.frame()
	d.frame() // the question takes the focus
	if !d.v.dlg.IsOpen() {
		t.Fatal("no question")
	}
	if d.selected() != "Pause" {
		t.Fatalf("running: selected %q, want Pause", d.selected())
	}
	for d.v.dlg.Buttons[d.v.dlg.Selected()] != "Skip" {
		d.key(key.NameRightArrow, 0) // from Retry, the default
		if d.v.dlg.Selected() == 0 {
			t.Fatalf("no Skip in %v", d.v.dlg.Buttons)
		}
	}
	d.key(key.NameReturn, 0)
	d.finished()
	d.frame()
	d.frame()
	d.frame()
	if d.v.dlg.IsOpen() {
		t.Fatal("question still open")
	}
	d.key(key.NameEscape, 0)
	if !d.v.closed {
		t.Fatal("Esc after the question did not reach the window")
	}
}

// TestJobViewQueueKeys: on the Queue page ↑ ↓ select a row, Ctrl+↑ ↓ move
// its job, Del cancels and Ctrl+Enter starts it; the selection then goes to
// the row at its place.
func TestJobViewQueueKeys(t *testing.T) {
	d, ids := queueDriver(t)
	a, b, c := ids[0], ids[1], ids[2]
	d.frame()
	d.frame()
	check := func(step string, sel int, want ...int) {
		t.Helper()
		d.frame()
		if got := d.order(); !slices.Equal(got, want) {
			t.Fatalf("%s: order %v, want %v", step, got, want)
		}
		if d.v.queueSel != sel {
			t.Fatalf("%s: selected %d, want %d", step, d.v.queueSel, sel)
		}
	}
	d.key(key.NameDownArrow, 0)
	check("↓", a, a, b, c)
	d.key(key.NameDownArrow, 0)
	check("↓↓", b, a, b, c)
	d.key(key.NameDownArrow, key.ModShortcut)
	check("Ctrl+↓", b, a, c, b)
	d.key(key.NameUpArrow, key.ModShortcut)
	d.key(key.NameUpArrow, key.ModShortcut)
	check("Ctrl+↑ twice", b, b, a, c)
	d.key(key.NameEnd, 0)
	check("End", c, b, a, c)
	d.key(key.NameDeleteForward, 0)
	if i := jobInfo(d.q, c); i.State != job.Cancelled {
		t.Fatalf("Del: job state %v", i.State)
	}
	check("Del", a, b, a)
	d.key(key.NameReturn, key.ModShortcut)
	if !slices.Equal(d.v.started, []int{a}) {
		t.Fatalf("Ctrl+Enter: started %v", d.v.started)
	}
	check("Ctrl+Enter", b, b)
	d.key(key.NameReturn, 0) // no row button: nothing (the bottom row is not shown)
	if !slices.Equal(d.v.started, []int{a}) || jobInfo(d.q, d.id).State != job.Running {
		t.Fatalf("Enter: started %v, job %v", d.v.started, jobInfo(d.q, d.id).State)
	}
}

// TestJobViewQueueRowButtons: on the Queue page ← → and Tab choose a button
// of the selected row (over disabled ones), Space and Enter press it. They
// never reach the bottom row, which this page does not show.
func TestJobViewQueueRowButtons(t *testing.T) {
	d, ids := queueDriver(t)
	a, b, c := ids[0], ids[1], ids[2]
	d.frame()
	d.frame()
	bottom := d.v.btnSel
	for _, k := range []key.Name{key.NameTab, key.NameSpace, key.NameReturn, key.NameRightArrow} {
		d.key(k, 0) // no row selected
	}
	if d.v.btnSel != bottom || jobInfo(d.q, d.id).State != job.Running || d.v.queueBtn != 0 {
		t.Fatalf("no row: bottom %d (was %d), job %v, row button %d",
			d.v.btnSel, bottom, jobInfo(d.q, d.id).State, d.v.queueBtn)
	}
	check := func(step string, sel, btn int, want ...int) {
		t.Helper()
		d.frame()
		if got := d.order(); !slices.Equal(got, want) {
			t.Fatalf("%s: order %v, want %v", step, got, want)
		}
		if d.v.queueSel != sel || d.v.queueBtn != btn {
			t.Fatalf("%s: selected %d button %d, want %d button %d", step, d.v.queueSel, d.v.queueBtn, sel, btn)
		}
	}
	d.key(key.NameDownArrow, 0)
	d.key(key.NameSpace, 0) // no row button: nothing
	d.key(key.NameReturn, 0)
	if jobInfo(d.q, d.id).State != job.Running || d.v.btnSel != bottom {
		t.Fatalf("Space, Enter: job %v, bottom %d", jobInfo(d.q, d.id).State, d.v.btnSel)
	}
	check("Space", a, 0, a, b, c)
	d.key(key.NameRightArrow, 0) // ↑ is disabled in the first row
	check("→", a, 2, a, b, c)
	d.key(key.NameTab, 0)
	check("Tab", a, 3, a, b, c)
	d.key(key.NameTab, key.ModShift)
	check("Shift+Tab", a, 2, a, b, c)
	if d.v.btnSel != bottom {
		t.Fatalf("Tab moved the bottom row to %d", d.v.btnSel)
	}
	d.key(key.NameSpace, 0)
	check("Space ↓", a, 2, b, a, c)
	d.key(key.NameReturn, 0)
	check("Enter ↓", a, 2, b, c, a)
	d.key(key.NameSpace, 0) // ↓ is disabled in the last row
	check("Space ↓ at the end", a, 2, b, c, a)
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameSpace, 0)
	check("← Space ↑", a, 1, b, a, c)
	d.key(key.NameHome, 0) // ↑ gives way in the first row
	check("Home", b, 2, b, a, c)
	d.key(key.NameDownArrow, 0)
	check("↓", a, 2, b, a, c)
	for range 3 {
		d.key(key.NameLeftArrow, 0) // ↑, ×, ▶
	}
	check("← ← ←", a, 3, b, a, c)
	d.key(key.NameSpace, 0)
	if !slices.Equal(d.v.started, []int{a}) {
		t.Fatalf("Space ▶: started %v", d.v.started)
	}
	check("Space ▶", c, 3, b, c)
	d.key(key.NameRightArrow, 0)
	d.key(key.NameSpace, 0)
	if i := jobInfo(d.q, c); i.State != job.Cancelled {
		t.Fatalf("Space ×: job state %v", i.State)
	}
	check("Space ×", b, 4, b)
}
