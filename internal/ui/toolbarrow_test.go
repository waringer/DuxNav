package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/platform/dnd"
)

// TestToolbarRows: a toolbar with "same" stands in the row of the one
// before it at the same position; hidden toolbars and those without buttons
// count, the first one and one behind another position start a row.
func TestToolbarRows(t *testing.T) {
	defs := []toolbarDef{
		{Name: "A", Row: rowSame},                      // the first: a row of its own
		{Name: "B", Row: rowSame},                      // beside A
		{Name: "C", Position: posBottom, Row: rowSame}, // another position
		{Name: "D", Row: rowSame},                      // after C at the bottom
		{Name: "E", Hidden: true},                      // hidden, a row
		{Name: "F", Row: rowSame},                      // in E's row
		{Name: "G"},                                    // a row of its own
		{Name: "H", Position: posBottom, Row: rowSame}, // after G at the top
		{Name: "I", Position: posBottom, Row: rowSame}, // beside H
	}
	if got, want := toolbarRows(defs), []int{0, 0, 1, 2, 3, 3, 4, 5, 5}; !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
}

// TestRowSpans: the left toolbars stand at the left, the right ones at the
// right, each where its offset puts it or following its neighbour, a line
// between neighbours; the room left goes to the last left one (without one
// to the first right one). Two lying over each other: the one lower down
// (earlier in the row) gets shorter on the side facing the other, down to
// minW, then the outer one is pushed. Short of room the room before each
// (its gap, part of its width) shrinks by the same share; then each gets a
// share by its width, at least minW while there is room for that.
func TestRowSpans(t *testing.T) {
	const n = -1 // no offset
	for _, tc := range []struct {
		name       string
		nat, offs  []int
		right      []bool
		w          int
		xs, ws, gs []int
	}{
		{"alone", []int{100}, nil, []bool{false}, 1000, []int{0}, []int{1000}, nil},
		{"alone right", []int{100}, nil, []bool{true}, 1000, []int{0}, []int{1000}, nil},
		{"left and right", []int{100, 200}, nil, []bool{false, true}, 1000, []int{0, 800}, []int{799, 200}, nil},
		{"right first", []int{200, 100, 50}, nil, []bool{true, false, false}, 1000, []int{800, 0, 101}, []int{200, 100, 698}, nil},
		{"only right", []int{100, 200}, nil, []bool{true, true}, 1000, []int{0, 800}, []int{799, 200}, nil},
		// 1000-1 = 999 room; 30 each, then (999-60)·(v-30)/(sum of v-30).
		{"short", []int{1030, 530}, nil, []bool{false, true}, 1000, []int{0, 657}, []int{656, 343}, nil},
		{"no room for minW", []int{100, 100}, nil, []bool{false, false}, 41, []int{0, 21}, []int{20, 20}, nil},
		// The room before B is part of it, the room left too (the last left one).
		{"offset left", []int{100, 200}, []int{n, 151}, []bool{false, false}, 1000, []int{0, 101}, []int{100, 899}, []int{0, 50}},
		{"offset at the edge", []int{100}, []int{70}, []bool{false}, 1000, []int{0}, []int{1000}, []int{70}},
		// The room of a right one is at its right: the left one takes the rest.
		{"offset right", []int{100, 200}, []int{n, 40}, []bool{false, true}, 1000, []int{0, 760}, []int{759, 240}, []int{0, 40}},
		// A packed one follows the one before it in the file.
		{"follows an offset", []int{100, 100}, []int{500, n}, []bool{false, false}, 1000, []int{0, 601}, []int{600, 399}, []int{500, 0}},
		// The order in the row is by place, not by the file.
		{"by place", []int{100, 100}, []int{300, 0}, []bool{false, false}, 1000, []int{101, 0}, []int{899, 100}, []int{199, 0}},
		// 251-1 = 250 room, 50 for gaps of 90: 30·50/90 = 16, 60·50/90 = 33;
		// what rounding left goes to the last left one.
		{"gaps shrink", []int{100, 100}, []int{30, 191}, []bool{false, false}, 251, []int{0, 117}, []int{116, 134}, []int{16, 33}},
		// R placed 100 from the edge stays, A lower gets shorter.
		{"placed right stays", []int{1030, 530}, []int{n, 100}, []bool{false, true}, 1000, []int{0, 370}, []int{369, 630}, []int{0, 100}},
		// B lies 80 over A, which is lower: A gets shorter at its end; C
		// follows B. The same at any width.
		{"over left", []int{200, 100, 50}, []int{n, 121, n}, []bool{false, false, false}, 1000, []int{0, 121, 222}, []int{120, 100, 778}, nil},
		{"over left, wider", []int{200, 100, 50}, []int{n, 121, n}, []bool{false, false, false}, 1500, []int{0, 121, 222}, []int{120, 100, 1278}, nil},
		// A down to minW, then B is pushed.
		{"over down to minW", []int{200, 100}, []int{n, 21}, []bool{false, false}, 1000, []int{0, 31}, []int{30, 969}, nil},
		{"over one narrower than minW", []int{20, 100}, []int{n, 0}, []bool{false, false}, 1000, []int{0, 21}, []int{20, 979}, nil},
		// Tools (on top) lies 51 over the end of View, both right: View,
		// lower, gets shorter at its end, its start stays.
		{"over the one before at the right", []int{300, 200, 150}, []int{n, 100, 0}, []bool{false, true, true}, 1000,
			[]int{0, 700, 850}, []int{699, 149, 150}, nil},
		// A, B at the left, R 300 from the right edge, 100 over B: B, lower,
		// gets shorter at its end.
		{"over B", []int{300, 300, 200}, []int{n, n, 300}, []bool{false, false, true}, 1002,
			[]int{0, 301, 502}, []int{300, 200, 500}, []int{0, 0, 300}},
		{"wider: room between", []int{300, 300, 200}, []int{n, n, 300}, []bool{false, false, true}, 1202,
			[]int{0, 301, 702}, []int{300, 400, 500}, []int{0, 0, 300}},
		// Narrower: R stays, B gets shorter, down to minW; then the gaps shrink.
		{"narrower: B shorter", []int{300, 300, 200}, []int{n, n, 300}, []bool{false, false, true}, 902,
			[]int{0, 301, 402}, []int{300, 100, 500}, []int{0, 0, 300}},
		{"narrower: then the gap", []int{300, 300, 200}, []int{n, n, 300}, []bool{false, false, true}, 802,
			[]int{0, 301, 332}, []int{300, 30, 470}, []int{0, 0, 270}},
		// R lower than B: R gets shorter at its start.
		{"over B, R lower", []int{300, 200, 300}, []int{n, 300, n}, []bool{false, true, false}, 1002,
			[]int{0, 602, 301}, []int{300, 400, 300}, []int{0, 300, 0}},
	} {
		offs := tc.offs
		if offs == nil {
			offs = make([]int, len(tc.nat))
			for i := range offs {
				offs[i] = n
			}
		}
		want := tc.gs
		if want == nil {
			want = make([]int, len(tc.nat))
		}
		xs, ws, gs := rowSpans(tc.nat, offs, tc.right, tc.w, 30)
		if !slices.Equal(xs, tc.xs) || !slices.Equal(ws, tc.ws) || !slices.Equal(gs, want) {
			t.Errorf("%s: x %v w %v gaps %v, want %v %v %v", tc.name, xs, ws, gs, tc.xs, tc.ws, want)
		}
	}
}

