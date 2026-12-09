package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// barsSig returns the toolbars as "name:row" with b for the bottom, r for
// the right and h for hidden; "!" for one that cannot be read.
func barsSig(bars []toolbarState) string {
	rows := barRowsOf(bars)
	var out []string
	for i, tb := range bars {
		if tb.err != nil {
			out = append(out, "!")
			continue
		}
		s := fmt.Sprintf("%s:%d", tb.name, rows[i])
		if tb.bottom {
			s += "b"
		}
		if tb.right {
			s += "r"
		}
		if tb.hidden {
			s += "h"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// barsOfSig builds toolbars from words: a name, then s for "same", b for
// the bottom, r for the right, h for hidden; "!" cannot be read.
func barsOfSig(sig string) []toolbarState {
	var bars []toolbarState
	for _, w := range strings.Fields(sig) {
		if w == "!" {
			bars = append(bars, toolbarState{err: errors.New("bad")})
			continue
		}
		tb := toolbarState{name: w[:1]}
		for _, f := range w[1:] {
			switch f {
			case 's':
				tb.sameRow = true
			case 'b':
				tb.bottom = true
			case 'r':
				tb.right = true
			case 'h':
				tb.hidden = true
			}
		}
		bars = append(bars, tb)
	}
	return bars
}

// TestPlaceBar: a toolbar goes into the row of another, last in it (so it
// lies on top), or into a row of its own; the rows of the others stay,
// hidden ones too.
func TestPlaceBar(t *testing.T) {
	const base = "A Bs C Dsr Eb Fsb" // A B | C D(right) | E F at the bottom
	for _, c := range []struct {
		name, bars string
		from       int
		p          barPlace
		want       string
		changed    bool
	}{
		{"into the row of A, last; D starts its row", base, 2, barPlace{ref: 0},
			"A:0 B:0 C:0 D:1r E:2b F:2b", true},
		{"into the row of A, left now", base, 3, barPlace{ref: 0},
			"A:0 B:0 D:0 C:1 E:2b F:2b", true},
		{"by B, at the right", base, 2, barPlace{ref: 1, right: true},
			"A:0 B:0 C:0r D:1r E:2b F:2b", true},
		{"into a bottom row", base, 0, barPlace{ref: 4},
			"B:0 C:1 D:1r E:2b F:2b A:2b", true},
		{"new row after the bottom one, B starts", base, 0, barPlace{newRow: true, ref: 4, after: true},
			"B:0 C:1 D:1r E:2b F:2b A:3b", true},
		{"new row before C's", base, 5, barPlace{newRow: true, ref: 2},
			"A:0 B:0 F:1 C:2 D:2r E:3b", true},
		{"new row before its own", base, 1, barPlace{newRow: true, ref: 0},
			"B:0 A:1 C:2 D:2r E:3b F:3b", true},
		{"beside itself: the alignment", base, 1, barPlace{ref: 1, right: true},
			"A:0 B:0r C:1 D:1r E:2b F:2b", true},
		{"new row after its row, behind a hidden one", "A Hsh C", 2, barPlace{newRow: true, ref: 0, after: true},
			"A:0 H:0h C:1", false},
		{"into the row of A, behind the hidden one", "A Hsh C", 2, barPlace{ref: 0},
			"A:0 H:0h C:0", true},
		{"alone: a new row by its own stays", "A Hsh C", 2, barPlace{newRow: true, ref: 2},
			"A:0 H:0h C:1", false},
		{"new row before a start by position", "A Bsb C", 2, barPlace{newRow: true, ref: 1},
			"A:0 C:1b B:2b", true},
		{"over one that cannot be read", "A ! Bs", 2, barPlace{newRow: true, ref: 0},
			"B:0 A:1 !", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := toolbarsState{bars: barsOfSig(c.bars)}
			_, changed := s.placeBar(c.from, c.p)
			if got := barsSig(s.bars); got != c.want || changed != c.changed {
				t.Errorf("got %q (changed %v), want %q (%v)", got, changed, c.want, c.changed)
			}
		})
	}
}

// moveToolbars has A and B in one row at the top, C below them and D at
// the bottom.
const moveToolbars = `{"version": 1, "toolbars": [
	{"name": "A", "buttons": [{"text": "One", "command": "CreateFolder NAME=one"}]},
	{"name": "B", "row": "same", "buttons": [{"text": "Two", "command": "CreateFolder NAME=two"}]},
	{"name": "C", "buttons": [{"text": "Three", "command": "CreateFolder NAME=three"}]},
	{"name": "D", "position": "bottom", "buttons": [{"text": "Four", "command": "CreateFolder NAME=four"}]}
]}`

// gripPoint returns the window position of the grip of shown toolbar j.
func (d *uiDriver) gripPoint(j int) f32.Point {
	r := d.u.barRects[j]
	return f32.Pt(float32(r.Min.X+d.u.toolbars[j].bar.GripX()+3), float32(r.Min.Y+r.Dy()/2))
}

// savedLayout returns the saved toolbars as "name row position align"
// with "-" for a field not written.
func savedLayout(t *testing.T, u *Window) []string {
	t.Helper()
	names, rows := savedField(t, u, "name"), savedField(t, u, "row")
	pos, align := savedField(t, u, "position"), savedField(t, u, "align")
	var out []string
	for i := range names {
		out = append(out, strings.Join([]string{names[i], rows[i], pos[i], align[i]}, " "))
	}
	return out
}

// TestToolbarGripShown: a move with Alt over a toolbar shows the grips of
// all, a move without Alt hides them; not while the panel edits.
func TestToolbarGripShown(t *testing.T) {
	d := toolPanelDriver(t, moveToolbars)
	u := d.u
	move := func(p f32.Point, mods key.Modifiers) {
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Modifiers: mods, Time: d.now})
		d.frame()
		d.frame()
	}
	grips := func() []bool {
		var out []bool
		for _, tv := range u.toolbars {
			out = append(out, tv.bar.Grip)
		}
		return out
	}
	move(d.barPoint(2, "Three", 0.5), key.ModAlt)
	if got := grips(); !slices.Equal(got, []bool{true, true, true, true}) {
		t.Fatalf("grips with Alt %v", got)
	}
	move(d.barPoint(2, "Three", 0.5), 0)
	if got := grips(); slices.Contains(got, true) {
		t.Fatalf("grips without Alt %v", got)
	}
	d.openToolPanel()
	d.toolCursorTo("C")
	d.toolEdit()
	move(d.barPoint(2, "Three", 0.5), key.ModAlt)
	if got := grips(); slices.Contains(got, true) {
		t.Fatalf("grips while editing %v", got)
	}
}

