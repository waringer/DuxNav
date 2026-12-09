package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
)

// savedOffsets returns the offset of each saved toolbar as written, "-"
// if not written.
func savedOffsets(t *testing.T, u *Window) []string {
	t.Helper()
	var bars []map[string]json.RawMessage
	if err := json.Unmarshal(savedToolbars(t, u)["toolbars"], &bars); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range bars {
		v := "-"
		if raw, ok := b["offset"]; ok {
			v = string(raw)
		}
		out = append(out, v)
	}
	return out
}

// buttonSpan returns where the buttons of shown toolbar j stand (window x).
func (d *uiDriver) buttonSpan(j int) (lo, hi int) {
	return d.u.barButtonSpan(j, d.u.barRects[j])
}

// gapPoint returns the window point at x in the middle of the row of shown
// toolbar j, by the grip: the pointer is 3 px right of where the buttons of
// the dragged toolbar will start (gripPoint).
func (d *uiDriver) gapPoint(j, x int) f32.Point {
	r := d.u.barRects[j]
	return f32.Pt(float32(x+3), float32(r.Min.Y+r.Dy()/2))
}

// barRowPoint returns the window point at x in the middle of the row of shown
// toolbar j.
func (d *uiDriver) barRowPoint(j, x int) f32.Point {
	r := d.u.barRects[j]
	return f32.Pt(float32(x), float32(r.Min.Y+r.Dy()/2))
}

// detailOf returns the detail label of toolbar name on the page Toolbars.
func detailOf(u *Window, name, label string) string {
	for _, r := range u.toolPanelRows() {
		if r.kind == toolKindToolbar && r.name == name {
			for _, td := range toolDetails(r) {
				if td.label == label {
					return td.value
				}
			}
		}
	}
	return ""
}

// TestToolbarOffsetDrag: a toolbar dragged with Alt by its grip into the
// free part of a row goes where the pointer puts it, with its offset from
// the edge of its side; it stays there when the width changes. The others
// of the row get their offsets, so none moves.
func TestToolbarOffsetDrag(t *testing.T) {
	// The left half of the free part: C behind B, 60 behind it.
	d := toolPanelDriver(t, moveToolbars)
	u := d.u
	loB, hiB := d.buttonSpan(1)
	x := hiB + 1 + 60
	d.altDrag(d.gripPoint(2), d.gapPoint(1, x), key.ModAlt, false)
	if bm := u.barMove; !bm.ok || bm.to.ref != 0 || bm.to.right || !bm.to.placed || bm.to.offset != x || bm.to.line.Min.X+1 != x {
		t.Fatalf("while dragging %+v, want offset %d", bm, x)
	}
	d.barRelease(d.gapPoint(1, x))
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "B same - -", "C same - -", "D - bottom -"}) {
		t.Fatalf("left half %q", got)
	}
	if got, want := savedOffsets(t, u), []string{"0", fmt.Sprint(loB), fmt.Sprint(x), "-"}; !slices.Equal(got, want) {
		t.Fatalf("offsets %q, want %q", got, want)
	}
	if lo, _ := d.buttonSpan(2); lo != x {
		t.Fatalf("C starts at %d, want %d", lo, x)
	}
	// Narrower: it stays.
	d.wider = -200
	d.frame()
	if lo, _ := d.buttonSpan(2); lo != x {
		t.Fatalf("narrower: C starts at %d, want %d", lo, x)
	}

	// The right half: C at the right, 40 from the edge.
	d = toolPanelDriver(t, moveToolbars)
	u = d.u
	lo, hi := d.buttonSpan(2)
	d.altDrag(d.gripPoint(2), d.gapPoint(1, 1000-40-(hi-lo)), key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "B same - -", "C same - right", "D - bottom -"}) {
		t.Fatalf("right half %q", got)
	}
	if got := savedOffsets(t, u)[2]; got != "40" {
		t.Fatalf("offset right %s", got)
	}
	if _, hi := d.buttonSpan(2); hi != 1000-40 {
		t.Fatalf("C ends at %d, want %d", hi, 1000-40)
	}
	d.wider = 300
	d.frame()
	if _, hi := d.buttonSpan(2); hi != 1300-40 {
		t.Fatalf("wider: C ends at %d, want %d", hi, 1300-40)
	}

	// Closer than minGap: right behind B.
	d = toolPanelDriver(t, moveToolbars)
	u = d.u
	_, hiB = d.buttonSpan(1)
	d.altDrag(d.gripPoint(2), d.gapPoint(1, hiB+1+minGap-1), key.ModAlt, true)
	if got := savedOffsets(t, u)[2]; got != fmt.Sprint(hiB+1) || savedLayout(t, u)[2] != "C same - -" {
		t.Fatalf("close: offset %s, want %d; %q", got, hiB+1, savedLayout(t, u))
	}

	// Alone in its row: C keeps its row, 200 from the edge.
	d = toolPanelDriver(t, moveToolbars)
	u = d.u
	d.altDrag(d.gripPoint(2), d.gapPoint(2, 200), key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "B same - -", "C - - -", "D - bottom -"}) {
		t.Fatalf("alone %q", got)
	}
	if got := savedOffsets(t, u); !slices.Equal(got, []string{"-", "-", "200", "-"}) {
		t.Fatalf("offsets alone %q", got)
	}
	if lo, _ := d.buttonSpan(2); lo != 200 {
		t.Fatalf("alone: C starts at %d", lo)
	}
	// Into a row of its own above A: it keeps its offset.
	d.altDrag(d.gripPoint(2), f32.Pt(500, float32(u.barRects[0].Min.Y+2)), key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"C - - -", "A - - -", "B same - -", "D - bottom -"}) {
		t.Fatalf("new row %q", got)
	}
	if lo, _ := d.buttonSpan(0); lo != 200 || savedOffsets(t, u)[0] != "200" {
		t.Fatalf("new row: C starts at %d, offsets %q", lo, savedOffsets(t, u))
	}
}

