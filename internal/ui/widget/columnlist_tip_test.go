package widget

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// longName is wider than the columns of tipDriver, narrower than its room.
const longName = "a rather long file name that is cut.txt"

// tipDriver is a hoverDriver of a list with tips; rows 0, 2, 4, … are cut
// in both columns, the others fit.
type tipDriver struct {
	*hoverDriver
	c     *ColumnList
	rows  Rows
	now   time.Time
	wakes []time.Duration
	evs   []ListEvent
}

func newTipDriver(n int, m Mode) *tipDriver {
	d := &tipDriver{hoverDriver: &hoverDriver{th: theme.New("")}, now: time.Now()}
	d.c = NewColumnList([]Column{{Title: "Name", Width: 150}, {Title: "Kind", Width: 100, Align: text.End}})
	d.c.Mode, d.c.TextTips = m, true
	d.c.TipRoom = image.Rect(-50, -100, 1000, 500)
	d.c.Wake = func(w time.Duration) { d.wakes = append(d.wakes, w) }
	d.rows = Rows{N: n, Cursor: -1, Content: 1,
		Cell: func(i, j int) Cell {
			if i%2 == 1 {
				return Cell{Text: "short"}
			}
			return Cell{Text: [2]string{longName, "kind: " + longName}[j]}
		},
		Icon: func(i, px int) Icon { return Icon{} },
	}
	d.draw = func(gtx layout.Context) {
		gtx.Now = d.now
		d.evs = append(d.evs, d.c.Update(gtx, d.rows.N)...)
		d.c.Layout(gtx, d.th, d.rows)
	}
	d.frame()
	d.frame()
	return d
}

// rest moves the pointer to p and lets it rest there beyond the delay.
func (d *tipDriver) rest(p f32.Point) string {
	d.move(p)
	return d.wait()
}

func (d *tipDriver) wait() string {
	d.now = d.now.Add(tipDelay)
	d.frame()
	s, _ := d.c.TipShown()
	return s
}

// at returns a point on the text of row in Details, x px from the left.
func (d *tipDriver) at(row int, x float32) f32.Point {
	return f32.Pt(x, float32(d.c.HeaderHeight()+row*d.c.rowH+d.c.rowH/2))
}

func tipGtx() layout.Context {
	return layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
}

// A cut text of any column shows in full over its cell after the delay, one
// that fits does not; with NameOnly too.
func TestTextTipDetails(t *testing.T) {
	for _, nameOnly := range []bool{false, true} {
		d := newTipDriver(4, ModeDetails)
		d.c.NameOnly = nameOnly
		d.frame()
		d.move(d.at(0, 60))
		if s, _ := d.c.TipShown(); s != "" {
			t.Fatalf("shown at once: %q", s)
		}
		if len(d.wakes) != 1 || d.wakes[0] != tipDelay {
			t.Fatalf("wakes %v, want one of %v", d.wakes, tipDelay)
		}
		if s := d.wait(); s != longName {
			t.Fatalf("NameOnly %v: tip %q over the name", nameOnly, s)
		}
		slot := d.rows.TextX(layoutOps(d), d.th, 0)
		_, r := d.c.TipShown()
		if want := image.Pt(slot, d.c.HeaderHeight()); r.Min != want || r.Dy() != d.c.rowH {
			t.Errorf("tip at %v, want at %v, one row high", r, want)
		}
		if r.Dx() <= 150-slot {
			t.Errorf("tip %v no wider than the cell", r)
		}
		if s := d.rest(d.at(2, 200)); s != "kind: "+longName {
			t.Errorf("NameOnly %v: tip %q over the second column", nameOnly, s)
		}
		if _, r := d.c.TipShown(); r.Min.X != 150 {
			t.Errorf("tip of the second column at %v, want x 150", r)
		}
		for _, p := range []f32.Point{d.at(1, 60), d.at(1, 200), d.at(0, 300), d.at(8, 60)} {
			if s := d.rest(p); s != "" {
				t.Errorf("tip %q at %v", s, p)
			}
		}
	}
}

// layoutOps is a context to measure with.
func layoutOps(d *tipDriver) layout.Context {
	gtx := tipGtx()
	gtx.Ops = &d.ops
	return gtx
}

