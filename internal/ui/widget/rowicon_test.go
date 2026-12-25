package widget

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/unit"
)

const bigIcon unit.Dp = 48

// bigDriver is a clDriver in ModeDetails with large icons (Rows.IconSize).
func bigDriver(n int) *clDriver {
	d := newCLDriver(n, ModeDetails)
	d.c.Band = true
	d.rows.IconSize = bigIcon
	d.frame()
	d.frame()
	d.take()
	return d
}

// TestRowIconSize: large icons make the rows of Details higher and move
// the names right; the header stays, the other modes ignore them.
func TestRowIconSize(t *testing.T) {
	d := newCLDriver(50, ModeDetails)
	d.rows.Icon = func(i, px int) Icon {
		if want := int(d.rows.iconSize(d.th)); px != want {
			t.Fatalf("icon of %d px, want %d", px, want)
		}
		return Icon{}
	}
	d.frame()
	small, header := d.c.rowH, d.c.HeaderHeight()
	if small != int(d.th.RowHeight) || d.c.textTop() != 0 {
		t.Fatalf("small icons: rows %d high, text at %d", small, d.c.textTop())
	}
	x := d.rows.TextX(d.gtx(), d.th, 0)

	d.rows.IconSize = bigIcon
	d.frame()
	if d.c.rowH != 52 || d.c.HeaderHeight() != header {
		t.Fatalf("rows %d high, header %d (was %d)", d.c.rowH, d.c.HeaderHeight(), header)
	}
	if got, want := d.rows.TextX(d.gtx(), d.th, 0)-x, int(bigIcon-d.th.IconSize); got != want {
		t.Fatalf("names moved by %d, want %d", got, want)
	}
	if r, ok := d.c.ItemRect(2, d.th, d.gtx()); !ok || r.Min.Y != header+2*52 || r.Dy() != 52 {
		t.Fatalf("row 2 at %v (%v)", r, ok)
	}
	d.c.fitCols = []int{0}
	d.frame()
	big := d.c.Columns[0].Width
	d.rows.IconSize = 0
	d.c.fitCols = []int{0}
	d.frame()
	if got := big - d.c.Columns[0].Width; got != bigIcon-d.th.IconSize {
		t.Fatalf("fitted column %v wider, want %v", got, bigIcon-d.th.IconSize)
	}

	d.rows.IconSize = bigIcon
	d.rows.Icon = nil
	d.c.Mode = ModeList
	d.frame()
	if d.c.rowH != small {
		t.Fatalf("ModeList: rows %d high", d.c.rowH)
	}
}

// TestRowIconInput: clicks, band and scrolling work by the higher rows.
func TestRowIconInput(t *testing.T) {
	d := bigDriver(50)
	b := pointer.ButtonPrimary
	header := float32(d.c.HeaderHeight())
	for _, tc := range []struct {
		y    float32
		want int
	}{{1, 0}, {51, 0}, {53, 1}, {2*52 + 26, 2}} {
		d.later()
		d.click(f32.Pt(60, header+tc.y), b, 0)
		if ev := only(t, "click", d.take(), RowClicked); ev.Index != tc.want {
			t.Fatalf("click at %v: row %d, want %d", tc.y, ev.Index, tc.want)
		}
	}
	d.later()
	d.press(d.rowPt(300, 0), b, 0)
	d.drag(d.rowPt(300, 2), b)
	if ev := only(t, "band", d.take(), BandChanged); ev.Index != 0 || ev.To != 2 {
		t.Fatalf("band from %d to %d", ev.Index, ev.To)
	}
	// Rows of another height end the band: its start is in px.
	d.rows.IconSize = 0
	d.frame()
	if d.c.band.active {
		t.Fatal("the band goes on over rows of another height")
	}
	d.release(d.rowPt(300, 2), 0)
	d.rows.IconSize = bigIcon
	d.frame()

	d.c.EnsureVisible(20)
	d.frame()
	r, ok := d.c.ItemRect(20, d.th, d.gtx())
	if !ok || r.Max.Y != d.c.HeaderHeight()+d.c.rowsH {
		t.Fatalf("row 20 at %v (%v), view ends at %d", r, ok, d.c.HeaderHeight()+d.c.rowsH)
	}
}

// TestRowIconSwitch: the first row on screen stays when the rows change
// their height.
func TestRowIconSwitch(t *testing.T) {
	d := bigDriver(200)
	d.c.list.Position.First, d.c.list.Position.Offset, d.c.list.Position.BeforeEnd = 40, 45, true
	d.frame()
	for _, size := range []unit.Dp{0, bigIcon} {
		d.rows.IconSize = size
		d.frame()
		if p := d.c.list.Position; p.First != 40 {
			t.Fatalf("icons %v: first row %d, want 40", size, p.First)
		}
	}
}

// TestRowIconZoom: one small turn of Ctrl+wheel is a step in high rows
// as in low ones.
func TestRowIconZoom(t *testing.T) {
	d := bigDriver(50)
	d.queue(pointer.Event{Kind: pointer.Scroll, Position: d.rowPt(60, 1), Scroll: f32.Pt(0, float32(d.th.RowHeight)), Modifiers: key.ModShortcut})
	if ev := only(t, "ctrl+wheel", d.take(), ZoomWheel); ev.To != -1 {
		t.Fatalf("zoom %d", ev.To)
	}
}

// TestRowIconEditor: the rename editor is one line high in the middle of
// the row; above it the press is not on the editor.
func TestRowIconEditor(t *testing.T) {
	d := bigDriver(5)
	d.c.StartRename(1, "file name", 4)
	d.frame()
	d.frame()
	x := float32(d.c.editX + 20)
	top := float32(d.c.HeaderHeight() + 52)
	in := func(y float32) bool {
		d.later()
		d.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, top+y), Time: d.t})
		d.frame()
		hit := d.c.inEditor
		d.release(f32.Pt(x, top+y), 0)
		return hit
	}
	if !in(26) || !in(float32(d.c.textTop()+1)) {
		t.Fatal("the middle of the row is not the editor")
	}
	if in(float32(d.c.textTop() - 3)) {
		t.Fatal("the editor is higher than a line")
	}
}

// TestRowIconTip: the tip of a cut name stands over its line of text.
func TestRowIconTip(t *testing.T) {
	d := newTipDriver(4, ModeDetails)
	d.rows.IconSize = bigIcon
	d.frame()
	if s := d.rest(d.at(0, 80)); s != longName {
		t.Fatalf("tip %q", s)
	}
	_, r := d.c.TipShown()
	want := image.Pt(d.rows.TextX(layoutOps(d), d.th, 0), d.c.HeaderHeight()+(52-d.c.textH)/2)
	if r.Min != want || r.Dy() != int(d.th.RowHeight) {
		t.Fatalf("tip %v, want at %v, one line high", r, want)
	}
}