// overToolbars has A (six buttons) and B at the left of a row, R1 and R2 at
// its right.
const overToolbars = `{"version": 1, "toolbars": [
	{"name": "A", "buttons": [
		{"text": "One", "command": "CreateFolder NAME=1"}, {"text": "Two", "command": "CreateFolder NAME=2"},
		{"text": "Three", "command": "CreateFolder NAME=3"}, {"text": "Four", "command": "CreateFolder NAME=4"},
		{"text": "Five", "command": "CreateFolder NAME=5"}, {"text": "Six", "command": "CreateFolder NAME=6"}]},
	{"name": "B", "row": "same", "buttons": [
		{"text": "Seven", "command": "CreateFolder NAME=7"}, {"text": "Eight", "command": "CreateFolder NAME=8"}]},
	{"name": "R1", "row": "same", "align": "right", "buttons": [
		{"text": "Nine", "command": "CreateFolder NAME=9"}, {"text": "Ten", "command": "CreateFolder NAME=10"},
		{"text": "Eleven", "command": "CreateFolder NAME=11"}]},
	{"name": "R2", "row": "same", "align": "right", "buttons": [
		{"text": "Twelve", "command": "CreateFolder NAME=12"}, {"text": "Thirteen", "command": "CreateFolder NAME=13"},
		{"text": "Fourteen", "command": "CreateFolder NAME=14"}]}
]}`