// The icon modes show a name of more than two lines in full, broken into
// lines and centred over it, with the pointer on the icon or the name; none
// over a name that fits or beside the item.
func TestTextTipTiles(t *testing.T) {
	long := strings.Repeat("some words of a long name ", 6) + ".txt"
	for _, m := range []Mode{ModeIcons, ModeLargeIcons, ModeXLargeIcons, ModeHugeIcons} {
		d := newTipDriver(2, m)
		d.rows.Cell = func(i, j int) Cell {
			if i == 1 {
				return Cell{Text: "short name"}
			}
			return Cell{Text: strings.Repeat(long, 1+int(m-ModeIcons))}
		}
		d.rows.Content++
		d.frame()
		text := d.rows.Cell(0, 0).Text
		item, _ := d.c.ItemRect(0, d.th, layoutOps(d))
		pad, lineH := int(tilePad), tileLineH(layoutOps(d), d.th)
		nameY := item.Max.Y - tileNameLines*lineH // about: the lines may be lower
		for _, y := range []int{item.Min.Y + 5, item.Max.Y - 5} {
			d.move(f32.Pt(-9, -9))
			if s := d.rest(f32.Pt(float32(item.Min.X+item.Dx()/2), float32(y))); s != text {
				t.Fatalf("mode %d: tip %q at y %d", m, s, y)
			}
		}
		_, r := d.c.TipShown()
		cellW := d.c.cellSize(0).X
		if want := max(cellW, int(tileEditW)); r.Dx() != want {
			t.Errorf("mode %d: tip %d wide, want %d", m, r.Dx(), want)
		}
		if mid := r.Min.X + r.Dx()/2; mid < cellW/2-1 || mid > cellW/2+1 {
			t.Errorf("mode %d: tip %v not centred on the tile, %d wide", m, r, cellW)
		}
		if r.Min.Y < nameY-pad-1 || r.Min.Y > nameY+lineH || r.Dy() <= tileNameLines*lineH+2*pad {
			t.Errorf("mode %d: tip %v, want over the name at y %d, more than two lines", m, r, nameY)
		}
		if d.c.PerLine() > 1 { // else item 1 is out of sight
			if s := d.rest(itemCenter(t, d.hoverDriver, d.c, 1)); s != "" {
				t.Errorf("mode %d: tip %q over a short name", m, s)
			}
		}
		if s := d.rest(f32.Pt(1, 1)); s != "" { // in the cell, beside the icon
			t.Errorf("mode %d: tip %q beside the item", m, s)
		}
	}
}

// The tip of a tile stays inside its room at every side; one whose name is
// below the edge of the list is moved up into it.
func TestTextTipTilesRoom(t *testing.T) {
	d := newTipDriver(100, ModeIcons)
	long := strings.Repeat("some words of a long name ", 6)
	d.rows.Cell = func(i, j int) Cell { return Cell{Text: long} }
	d.rows.Content++
	d.c.TipRoom = image.Rect(0, 0, 400, 300)
	d.frame()
	pl := d.c.PerLine()
	if s := d.rest(itemCenter(t, d.hoverDriver, d.c, 0)); s != long {
		t.Fatalf("tip %q", s)
	}
	_, r := d.c.TipShown()
	if r.Min.X != 0 {
		t.Errorf("tip %v at the left edge", r)
	}
	d.rest(itemCenter(t, d.hoverDriver, d.c, pl-1))
	if _, r := d.c.TipShown(); r.Max.X != 400 {
		t.Errorf("tip %v at the right edge", r)
	}

	// The last line: only the top of its icons shows.
	for d.c.list.Position.Offset = 0; ; d.c.list.Position.Offset++ {
		d.frame()
		last := (d.c.list.Position.First + d.c.list.Position.Count - 1) * pl
		if o, ok := d.c.cellOrigin(last); ok && o.Y > 300-20 && o.Y < 300-10 {
			d.rest(f32.Pt(float32(d.c.cellSize(last).X/2), 299))
			break
		}
		if d.c.list.Position.Offset > 1000 {
			t.Fatal("no line at the bottom edge")
		}
	}
	d.c.TipRoom = image.Rect(0, 0, 400, 600)
	d.frame()
	if s, r := d.c.TipShown(); s != long || r.Min.Y >= 300 {
		t.Errorf("tip %q at %v, want to start in the list", s, r)
	}
	d.c.TipRoom.Max.Y = 300
	d.frame()
	if s, r := d.c.TipShown(); s != long || r.Max.Y != 300 {
		t.Errorf("tip %q at %v, want to end at the bottom", s, r)
	}
}

// ModeList shows the tip over the name of an item.
func TestTextTipList(t *testing.T) {
	d := newTipDriver(4, ModeList)
	d.rows.Cell = func(i, j int) Cell {
		if i == 0 {
			return Cell{Text: strings.Repeat(longName, 2)}
		}
		return Cell{Text: "short"}
	}
	d.rows.Content++
	d.frame()
	if s := d.rest(itemCenter(t, d.hoverDriver, d.c, 0)); s != strings.Repeat(longName, 2) {
		t.Fatalf("tip %q", s)
	}
	if _, r := d.c.TipShown(); r.Min != image.Pt(iconSlot(layoutOps(d), d.th), 0) {
		t.Errorf("tip at %v", r)
	}
	if s := d.rest(itemCenter(t, d.hoverDriver, d.c, 1)); s != "" {
		t.Errorf("tip %q over a short name", s)
	}
}

