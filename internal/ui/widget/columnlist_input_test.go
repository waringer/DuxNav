package widget

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// clDriver lays out a ColumnList of 400×300 px through a router and
// collects the events of Update. Event times and gtx.Now advance only by
// wait (and by later between independent clicks).
type clDriver struct {
	th     *theme.Theme
	router input.Router
	ops    op.Ops
	c      *ColumnList
	rows   Rows
	sel    map[int]bool
	now    time.Time
	t      time.Duration
	evs    []ListEvent
}

// newCLDriver returns a driver of n rows in mode m with the columns cols
// (default: Name 200, Size 100, Date 100).
func newCLDriver(n int, m Mode, cols ...Column) *clDriver {
	if len(cols) == 0 {
		cols = []Column{{Title: "Name", Width: 200}, {Title: "Size", Width: 100}, {Title: "Date", Width: 100}}
	}
	d := &clDriver{th: theme.New(""), c: NewColumnList(slices.Clone(cols)), sel: map[int]bool{},
		now: time.Unix(1000, 0), t: time.Second}
	d.c.Mode = m
	d.rows = Rows{N: n, Cursor: -1, Content: 1,
		Selected: func(i int) bool { return d.sel[i] },
		Cell:     func(i, j int) Cell { return Cell{Text: "file name"} },
		Icon:     func(i, px int) Icon { return Icon{} },
	}
	d.frame()
	d.frame()
	d.take()
	return d
}

func (d *clDriver) gtx() layout.Context {
	return layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(400, 300)), Source: d.router.Source(), Now: d.now}
}

func (d *clDriver) frame() {
	d.ops.Reset()
	gtx := d.gtx()
	d.evs = append(d.evs, d.c.Update(gtx, d.rows.N)...)
	d.c.Layout(gtx, d.th, d.rows)
	d.router.Frame(gtx.Ops)
}

// queue sends pointer events (mouse, at the current time) and draws two
// frames.
func (d *clDriver) queue(evs ...pointer.Event) {
	for _, e := range evs {
		e.Source = pointer.Mouse
		e.Time = d.t
		d.router.Queue(e)
	}
	d.frame()
	d.frame()
}

func (d *clDriver) press(p f32.Point, b pointer.Buttons, mods key.Modifiers) {
	d.queue(pointer.Event{Kind: pointer.Press, Position: p, Buttons: b, Modifiers: mods})
}

func (d *clDriver) drag(p f32.Point, b pointer.Buttons) {
	d.queue(pointer.Event{Kind: pointer.Move, Position: p, Buttons: b}) // the router makes it a Drag
}

func (d *clDriver) release(p f32.Point, mods key.Modifiers) {
	d.queue(pointer.Event{Kind: pointer.Release, Position: p, Modifiers: mods})
}

func (d *clDriver) click(p f32.Point, b pointer.Buttons, mods key.Modifiers) {
	d.press(p, b, mods)
	d.release(p, mods)
}

// wait advances the event time and gtx.Now by dt.
func (d *clDriver) wait(dt time.Duration) {
	d.t += dt
	d.now = d.now.Add(dt)
}

// later waits beyond the double click time: the next click is a new one.
func (d *clDriver) later() { d.wait(2 * DoubleClickTime) }

// take returns the events collected so far and clears them.
func (d *clDriver) take() []ListEvent {
	evs := d.evs
	d.evs = nil
	return evs
}

// rowPt returns a point at x in row i (Details), relative to the list.
func (d *clDriver) rowPt(x float32, i int) f32.Point {
	header := d.th.RowHeight + 4
	return f32.Pt(x, float32(header)+float32(i*d.c.rowH)+float32(d.c.rowH)/2)
}

// headerPt returns a point at x in the header.
func headerPt(x float32) f32.Point { return f32.Pt(x, 10) }

func kindsOf(evs []ListEvent) []ListEventKind {
	ks := make([]ListEventKind, len(evs))
	for i, e := range evs {
		ks[i] = e.Kind
	}
	return ks
}