// TestToolbarOffsetOverSameSide: R2 dragged onto the middle of the buttons
// of R1, both at the right, stays behind it and keeps its alignment; R1
// lies below and gets shorter at its right end, at any width. At the left
// edge of R1 it goes before it and R1 is whole again.
func TestToolbarOffsetOverSameSide(t *testing.T) {
	d := toolPanelDriver(t, overToolbars)
	u := d.u
	lo1, hi1 := d.buttonSpan(2)
	x := (lo1 + hi1) / 2
	d.altDrag(d.gripPoint(3), d.gapPoint(2, x), key.ModAlt, false)
	if bm := u.barMove; !bm.ok || !bm.to.right || !bm.to.placed || bm.to.line.Min.X+1 != x {
		t.Fatalf("while dragging %+v, want the right at %d", bm, x)
	}
	d.barRelease(d.gapPoint(2, x))
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "B same - -", "R1 same - right", "R2 same - right"}) {
		t.Fatalf("over R1 %q", got)
	}
	if lo, _ := d.buttonSpan(3); lo != x {
		t.Fatalf("R2 starts at %d, want %d", lo, x)
	}
	if r := u.barRects[2]; r.Min.X != lo1 || r.Max.X != x-1 || u.toolbars[2].bar.MoreRect().Empty() {
		t.Fatalf("R1 at %v with more %v, want from %d to %d", r, u.toolbars[2].bar.MoreRect(), lo1, x-1)
	}
	// Wider: still so, both moved with the edge.
	d.wider = 300
	d.frame()
	if lo, _ := d.buttonSpan(3); lo != x+300 || u.barRects[2].Max.X != x+300-1 || u.toolbars[2].bar.MoreRect().Empty() {
		t.Fatalf("wider: R2 starts at %d, R1 at %v", lo, u.barRects[2])
	}
	d.wider = 0
	d.frame()

	// At the left edge of R1: before it.
	natR2 := u.toolbars[3].nat
	d.altDrag(d.gripPoint(3), d.barRowPoint(2, lo1+2), key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "B same - -", "R1 same - right", "R2 same - right"}) {
		t.Fatalf("left edge %q", got)
	}
	if lo, hi := d.buttonSpan(3); lo != lo1-1-natR2 || hi != lo1-1 {
		t.Fatalf("left edge: R2 from %d to %d, want to %d", lo, hi, lo1-1)
	}
	if lo, _ := d.buttonSpan(2); lo != lo1 || !u.toolbars[2].bar.MoreRect().Empty() {
		t.Fatalf("left edge: R1 starts at %d, want %d; more %v", lo, lo1, u.toolbars[2].bar.MoreRect())
	}
}

// TestToolbarOffsetAcross: R2 dragged onto the middle of B, the last left
// one, stays at the right and lies over B, which gets shorter at its right
// end. Wider, B is whole again; narrower, B gets shorter while R2 keeps its
// place.
func TestToolbarOffsetAcross(t *testing.T) {
	d := toolPanelDriver(t, overToolbars)
	u := d.u
	loB, hiB := d.buttonSpan(1)
	x := (loB + hiB) / 2
	d.altDrag(d.gripPoint(3), d.gapPoint(1, x), key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "B same - -", "R1 same - right", "R2 same - right"}) {
		t.Fatalf("over B %q", got)
	}
	if lo, _ := d.buttonSpan(3); lo != x || u.barRects[1].Max.X != x-1 || u.toolbars[1].bar.MoreRect().Empty() {
		t.Fatalf("R2 starts at %d, B at %v with more %v; want %d", lo, u.barRects[1], u.toolbars[1].bar.MoreRect(), x)
	}
	d.wider = 300
	d.frame()
	if lo, _ := d.buttonSpan(3); lo != x+300 || !u.toolbars[1].bar.MoreRect().Empty() {
		t.Fatalf("wider: R2 starts at %d, want %d; B more %v", lo, x+300, u.toolbars[1].bar.MoreRect())
	}
	d.wider = -20
	d.frame()
	if lo, _ := d.buttonSpan(3); lo != x-20 || u.barRects[1].Max.X != x-20-1 {
		t.Fatalf("narrower: R2 starts at %d, B ends at %d; want %d", lo, u.barRects[1].Max.X, x-20)
	}
}