// The tip stays inside its room: it moves left, breaks into lines if it is
// wider, and grows upwards at the bottom.
func TestTextTipRoom(t *testing.T) {
	d := newTipDriver(4, ModeDetails)
	d.rest(d.at(2, 200))
	_, free := d.c.TipShown()

	d.c.TipRoom.Max.X = free.Max.X - 20
	d.frame()
	if _, r := d.c.TipShown(); r != free.Sub(image.Pt(20, 0)) {
		t.Errorf("tip %v, want %v moved left by 20", r, free)
	}

	d.c.TipRoom = image.Rect(0, 0, free.Dx()*2/3, 500)
	d.frame()
	_, r := d.c.TipShown()
	if r.Min.X != 0 || r.Dx() != d.c.TipRoom.Dx() || r.Min.Y != free.Min.Y || r.Dy() <= free.Dy() || r.Dy() >= 2*free.Dy() {
		t.Errorf("broken tip %v, want two lines from the row at y %d", r, free.Min.Y)
	}

	d.c.TipRoom.Max.Y = free.Max.Y
	d.frame()
	if _, up := d.c.TipShown(); up.Max.Y != free.Max.Y || up.Dy() != r.Dy() {
		t.Errorf("tip at the bottom %v, want to end at %d", up, free.Max.Y)
	}
}

// A text that fits its column but reaches beyond the list has a tip too.
func TestTextTipBeyondList(t *testing.T) {
	d := newTipDriver(4, ModeDetails)
	d.c.Columns[0].Width = 350
	d.c.Columns[1].Width, d.c.Columns[1].Align = 500, text.Start
	d.frame()
	if s := d.rest(d.at(0, 60)); s != "" {
		t.Fatalf("tip %q over a text that shows whole", s)
	}
	if s := d.rest(d.at(0, 380)); s != "kind: "+longName {
		t.Fatalf("tip %q over a text beyond the right edge", s)
	}
	d.c.scrollX = 100
	d.frame()
	if s := d.rest(d.at(0, 60)); s != longName {
		t.Fatalf("tip %q over a text beyond the left edge", s)
	}
	if _, r := d.c.TipShown(); r.Min.X != 0 {
		t.Errorf("tip at %v, want at the left edge", r)
	}
}

// The tip goes when the pointer leaves, on scrolling, renaming, NoTips and
// new content; the delay starts over.
func TestTextTipHides(t *testing.T) {
	p := func(d *tipDriver) f32.Point { return d.at(0, 60) }
	for name, f := range map[string]func(d *tipDriver){
		"leave":  func(d *tipDriver) { d.queue(pointer.Event{Kind: pointer.Leave, Position: f32.Pt(-9, -9)}) },
		"scroll": func(d *tipDriver) { d.c.list.Position.First += 2 },
		"rename": func(d *tipDriver) { d.c.StartRename(1, "x", 1) },
		"NoTips": func(d *tipDriver) { d.rows.NoTips = true },
		"content": func(d *tipDriver) {
			d.rows.Cell = func(i, j int) Cell { return Cell{Text: "new " + longName} }
		},
	} {
		d := newTipDriver(100, ModeDetails)
		if s := d.rest(p(d)); s == "" {
			t.Fatalf("%s: no tip", name)
		}
		f(d)
		d.frame()
		if s, _ := d.c.TipShown(); s != "" {
			t.Errorf("%s: tip %q still shown", name, s)
		}
		if s := d.wait(); (name == "scroll" || name == "content") != (s != "") {
			t.Errorf("%s: tip %q after the delay", name, s)
		}
	}
}

// A press goes through the tip to the row below it; the tip hides until the
// pointer goes to another text.
func TestTextTipClick(t *testing.T) {
	d := newTipDriver(4, ModeDetails)
	d.rest(d.at(0, 60))
	_, r := d.c.TipShown()
	over := d.at(0, float32(r.Max.X-5)) // beside the name, on the tip
	d.evs = nil
	d.queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: over})
	d.queue(pointer.Event{Kind: pointer.Release, Position: over})
	if len(d.evs) == 0 || d.evs[0].Kind != RowClicked || d.evs[0].Index != 0 {
		t.Fatalf("events %+v, want a click on row 0", d.evs)
	}

	d = newTipDriver(4, ModeDetails)
	d.rest(d.at(0, 60))
	press := pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: d.at(0, 60)}
	d.queue(press)
	if s := d.wait(); s != "" {
		t.Errorf("tip %q with the button down", s)
	}
	d.queue(pointer.Event{Kind: pointer.Release, Position: d.at(0, 60)})
	if s := d.rest(d.at(0, 65)); s != "" {
		t.Errorf("tip %q after a click on the text", s)
	}
	if s := d.rest(d.at(2, 60)); s == "" {
		t.Error("no tip over another text")
	}
	if s := d.rest(d.at(0, 60)); s == "" {
		t.Error("no tip back over the clicked text")
	}
	d.queue(press)
	d.queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: d.at(2, 60)})
	if s := d.wait(); s != "" {
		t.Errorf("tip %q while dragging over another text", s)
	}
}