// TestToolbarRowFields: row and align are read and saved, their defaults
// as nothing; other values leave the toolbar out as written.
func TestToolbarRowFields(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [
		{"name": "A", "row": "new", "align": "left", "buttons": [{"text": "One", "command": "CreateFolder NAME=one"}]},
		{"name": "B", "row": "same", "align": "right", "buttons": [{"text": "Two", "command": "CreateFolder NAME=two"}]},
		{"name": "C", "row": "beside", "buttons": [{"text": "Three", "command": "CreateFolder NAME=three"}]},
		{"name": "D", "align": "center", "buttons": [{"text": "Four", "command": "CreateFolder NAME=four"}]}
	]}`)
	u := d.u
	st := &u.toolbarsState
	if b := st.bars[1]; !b.sameRow || !b.right || st.bars[0].sameRow || st.bars[0].right {
		t.Fatalf("bars %+v", st.bars[:2])
	}
	for i, want := range []string{"row must be", "align must be"} {
		if err := st.bars[2+i].err; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("toolbar %d: %v", 3+i, err)
		}
	}
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two"}) {
		t.Fatalf("shown %q", got)
	}

	d.run("Toolbar NAME=A SHOW=on") // writes the file
	var bars []map[string]json.RawMessage
	if err := json.Unmarshal(savedToolbars(t, u)["toolbars"], &bars); err != nil {
		t.Fatal(err)
	}
	field := func(i int, k string) string {
		raw, ok := bars[i][k]
		if !ok {
			return "-"
		}
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	var got []string
	for i := range bars {
		got = append(got, field(i, "row")+"/"+field(i, "align"))
	}
	if want := []string{"-/-", "same/right", "beside/-", "-/center"}; !slices.Equal(got, want) {
		t.Errorf("saved %q, want %q", got, want)
	}
}

// rowToolbars has two rows at the top, A with B at its right, and G alone,
// and one at the bottom: C, then D at the right, then E at the left again;
// the hidden H between E and G keeps G in a row of its own.
const rowToolbars = `{"version": 1, "toolbars": [
	{"name": "A", "buttons": [
		{"text": "One", "command": "CreateFolder NAME=one"},
		{"text": "Two", "command": "CreateFolder NAME=two"}
	]},
	{"name": "B", "row": "same", "align": "right", "buttons": [
		{"text": "Go", "menu": [{"text": "X", "command": "CreateFolder NAME=x"}]},
		{"text": "Three", "command": "CreateFolder NAME=three"}
	]},
	{"name": "C", "position": "bottom", "buttons": [{"text": "Four", "command": "CreateFolder NAME=four"}]},
	{"name": "D", "position": "bottom", "row": "same", "align": "right", "buttons": [{"text": "Five", "command": "CreateFolder NAME=five"}]},
	{"name": "E", "position": "bottom", "row": "same", "buttons": [{"text": "Six", "command": "CreateFolder NAME=six"}]},
	{"name": "H", "hidden": true, "buttons": [{"text": "Hid", "command": "CreateFolder NAME=h"}]},
	{"name": "G", "row": "same", "buttons": [{"text": "Seven", "command": "CreateFolder NAME=seven"}]}
]}`

// TestToolbarSameRow: toolbars of a row stand side by side with a line
// between them, the right ones at the right edge, the room between with
// the last left one; a row takes its height once. A button of a right
// toolbar runs its command, its menu opens below it; a right click there
// is about that toolbar.
func TestToolbarSameRow(t *testing.T) {
	d := toolPanelDriver(t, rowToolbars)
	d.useQueue(&fakeRecycle{})
	u := d.u
	const W, H = 1000, 600 // the window of uiDriver.frame
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Go", "Four", "Five", "Six", "Seven"}) {
		t.Fatalf("shown %q", got)
	}
	rs := u.barRects
	h := rs[0].Dy()
	nat := func(i int) int {
		return u.toolbars[i].bar.Rect(len(u.toolbars[i].def.Buttons)-1).Max.X - u.toolbars[i].bar.Rect(0).Min.X
	}
	// The top: A and B, then G; the bottom: C, E, D.
	switch {
	case rs[0].Min != image.Pt(0, 0) || rs[1].Min.Y != 0 || rs[1].Max.X != W || rs[0].Max.X != rs[1].Min.X-1:
		t.Errorf("A %v, B %v", rs[0], rs[1])
	case rs[1].Dx() != nat(1):
		t.Errorf("B %v, natural width %d", rs[1], nat(1))
	case rs[5] != image.Rect(0, h+1, W, 2*h+1):
		t.Errorf("G %v", rs[5])
	case rs[2].Min != image.Pt(0, H-h) || rs[2].Dx() != nat(2) || rs[4].Min.X != rs[2].Max.X+1 ||
		rs[3].Min.X != rs[4].Max.X+1 || rs[3].Max.X != W || rs[3].Min.Y != H-h || rs[4].Min.Y != H-h:
		t.Errorf("C %v, D %v, E %v", rs[2], rs[3], rs[4])
	}
	if u.barTop != 2*(h+1) || u.barBottom != h+1 {
		t.Errorf("top %d, bottom %d", u.barTop, u.barBottom)
	}

	root := u.lister().Path
	d.click(d.barPoint(1, "Three", 0.5))
	d.waitFor("folder three", func() bool { return isDir(filepath.Join(root, "three")) })
	d.click(d.barPoint(1, "Go", 0.5))
	d.settle()
	if !u.menu.IsOpen() {
		t.Fatal("no menu")
	}
	// Near the right edge the menu ends where the button does.
	if r, want := u.menu.Rect(0), rs[1].Min.X+u.toolbars[1].bar.Rect(0).Max.X; r.Max.X != want || r.Min.Y != h {
		t.Errorf("menu %v, want to end at x %d below the bar", r, want)
	}
	d.choose(0, "X")
	d.waitFor("folder x", func() bool { return isDir(filepath.Join(root, "x")) })

	// A right click on D is about D: it moves to the top, in a row of its
	// own behind A and B; E, behind D in the file, gets a row of its own.
	d.press(d.barPoint(3, "Five", 0.5), pointer.ButtonSecondary)
	d.choose(0, "Position")
	if !d.menuItem(1, "Bottom").Checked {
		t.Error("D not checked at the bottom")
	}
	d.choose(1, "Top")
	if got := savedPositions(t, u); !slices.Equal(got, []string{"-", "-", "bottom", "-", "bottom", "-", "-"}) {
		t.Fatalf("saved %q", got)
	}
	rs = u.barRects
	if rs[3] != image.Rect(0, h+1, W, 2*h+1) || rs[5].Min.Y != 2*(h+1) ||
		rs[2] != image.Rect(0, H-2*h-1, W, H-h-1) || rs[4] != image.Rect(0, H-h, W, H) {
		t.Errorf("C %v, D %v, E %v, G %v", rs[2], rs[3], rs[4], rs[5])
	}
	if r := u.toolbars[3].bar.Rect(0); r.Max.X != W { // alone, but at the right
		t.Errorf("Five of D at %v", r)
	}

	// The room between A and B is A's.
	r := u.barRects[0]
	d.press(f32.Pt(float32(r.Max.X-5), float32(r.Min.Y+h/2)), pointer.ButtonSecondary)
	d.choose(0, "Position")
	if !d.menuItem(1, "Top").Checked {
		t.Error("A not checked at the top")
	}
	d.choose(1, "Bottom")
	if got := savedPositions(t, u); !slices.Equal(got, []string{"bottom", "-", "bottom", "-", "bottom", "-", "-"}) {
		t.Fatalf("saved after A %q", got)
	}
}

// TestToolbarRowShort: short of room each toolbar of a row gets a share by
// its natural width with its own more button, which lists its buttons.
func TestToolbarRowShort(t *testing.T) {
	var a, b []string
	for i := range 25 {
		a = append(a, fmt.Sprintf(`{"text": "Left %d", "command": "CreateFolder NAME=l%d"}`, i, i))
		b = append(b, fmt.Sprintf(`{"text": "Right %d", "command": "CreateFolder NAME=r%d"}`, i, i))
	}
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [
		{"name": "A", "buttons": [`+strings.Join(a, ",")+`]},
		{"name": "B", "row": "same", "align": "right", "buttons": [`+strings.Join(b[:10], ",")+`]}
	]}`)
	u := d.u
	rs := u.barRects
	if rs[0].Min.X != 0 || rs[1].Max.X != 1000 || rs[0].Max.X != rs[1].Min.X-1 || rs[1].Dx() >= rs[0].Dx() {
		t.Fatalf("A %v, B %v", rs[0], rs[1])
	}
	for i := range 2 {
		if u.toolbars[i].bar.MoreRect().Empty() {
			t.Fatalf("toolbar %d without more button", i)
		}
	}
	m := u.toolbars[1].bar.MoreRect().Add(rs[1].Min)
	d.click(f32.Pt(float32(m.Min.X+m.Dx()/2), float32(m.Min.Y+m.Dy()/2)))
	d.settle()
	want := fmt.Sprintf("Right %d", u.toolbars[1].bar.Hidden())
	if !u.menu.IsOpen() || u.menu.Menu(0).Items[0].Label != want {
		t.Fatalf("more menu %v, want %q first", u.menu.IsOpen(), want)
	}
}

