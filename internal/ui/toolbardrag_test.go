package ui

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// barDragToolbars has a bad button between good ones, a toolbar that
// cannot be read and a second toolbar; the buttons make folders, so a
// click shows.
const barDragToolbars = `{"version": 1, "toolbars": [
	{"name": "A", "buttons": [
		{"text": "One", "command": "CreateFolder NAME=one"},
		{"text": "Bad", "command": "Foo"},
		{"text": "Two", "command": "CreateFolder NAME=two"},
		{"separator": true},
		{"text": "Three", "command": "CreateFolder NAME=three"}
	]},
	{"name": 3},
	{"name": "B", "buttons": [{"text": "Four", "command": "CreateFolder NAME=four"}]}
]}`

// barPoint returns the window position of the shown button text of shown
// toolbar j, at frac of its width (0 its left edge, 1 its right).
func (d *uiDriver) barPoint(j int, text string, frac float32) f32.Point {
	d.t.Helper()
	at := d.u.barRects[j].Min // at the top or the bottom, beside others
	tv := &d.u.toolbars[j]
	k := slices.IndexFunc(tv.def.Buttons, func(b toolButton) bool { return b.Text == text })
	r := tv.bar.Rect(k)
	if k < 0 || r.Empty() {
		d.t.Fatalf("button %q of toolbar %d not shown", text, j)
	}
	return f32.Pt(float32(at.X+r.Min.X)+frac*float32(r.Dx()), float32(at.Y+r.Dy()/2))
}

// altDrag presses at from with mods, drags to to over a point past the
// threshold and, if release, lets go there.
func (d *uiDriver) altDrag(from, to f32.Point, mods key.Modifiers, release bool) {
	d.now += time.Second // never a double click
	b := pointer.ButtonPrimary
	evs := []pointer.Event{
		{Kind: pointer.Move, Source: pointer.Mouse, Position: from, Time: d.now},
		{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: from, Modifiers: mods, Time: d.now},
		{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: from.Add(f32.Pt(6, 0)), Modifiers: mods, Time: d.now},
		{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: to, Modifiers: mods, Time: d.now},
	}
	if release {
		evs = append(evs, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to, Modifiers: mods, Time: d.now})
	}
	for _, e := range evs {
		d.router.Queue(e)
	}
	d.frame()
	d.frame()
}

// barRelease lets go of the pointer at p.
func (d *uiDriver) barRelease(p f32.Point) {
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now})
	d.frame()
	d.frame()
}

// barLabelsOf returns the labels of shown toolbar j.
func barLabelsOf(u *Window, j int) []string { return labels(u.toolbars[j].def.Buttons) }

// savedBarTexts returns the texts of the buttons of toolbar i of the saved
// file, "-" for a separator.
func savedBarTexts(t *testing.T, u *Window, i int) []string {
	t.Helper()
	var out []string
	for _, raw := range savedButtons(t, savedToolbars(t, u), i) {
		var b struct {
			Text      string `json:"text"`
			Separator bool   `json:"separator"`
		}
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Fatalf("%v: %s", err, raw)
		}
		if b.Separator {
			b.Text = "-"
		}
		out = append(out, b.Text)
	}
	return out
}

// TestToolbarAltDrag: Alt-dragging a button marks the gap below the
// pointer and moves it there on release, without running it; the bad
// button keeps its place in the file.
func TestToolbarAltDrag(t *testing.T) {
	d := toolPanelDriver(t, barDragToolbars)
	u := d.u
	root := u.lister().Path
	to := d.barPoint(0, "Two", 0.8)
	d.altDrag(d.barPoint(0, "One", 0.5), to, key.ModAlt, false)
	if bd := u.barDrag; !bd.on || !bd.ok || bd.toBar != 0 || bd.toSlot != 2 {
		t.Fatalf("drag %+v", bd)
	}
	if got := barLabelsOf(u, 0); !slices.Equal(got, []string{"One", "Two", "-", "Three"}) {
		t.Fatalf("moved before the release: %q", got)
	}
	d.barRelease(to)
	if got := barLabelsOf(u, 0); u.barDrag.on || !slices.Equal(got, []string{"Two", "One", "-", "Three"}) {
		t.Fatalf("toolbar %q, drag %+v", got, u.barDrag)
	}
	if got := savedBarTexts(t, u, 0); !slices.Equal(got, []string{"Bad", "Two", "One", "-", "Three"}) {
		t.Errorf("saved %q", got)
	}
	// Dropped on itself, it stays and does not run either.
	d.altDrag(d.barPoint(0, "One", 0.2), d.barPoint(0, "One", 0.9), key.ModAlt, true)
	if got := barLabelsOf(u, 0); !slices.Equal(got, []string{"Two", "One", "-", "Three"}) {
		t.Fatalf("on itself: %q", got)
	}
	d.settle()
	if isDir(filepath.Join(root, "one")) || isDir(filepath.Join(root, "two")) {
		t.Error("a dragged button ran")
	}
}

