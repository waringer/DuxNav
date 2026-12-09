package ui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestHorizontalScroll(t *testing.T) {
	d := newFileDriver(t, "a", "b")
	d.u.ws.ToggleDual() // full width: the default columns fit
	d.settle()
	list := d.tv().list
	listTop := markerHeight + float32(d.u.th.BarHeight) + 1
	headerY := listTop + (float32(d.u.th.RowHeight)+4)/2
	d.frame()
	if !list.HBar().Empty() || list.ScrollX() != 0 {
		t.Fatal("scrollbar although the columns fit")
	}
	list.Columns[colName].Width = 1500 // wider than the window
	d.frame()
	d.frame() // the scroll range of the router lags one frame behind
	bar := list.HBar()
	if bar.Empty() {
		t.Fatal("no scrollbar")
	}
	maxX := 0
	for _, c := range list.Columns {
		maxX += int(c.Width)
	}
	maxX -= bar.Dx()

	// Shift+wheel (Gio reports it as horizontal scroll) over the rows.
	row := d.rowPoint(0)
	wheel := func(dx float32) {
		d.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: row, Scroll: f32.Pt(dx, 0), Modifiers: key.ModShift})
		d.frame()
	}
	wheel(120)
	if got := list.ScrollX(); got != 120 {
		t.Fatalf("wheel: scrollX %d", got)
	}
	wheel(-500)
	if got := list.ScrollX(); got != 0 {
		t.Fatalf("wheel back: scrollX %d", got)
	}

	// A click on the track jumps there (as in the vertical scrollbar),
	// dragging the thumb scrolls back.
	y := listTop + float32(bar.Min.Y+bar.Dy()/2)
	d.click(f32.Pt(float32(bar.Max.X-2), y))
	d.frame()
	if got := list.ScrollX(); got != maxX {
		t.Fatalf("track click: scrollX %d, want %d", got, maxX)
	}
	thumbX := float32(bar.Max.X - 20)
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(thumbX, y)},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(thumbX-50, y)},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(thumbX-2000, y)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(thumbX-2000, y)},
	)
	d.frame()
	d.frame()
	if got := list.ScrollX(); got != 0 {
		t.Fatalf("drag: scrollX %d", got)
	}

	// ← → scroll as well; Alt+← stays Back.
	d.click(row)
	d.key(key.NameRightArrow, 0)
	if got := list.ScrollX(); got != int(hScrollStep) {
		t.Fatalf("→: scrollX %d", got)
	}
	d.key(key.NameLeftArrow, 0)
	if got := list.ScrollX(); got != 0 {
		t.Fatalf("←: scrollX %d", got)
	}
	d.key(key.NameEnd, 0)
	for range 40 {
		d.key(key.NameRightArrow, 0)
	}

	// Header clicks hit the scrolled columns: the right edge is now the
	// last column.
	d.click(f32.Pt(float32(bar.Max.X-15), headerY))
	if got := int(d.u.lister().Sort.Key); got != len(list.Columns)-1 {
		t.Fatalf("header click sorts column %d", got)
	}

	// Narrower columns pull the position back.
	list.Columns[colName].Width = 200
	d.frame()
	if !list.HBar().Empty() || list.ScrollX() != 0 {
		t.Fatalf("after shrinking: bar %v scrollX %d", list.HBar(), list.ScrollX())
	}
}

func TestColumnFitOnBorderDoubleClick(t *testing.T) {
	long := "a rather long file name for fitting.txt"
	d := newFileDriver(t, "x", long)
	d.u.ws.ToggleDual()
	d.settle()
	list := d.tv().list
	list.Columns[colName].Width = 600
	d.frame()
	headerY := markerHeight + float32(d.u.th.BarHeight) + 1 + (float32(d.u.th.RowHeight)+4)/2
	border := f32.Pt(600, headerY)

	// A single press on the border only starts resizing.
	d.click(border)
	d.frame()
	if list.Columns[colName].Width != 600 {
		t.Fatal("single click changed the width")
	}
	d.click(border)
	d.frame()
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	// The name column has the icon slot before the text.
	want := d.u.th.TextWidth(gtx, long) + int(d.u.th.Pad+d.u.th.IconSize)
	got := int(list.Columns[colName].Width)
	if got < want {
		t.Fatalf("fitted width %d, longest text %d", got, want)
	}
	sum := func() int {
		n := 0
		for _, c := range list.Columns {
			n += int(c.Width)
		}
		return n
	}
	d.frame()
	if !list.HBar().Empty() {
		t.Fatal("fitting the name column produced a horizontal scrollbar")
	}

	// If all columns are narrower than the list, the fitted column (left
	// of the double clicked border) takes the rest; the others stay.
	list.Columns[colName].Width = 300
	d.frame()
	nameW := list.Columns[colName].Width
	sizeBorder := f32.Pt(float32(nameW)+float32(list.Columns[colSize].Width), headerY)
	d.click(sizeBorder)
	d.click(sizeBorder)
	d.frame()
	if list.Columns[colName].Width != nameW {
		t.Fatalf("name column changed to %v (was %v)", list.Columns[colName].Width, nameW)
	}
	if !list.HBar().Empty() {
		t.Fatal("filling produced a horizontal scrollbar")
	}
	if listW, viewW := sum(), list.ViewWidth(); listW < viewW-8 || listW > viewW {
		t.Fatalf("columns %d wide, list %d", listW, viewW)
	}
	if list.Columns[colSize].Width < 90 {
		t.Fatalf("size column %v did not take the free space", list.Columns[colSize].Width)
	}
}