// TestToolbarRowDrag: a button dragged with Alt onto the right toolbar of
// a row goes there; a file dropped there with Alt too.
func TestToolbarRowDrag(t *testing.T) {
	d := toolPanelDriver(t, rowToolbars)
	u := d.u
	d.altDrag(d.barPoint(0, "One", 0.5), d.barPoint(1, "Three", 0.8), key.ModAlt, true)
	if got := savedBarTexts(t, u, 1); !slices.Equal(got, []string{"Go", "Three", "One"}) {
		t.Fatalf("B %q", got)
	}
	// From the right toolbar, which does not start at the left edge.
	d.altDrag(d.barPoint(1, "Three", 0.5), d.barPoint(0, "Two", 0.2), key.ModAlt, true)
	if got := savedBarTexts(t, u, 0); !slices.Equal(got, []string{"Three", "Two"}) {
		t.Fatalf("A %q", got)
	}

	file, _ := newDropFiles(t)
	tg := newDropTarget(u)
	tg.vol = fakeVolumes
	pt := imagePt(d.barPoint(3, "Five", 0.2))
	if e, _ := tg.Over([]string{file}, dnd.Alt, pt); e != dnd.Link {
		t.Fatalf("over D: %v", e)
	}
	d.frame()
	if fd := u.fileDrop; !fd.on || fd.toBar != 3 || fd.toSlot != 0 {
		t.Fatalf("marked %+v", fd)
	}
	tg.Drop([]string{file}, dnd.Alt, pt, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("file button", func() bool { return len(u.toolbars[3].def.Buttons) == 2 })
	if got := savedBarTexts(t, u, 3); !slices.Equal(got, []string{"My Notes", "Five"}) {
		t.Errorf("D %q", got)
	}
}