// TestToolbarMoveDrag: a toolbar dragged by its grip with Alt goes beside
// another, to the right of a row, into a row of its own and to the bottom;
// Esc ends the drag without moving it.
func TestToolbarMoveDrag(t *testing.T) {
	// At the right edge of the buttons of A: right behind A, B moves aside.
	d := toolPanelDriver(t, moveToolbars)
	u := d.u
	_, hiA := d.buttonSpan(0)
	to := d.barPoint(0, "One", 0.97)
	d.altDrag(d.gripPoint(2), to, key.ModAlt, false)
	if bm := u.barMove; !bm.on || !bm.ok || bm.to.newRow || bm.to.ref != 0 || bm.to.right || bm.to.line.Empty() {
		t.Fatalf("while dragging %+v", bm)
	}
	d.barRelease(to)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "B same - -", "C same - -", "D - bottom -"}) {
		t.Fatalf("beside A %q", got)
	}
	if rs := u.barRects; rs[0].Min.Y != rs[1].Min.Y || rs[1].Min.Y != rs[2].Min.Y {
		t.Fatalf("rects %v", rs)
	}
	loC, hiC := d.buttonSpan(2)
	if loB, _ := d.buttonSpan(1); loC != hiA+1 || loB != hiC+1 {
		t.Fatalf("beside A: C from %d to %d, B from %d; A ends at %d", loC, hiC, loB, hiA)
	}

	// The right half of the free part of the row: at the right.
	d = toolPanelDriver(t, moveToolbars)
	u = d.u
	r := u.barRects[1] // B owns the free part
	to = f32.Pt(float32(r.Max.X-5), float32(r.Min.Y+r.Dy()/2))
	d.altDrag(d.gripPoint(2), to, key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "B same - -", "C same - right", "D - bottom -"}) {
		t.Fatalf("free part %q", got)
	}

	// The upper quarter of the row of A: D in a row of its own at the top.
	d = toolPanelDriver(t, moveToolbars)
	u = d.u
	r = u.barRects[0]
	to = f32.Pt(500, float32(r.Min.Y+2))
	d.altDrag(d.gripPoint(3), to, key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"D - - -", "A - - -", "B same - -", "C - - -"}) {
		t.Fatalf("new row %q", got)
	}

	// Beside D at the bottom: B starts the row of A's place.
	d = toolPanelDriver(t, moveToolbars)
	u = d.u
	d.altDrag(d.gripPoint(0), d.barPoint(3, "Four", 0.8), key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"B - - -", "C - - -", "D - bottom -", "A same bottom -"}) {
		t.Fatalf("to the bottom %q", got)
	}

	// Esc: nothing moves.
	d = toolPanelDriver(t, moveToolbars)
	u = d.u
	to = d.barPoint(3, "Four", 0.8)
	d.altDrag(d.gripPoint(0), to, key.ModAlt, false)
	d.key(key.NameEscape, 0)
	if u.barMove.on {
		t.Fatal("Esc did not end the drag")
	}
	d.barRelease(to)
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two", "Three", "Four"}) || u.barRects[3].Min.Y == u.barRects[0].Min.Y {
		t.Fatalf("after Esc %q", got)
	}
}