// TestToolbarOffsetLeftOverRight: B dragged onto the buttons of R1 stays at
// the left and lies over it; R1 gets shorter at its left end and keeps its
// right end. (B has one button here, so that R1 can take all of it.)
func TestToolbarOffsetLeftOverRight(t *testing.T) {
	d := toolPanelDriver(t, strings.Replace(overToolbars, `, {"text": "Eight", "command": "CreateFolder NAME=8"}`, "", 1))
	u := d.u
	lo1, _ := d.buttonSpan(2)
	end1 := u.barRects[2].Max.X
	natB := u.toolbars[1].nat
	x := lo1 + 17
	d.altDrag(d.gripPoint(1), d.gapPoint(2, x), key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "R1 same - right", "R2 same - right", "B same - -"}) {
		t.Fatalf("over R1 %q", got)
	}
	if lo, hi := d.buttonSpan(3); lo != x || hi != x+natB {
		t.Fatalf("B from %d to %d, want %d to %d", lo, hi, x, x+natB)
	}
	if r := u.barRects[1]; r.Min.X != x+natB+1 || r.Max.X != end1 || u.toolbars[1].bar.MoreRect().Empty() {
		t.Fatalf("R1 at %v with more %v, want from %d to %d", r, u.toolbars[1].bar.MoreRect(), x+natB+1, end1)
	}
}

// TestToolbarOffsetEdge: at the left edge of the buttons of a toolbar the
// dragged one goes in before it, and the toolbars of that side under it
// move aside; at the right edge it goes right behind it.
func TestToolbarOffsetEdge(t *testing.T) {
	d := toolPanelDriver(t, moveToolbars)
	u := d.u
	loA, _ := d.buttonSpan(0)
	natC := u.toolbars[2].nat
	d.altDrag(d.gripPoint(2), d.barRowPoint(0, loA+2), key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"A - - -", "B same - -", "C same - -", "D - bottom -"}) {
		t.Fatalf("left edge %q", got)
	}
	loC, hiC := d.buttonSpan(2)
	loA2, hiA := d.buttonSpan(0)
	loB, _ := d.buttonSpan(1)
	if loC != loA || hiC != loA+natC || loA2 != hiC+1 || loB != hiA+1 {
		t.Fatalf("left edge: C from %d to %d, A from %d to %d, B from %d", loC, hiC, loA2, hiA, loB)
	}

	// At the right edge of B: right behind it.
	d = toolPanelDriver(t, moveToolbars)
	loB, hiB := d.buttonSpan(1)
	d.altDrag(d.gripPoint(2), d.barRowPoint(1, hiB-2), key.ModAlt, true)
	if lo, _ := d.buttonSpan(2); lo != hiB+1 {
		t.Fatalf("right edge: C starts at %d, want %d", lo, hiB+1)
	}
	if lo, _ := d.buttonSpan(1); lo != loB {
		t.Fatalf("right edge: B starts at %d, want %d", lo, loB)
	}
}

// TestToolbarOffsetOthersStay: a toolbar moved a little to the right lies
// over the next one; the toolbars at the right stay where they were.
func TestToolbarOffsetOthersStay(t *testing.T) {
	d := toolPanelDriver(t, overToolbars)
	u := d.u
	loA, _ := d.buttonSpan(0)
	r1, r2 := u.barRects[2], u.barRects[3]
	d.altDrag(d.gripPoint(0), d.gapPoint(0, loA+20), key.ModAlt, true)
	if got := savedLayout(t, u); !slices.Equal(got, []string{"B - - -", "R1 same - right", "R2 same - right", "A same - -"}) {
		t.Fatalf("layout %q", got)
	}
	if lo, _ := d.buttonSpan(3); lo != loA+20 {
		t.Fatalf("A starts at %d, want %d", lo, loA+20)
	}
	if u.barRects[1] != r1 || u.barRects[2] != r2 {
		t.Fatalf("R1 %v, R2 %v; want %v, %v", u.barRects[1], u.barRects[2], r1, r2)
	}
}