// only returns the single event of kind k in evs, failing otherwise.
func only(t *testing.T, what string, evs []ListEvent, k ListEventKind) ListEvent {
	t.Helper()
	var found []ListEvent
	for _, e := range evs {
		if e.Kind == k {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s: want one event of kind %d, got kinds %v", what, k, kindsOf(evs))
	}
	return found[0]
}

func none(t *testing.T, what string, evs []ListEvent, k ListEventKind) {
	t.Helper()
	if slices.Contains(kindsOf(evs), k) {
		t.Fatalf("%s: unexpected event of kind %d in %v", what, k, kindsOf(evs))
	}
}

func colTitles(c *ColumnList) []string {
	var s []string
	for _, col := range c.Columns {
		s = append(s, col.Title)
	}
	return s
}

// TestColumnListHeaderDrag: dragging a border resizes the column (not
// below 24 px), dragging a title beyond the slop moves the column (never
// in front of FixedCols), a click without a drag sorts with the modifiers,
// a right click opens the header menu and a double click on a border fits
// the column to its content.
func TestColumnListHeaderDrag(t *testing.T) {
	wide := []Column{{Title: "Name", Width: 200}, {Title: "Size", Width: 150}, {Title: "Date", Width: 150}}
	d := newCLDriver(3, ModeDetails, wide...)
	c := d.c
	b := pointer.ButtonPrimary

	d.press(headerPt(200), b, 0)
	d.drag(headerPt(250), b)
	d.release(headerPt(250), 0)
	if w := c.Columns[0].Width; w != 250 {
		t.Fatalf("width after dragging the border by 50: %v", w)
	}
	none(t, "resize", d.take(), SortClicked)

	d.later()
	d.press(headerPt(250), b, 0)
	d.drag(headerPt(10), b)
	d.release(headerPt(10), 0)
	if w := c.Columns[0].Width; w != 24 {
		t.Fatalf("width after dragging the border far left: %v, want 24", w)
	}
	d.take()
	c.Columns[0].Width = 200

	// Move Name behind Size.
	d.later()
	d.press(headerPt(100), b, 0)
	d.drag(headerPt(300), b)
	d.drag(headerPt(300), b)
	d.release(headerPt(300), 0)
	ev := only(t, "move", d.take(), ColumnMoved)
	if ev.Index != 0 || ev.To != 1 || !slices.Equal(colTitles(c), []string{"Size", "Name", "Date"}) {
		t.Fatalf("moved %d to %d, columns %v", ev.Index, ev.To, colTitles(c))
	}
	// Within the slop it is a click: sort.
	d.later()
	d.press(headerPt(100), b, key.ModCtrl)
	d.drag(headerPt(102), b)
	d.release(headerPt(102), key.ModCtrl)
	evs := d.take()
	none(t, "small drag", evs, ColumnMoved)
	if ev := only(t, "sort", evs, SortClicked); ev.Index != 0 || ev.Mods != key.ModCtrl {
		t.Fatalf("sort clicked on %d with %v", ev.Index, ev.Mods)
	}

	// FixedCols: the first column stays where it is, none goes in front.
	c.FixedCols = 1
	d.later()
	d.press(headerPt(100), b, 0)
	d.drag(headerPt(300), b)
	d.drag(headerPt(300), b)
	d.release(headerPt(300), 0)
	none(t, "fixed column dragged", d.take(), ColumnMoved)
	d.later()
	d.press(headerPt(370), b, 0)
	d.drag(headerPt(10), b)
	d.drag(headerPt(10), b)
	d.release(headerPt(10), 0)
	ev = only(t, "move to the front", d.take(), ColumnMoved)
	if ev.Index != 2 || ev.To != 1 || !slices.Equal(colTitles(c), []string{"Size", "Date", "Name"}) {
		t.Fatalf("moved %d to %d, columns %v", ev.Index, ev.To, colTitles(c))
	}

	d.later()
	d.press(headerPt(250), pointer.ButtonSecondary, 0)
	if ev := only(t, "header menu", d.take(), HeaderMenu); ev.Index != 1 {
		t.Fatalf("header menu on column %d, want 1", ev.Index)
	}
	d.release(headerPt(250), 0)

	// Double click on the right border of the first column: fit.
	c.Columns, c.FixedCols = slices.Clone(wide), 0
	d.frame()
	d.later()
	d.click(headerPt(200), b, 0)
	d.later()
	d.click(headerPt(200), b, 0)
	if w := c.Columns[0].Width; w != 200 {
		t.Fatalf("width %v after two single clicks on the border", w)
	}
	d.later()
	d.click(headerPt(200), b, 0)
	d.wait(DoubleClickTime / 5)
	d.click(headerPt(200), b, 0)
	if w := c.Columns[0].Width; w >= 200 {
		t.Fatalf("width %v after the double click on the border: not fitted to the short names", w)
	}
}

// TestColumnListClicks: a press on a row reports it at once, one on the
// free area as -1; a double click activates (with Ctrl only with
// ModActivate); a right click and a plain click on a selected row are
// reported at the release; FreeActivate reports a double click on the free
// area, ExtraButtons the mouse buttons 4 and 5.
func TestColumnListClicks(t *testing.T) {
	d := newCLDriver(3, ModeDetails)
	c := d.c
	b := pointer.ButtonPrimary
	d.sel[1] = true

	d.press(d.rowPt(50, 0), b, 0)
	if ev := only(t, "press on row 0", d.take(), RowClicked); ev.Index != 0 {
		t.Fatalf("clicked %d, want 0", ev.Index)
	}
	d.release(d.rowPt(50, 0), 0)
	d.later()
	d.click(d.rowPt(50, 5), b, 0)
	if ev := only(t, "click on the free area", d.take(), RowClicked); ev.Index != -1 {
		t.Fatalf("clicked %d on the free area, want -1", ev.Index)
	}

	d.later()
	d.click(d.rowPt(50, 0), b, 0)
	d.wait(DoubleClickTime / 5)
	d.click(d.rowPt(50, 0), b, 0)
	if ev := only(t, "double click", d.take(), RowActivated); ev.Index != 0 {
		t.Fatalf("activated %d, want 0", ev.Index)
	}
	d.later()
	d.click(d.rowPt(50, 0), b, key.ModCtrl)
	d.wait(DoubleClickTime / 5)
	d.click(d.rowPt(50, 0), b, key.ModCtrl)
	none(t, "Ctrl double click", d.take(), RowActivated)
	c.ModActivate = true
	d.later()
	d.click(d.rowPt(50, 0), b, key.ModCtrl)
	d.wait(DoubleClickTime / 5)
	d.click(d.rowPt(50, 0), b, key.ModCtrl)
	if ev := only(t, "Ctrl double click with ModActivate", d.take(), RowActivated); ev.Mods != key.ModCtrl {
		t.Fatalf("activated with %v", ev.Mods)
	}

	d.later()
	d.press(d.rowPt(50, 2), pointer.ButtonSecondary, 0)
	none(t, "right press", d.take(), RowClicked)
	d.release(d.rowPt(50, 2), 0)
	if ev := only(t, "right click", d.take(), RowClicked); ev.Index != 2 || !ev.Secondary {
		t.Fatalf("right click: %+v", ev)
	}

	d.later()
	d.press(d.rowPt(50, 1), b, 0)
	none(t, "press on a selected row", d.take(), RowClicked)
	d.release(d.rowPt(50, 1), 0)
	if ev := only(t, "click on a selected row", d.take(), RowClicked); ev.Index != 1 {
		t.Fatalf("clicked %d, want 1", ev.Index)
	}
	d.later()
	d.press(d.rowPt(50, 1), b, key.ModCtrl)
	only(t, "Ctrl press on a selected row", d.take(), RowClicked)
	d.release(d.rowPt(50, 1), key.ModCtrl)

	d.later()
	d.click(d.rowPt(50, 6), b, 0)
	d.wait(DoubleClickTime / 5)
	d.click(d.rowPt(50, 6), b, 0)
	none(t, "double click on the free area", d.take(), RowActivated)
	c.FreeActivate = true
	d.later()
	d.click(d.rowPt(50, 6), b, 0)
	d.wait(DoubleClickTime / 5)
	d.click(d.rowPt(50, 6), b, 0)
	if ev := only(t, "FreeActivate", d.take(), RowActivated); ev.Index != -1 {
		t.Fatalf("activated %d on the free area", ev.Index)
	}

	d.later()
	d.click(d.rowPt(50, 2), pointer.ButtonQuaternary, 0)
	none(t, "button 4 without ExtraButtons", d.take(), RowClicked)
	c.ExtraButtons = true
	d.later()
	d.click(d.rowPt(50, 2), pointer.ButtonQuaternary, 0)
	if ev := only(t, "button 4", d.take(), RowClicked); ev.Index != 2 || ev.Extra != pointer.ButtonQuaternary {
		t.Fatalf("button 4: %+v", ev)
	}
}

// TestColumnListBand: with Band a drag outside the name column (or on the
// free area) draws a rubber band, one on the name drags the row; Cancel
// ends the band.
func TestColumnListBand(t *testing.T) {
	d := newCLDriver(5, ModeDetails)
	d.c.Band = true
	b := pointer.ButtonPrimary

	// Within the slop it stays a click, reported at the release.
	d.press(d.rowPt(300, 0), b, 0)
	none(t, "press beside the name", d.take(), RowClicked)
	d.drag(d.rowPt(302, 0), b)
	none(t, "small drag beside the name", d.take(), BandChanged)
	d.release(d.rowPt(302, 0), 0)
	if ev := only(t, "click beside the name", d.take(), RowClicked); ev.Index != 0 {
		t.Fatalf("clicked %d, want 0", ev.Index)
	}

	d.later()
	d.press(d.rowPt(300, 0), b, 0)
	d.drag(d.rowPt(300, 2), b)
	if ev := only(t, "band", d.take(), BandChanged); ev.Index != 0 || ev.To != 2 {
		t.Fatalf("band from %d to %d, want 0 to 2", ev.Index, ev.To)
	}
	d.release(d.rowPt(300, 2), 0)
	evs := d.take()
	only(t, "band released", evs, BandEnded)
	none(t, "band released", evs, RowClicked)

	d.later()
	d.press(d.rowPt(50, 0), b, 0)
	d.drag(d.rowPt(52, 0), b)
	none(t, "small drag on the name", d.take(), RowDragged)
	d.release(d.rowPt(52, 0), 0)

	d.later()
	d.press(d.rowPt(50, 0), b, 0)
	d.drag(d.rowPt(50, 2), b)
	evs = d.take()
	none(t, "drag on the name", evs, BandChanged)
	if ev := only(t, "drag on the name", evs, RowDragged); ev.Index != 0 {
		t.Fatalf("dragged row %d, want 0", ev.Index)
	}
	d.release(d.rowPt(50, 2), 0)

	d.later()
	d.press(d.rowPt(50, 7), b, 0)
	d.drag(d.rowPt(300, 3), b)
	only(t, "band from the free area", d.take(), BandChanged)
	d.queue(pointer.Event{Kind: pointer.Cancel})
	only(t, "cancelled band", d.take(), BandEnded)
	if d.c.band.active {
		t.Fatal("band still active after Cancel")
	}
}

// TestColumnListSlowClick: a click on the name of a selected row of the
// focused list becomes a slow click once the double click time passed;
// a second click before that is a double click and no slow click.
func TestColumnListSlowClick(t *testing.T) {
	d := newCLDriver(3, ModeDetails)
	d.sel[1] = true
	d.rows.Focused = true
	d.frame()
	b := pointer.ButtonPrimary

	d.click(d.rowPt(50, 1), b, 0)
	d.wait(DoubleClickTime / 5)
	d.frame()
	none(t, "before the double click time", d.take(), RowSlowClick)
	d.wait(DoubleClickTime)
	d.frame()
	if ev := only(t, "slow click", d.take(), RowSlowClick); ev.Index != 1 {
		t.Fatalf("slow click on %d, want 1", ev.Index)
	}

	d.later()
	d.click(d.rowPt(50, 1), b, 0)
	d.wait(DoubleClickTime / 5)
	d.click(d.rowPt(50, 1), b, 0)
	d.wait(2 * DoubleClickTime)
	d.frame()
	evs := d.take()
	only(t, "double click", evs, RowActivated)
	none(t, "double click", evs, RowSlowClick)
}

// TestColumnListExpander: a primary press on the expander of a row reports
// RowToggled and nothing else; beside it the row is clicked as before.
func TestColumnListExpander(t *testing.T) {
	d := newCLDriver(3, ModeDetails)
	exp := []Expander{Expanded, Collapsed, NoExpander}
	d.rows.Indent = func(i int) int { return min(i, 1) }
	d.rows.Expander = func(i int) Expander { return exp[i] }
	d.frame()
	gtx := d.gtx()
	slot := float32(iconSlot(gtx, d.th))
	b := pointer.ButtonPrimary

	d.click(d.rowPt(slot/2, 0), b, 0)
	evs := d.take()
	if ev := only(t, "expander of row 0", evs, RowToggled); ev.Index != 0 {
		t.Fatalf("toggled %d, want 0", ev.Index)
	}
	none(t, "expander of row 0", evs, RowClicked)

	d.later()
	d.click(d.rowPt(slot*1.5, 1), b, 0)
	if ev := only(t, "expander of row 1 (indented)", d.take(), RowToggled); ev.Index != 1 {
		t.Fatalf("toggled %d, want 1", ev.Index)
	}

	d.later()
	d.click(d.rowPt(slot/2, 1), b, 0)
	evs = d.take()
	none(t, "left of the expander of row 1", evs, RowToggled)
	only(t, "left of the expander of row 1", evs, RowClicked)

	d.later()
	d.click(d.rowPt(slot/2, 2), b, 0)
	evs = d.take()
	none(t, "row without expander", evs, RowToggled)
	only(t, "row without expander", evs, RowClicked)

	d.later()
	d.click(d.rowPt(slot/2, 0), pointer.ButtonSecondary, 0)
	none(t, "right click on the expander", d.take(), RowToggled)
}