// TestToolbarDragClick: without Alt a drag moves nothing; Alt and a click
// without moving runs the button.
func TestToolbarDragClick(t *testing.T) {
	d := toolPanelDriver(t, barDragToolbars)
	u := d.u
	root := u.lister().Path
	d.altDrag(d.barPoint(0, "One", 0.5), d.barPoint(0, "Three", 0.8), 0, true)
	if got := barLabelsOf(u, 0); u.barDrag.on || got[0] != "One" {
		t.Fatalf("toolbar %q, drag %+v", got, u.barDrag)
	}
	d.pressMove(d.barPoint(0, "One", 0.5), 0, false, true, key.ModAlt)
	d.waitFor("one", func() bool { return isDir(filepath.Join(root, "one")) })
	if got := barLabelsOf(u, 0); got[0] != "One" {
		t.Fatalf("toolbar %q", got)
	}
}

// TestToolbarDragBars: a button goes into another toolbar; the toolbar
// that cannot be read stays between them in the file.
func TestToolbarDragBars(t *testing.T) {
	d := toolPanelDriver(t, barDragToolbars)
	u := d.u
	to := d.barPoint(1, "Four", 0.2)
	d.altDrag(d.barPoint(0, "Three", 0.5), to, key.ModAlt, true)
	if a, b := barLabelsOf(u, 0), barLabelsOf(u, 1); !slices.Equal(a, []string{"One", "Two", "-"}) || !slices.Equal(b, []string{"Three", "Four"}) {
		t.Fatalf("toolbars %q %q", a, b)
	}
	m := savedToolbars(t, u)
	var bars []json.RawMessage
	if err := json.Unmarshal(m["toolbars"], &bars); err != nil || len(bars) != 3 || compactJSON(t, bars[1]) != `{"name":3}` {
		t.Fatalf("toolbars %s (%v)", m["toolbars"], err)
	}
	if got := savedBarTexts(t, u, 2); !slices.Equal(got, []string{"Three", "Four"}) {
		t.Errorf("saved B %q", got)
	}
}

// TestToolbarDragCancel: Esc ends a drag, a release outside the toolbars
// drops nothing; while the panel edits or a sequence runs, Alt does not
// drag.
func TestToolbarDragCancel(t *testing.T) {
	d := toolPanelDriver(t, barDragToolbars)
	u := d.u
	want := []string{"One", "Two", "-", "Three"}
	to := d.barPoint(0, "Three", 0.8)
	d.altDrag(d.barPoint(0, "One", 0.5), to, key.ModAlt, false)
	d.key(key.NameEscape, 0)
	if u.barDrag.on {
		t.Fatal("Esc did not end the drag")
	}
	d.barRelease(to)
	if got := barLabelsOf(u, 0); !slices.Equal(got, want) {
		t.Fatalf("after Esc %q", got)
	}

	d.altDrag(d.barPoint(0, "One", 0.5), f32.Pt(to.X, 300), key.ModAlt, true)
	if got := barLabelsOf(u, 0); u.barDrag.on || !slices.Equal(got, want) {
		t.Fatalf("outside: %q, drag %+v", got, u.barDrag)
	}

	d.openToolPanel()
	d.toolCursorTo("Three")
	d.toolEdit()
	d.altDrag(d.barPoint(0, "One", 0.5), to, key.ModAlt, false)
	if u.barDrag.on {
		t.Fatal("dragged while editing")
	}
	d.barRelease(to)
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.toolPanel.edit.on {
		t.Fatal("still editing")
	}

	// Sequences are keyed by the place of their button: no drag while one
	// runs (no frame here: the fake one would step).
	u.seqs = append(u.seqs, &cmdSeq{})
	if u.barDragAllowed() {
		t.Error("drag allowed while a sequence runs")
	}
	u.seqs = nil
}

// TestToolbarDragMore: dropped on », a button goes before the first one
// left out.
func TestToolbarDragMore(t *testing.T) {
	var bs []string
	for i := range 30 {
		bs = append(bs, fmt.Sprintf(`{"text": "Button %d", "command": "Select ALL"}`, i))
	}
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [{"name": "A", "buttons": [`+strings.Join(bs, ",")+`]}]}`)
	u := d.u
	b := &u.toolbars[0].bar
	h := b.Hidden()
	if h >= 30 || h < 2 {
		t.Fatalf("first hidden %d", h)
	}
	d.altDrag(d.barPoint(0, "Button 0", 0.5), widget.Center(b.MoreRect()), key.ModAlt, true)
	got := barLabelsOf(u, 0)
	if got[h-1] != "Button 0" || got[h] != fmt.Sprintf("Button %d", h) || got[0] != "Button 1" {
		t.Fatalf("toolbar %q (first hidden %d)", got, h)
	}
}