// TestPlaceBarFixed: the offsets of fixed are set before the move, also
// over those placed, but not for the moved toolbar.
func TestPlaceBarFixed(t *testing.T) {
	s := toolbarsState{bars: barsOfSig("A Bs Cs D")}
	s.bars[1].placed, s.bars[1].offset = true, 70
	s.placeBar(2, barPlace{ref: 0, placed: true, offset: 40, fixed: map[int]int{0: 0, 1: 90, 2: 5}})
	var got []string
	for _, tb := range s.bars {
		got = append(got, fmt.Sprintf("%s %v %d", tb.name, tb.placed, tb.offset))
	}
	if want := []string{"A true 0", "B true 90", "C true 40", "D false 0"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	// Into a row of its own it keeps its own.
	s.placeBar(2, barPlace{newRow: true, ref: 0, fixed: map[int]int{2: 5}})
	if tb := s.bars[0]; tb.name != "C" || !tb.placed || tb.offset != 40 {
		t.Fatalf("new row: %+v", tb)
	}
}

// TestToolbarOffsetField: "offset" is read and saved, 0 too; other values
// leave the toolbar out as written. "gap" and "over" of older files are
// no error and are not saved again. The details show the offset.
func TestToolbarOffsetField(t *testing.T) {
	var bars []string
	for i, o := range []string{"0", "25", "10000", "-1", "10001", "1.5", `"10"`} {
		bars = append(bars, fmt.Sprintf(`{"name": "T%d", "offset": %s, "buttons": [{"text": "B%d", "command": "CreateFolder NAME=x"}]}`, i, o, i))
	}
	bars = append(bars, `{"name": "G", "align": "right", "gap": -40, "over": 30, "buttons": [{"text": "BG", "command": "CreateFolder NAME=x"}]}`)
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [`+strings.Join(bars, ",")+`]}`)
	st := &d.u.toolbarsState
	var offs []string
	var bad []bool
	for _, tb := range st.bars {
		offs = append(offs, fmt.Sprintf("%v %d", tb.placed, tb.offset))
		bad = append(bad, tb.err != nil)
	}
	if !slices.Equal(offs[:3], []string{"true 0", "true 25", "true 10000"}) || offs[7] != "false 0" ||
		!slices.Equal(bad, []bool{false, false, false, true, true, true, true, false}) {
		t.Fatalf("offsets %q, bad %v", offs, bad)
	}
	if err := st.bars[3].err; err == nil || !strings.Contains(err.Error(), "offset must be a whole number from 0 to 10000") {
		t.Fatalf("error %v", err)
	}
	if got := detailOf(d.u, "T1", "Offset"); got != "25 dp from the left edge" || detailOf(d.u, "G", "Offset") != "" {
		t.Fatalf("details %q, G %q", got, detailOf(d.u, "G", "Offset"))
	}
	d.u.toolbarsState.bars[7].hidden = true
	d.u.toolStructChanged()
	d.u.toolbarsSaver.wait()
	var saved []map[string]json.RawMessage
	if err := json.Unmarshal(savedToolbars(t, d.u)["toolbars"], &saved); err != nil {
		t.Fatal(err)
	}
	if got, want := savedOffsets(t, d.u), []string{"0", "25", "10000", "-1", "10001", "1.5", `"10"`, "-"}; !slices.Equal(got, want) {
		t.Fatalf("saved %q, want %q", got, want)
	}
	if _, gap := saved[7]["gap"]; gap {
		t.Fatal(`"gap" saved`)
	}
	if _, over := saved[7]["over"]; over {
		t.Fatal(`"over" saved`)
	}
}

// TestToolbarOffsetAlign: another alignment by command drops the offset,
// the same keeps it (resetting drops it: TestToolbarReset).
func TestToolbarOffsetAlign(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [
		{"name": "A", "offset": 50, "buttons": [{"text": "One", "command": "CreateFolder NAME=one"}]},
		{"name": "B", "row": "same", "align": "right", "offset": 30, "buttons": [{"text": "Two", "command": "CreateFolder NAME=two"}]}
	]}`)
	u := d.u
	if got := detailOf(u, "B", "Offset"); got != "30 dp from the right edge" {
		t.Fatalf("details %q", got)
	}
	d.run("Toolbar NAME=A ALIGN=right")
	d.run("Toolbar NAME=B ALIGN=right")
	if got := savedOffsets(t, u); !slices.Equal(got, []string{"-", "30"}) {
		t.Fatalf("offsets %q", got)
	}
}
