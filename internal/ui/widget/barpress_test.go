package widget

import (
	"image"
	"runtime"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// queuePointer queues a pointer event of kind at p, with the primary
// button held for presses and moves.
func queuePointer(r *input.Router, kind pointer.Kind, p image.Point) {
	ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))}
	if kind != pointer.Release {
		ev.Buttons = pointer.ButtonPrimary
	}
	r.Queue(ev)
}

// barGtx is a context of w×40 pixels (1 px per dp) for router r.
func barGtx(ops *op.Ops, r *input.Router, w int) layout.Context {
	ops.Reset()
	return layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, 40)), Now: time.Now(), Source: r.Source()}
}

// A button of the NavBar is drawn pressed while the primary button is held
// on it, not while the pointer is off it; a greyed button never.
func TestNavBarPressed(t *testing.T) {
	var n NavBar
	var router input.Router
	var ops op.Ops
	th := theme.New("")
	frame := func(kind pointer.Kind, p image.Point) {
		queuePointer(&router, kind, p)
		gtx := barGtx(&ops, &router, 400)
		n.Layout(gtx, th, func(a NavAction) bool { return a != NavForward })
		router.Frame(gtx.Ops)
	}
	check := func(when string, want NavAction, on bool) {
		t.Helper()
		if a, ok := n.Pressed(); ok != on || on && a != want {
			t.Errorf("%s: pressed %v %v, want %v %v", when, a, ok, want, on)
		}
	}
	h := int(th.BarHeight) // the width of a button at 1 px per dp
	up := image.Pt(int(NavUp)*h+h/2, h/2)
	frame(pointer.Move, up)
	check("hovered", 0, false)
	frame(pointer.Press, up)
	check("pressed", NavUp, true)
	frame(pointer.Move, image.Pt(up.X, 200))
	check("dragged off", 0, false)
	frame(pointer.Move, up)
	check("back on it", NavUp, true)
	frame(pointer.Release, up)
	check("released", 0, false)

	fwd := image.Pt(int(NavForward)*h+h/2, h/2)
	frame(pointer.Press, fwd)
	check("greyed", 0, false)
	frame(pointer.Release, fwd)
}

// The icon, ‹, a segment and a separator of the Breadcrumb are drawn
// pressed while held; a dragged segment is not; Open draws its separator
// pressed without a press.
func TestBreadcrumbPressed(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	const path = `C:\Alpha folder\Bravo folder\Charlie folder\Delta folder`
	d := &crumbDriver{th: theme.New("")}
	d.b.Icon = func(int) Icon { return Icon{} }
	w := 300
	d.frame(path, w)
	d.frame(path, w)
	segs := d.b.Segments()
	if d.b.backRect.Empty() || len(segs) < 2 {
		t.Fatalf("‹ %v, %d segments", d.b.backRect, len(segs))
	}
	at := func(kind pointer.Kind, p image.Point) {
		queuePointer(&d.router, kind, p)
		d.frame(path, w)
	}
	check := func(when string, part CrumbPart, p string) {
		t.Helper()
		if gp, gs := d.b.Pressed(); gp != part || gs != p {
			t.Errorf("%s: pressed %v %q, want %v %q", when, gp, gs, part, p)
		}
	}
	centre := func(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }
	seg := segs[0]
	sx, ok := d.b.SeparatorX(len(d.b.segmentsOf(path)) - len(segs))
	if !ok {
		t.Fatal("no separator after the first shown segment")
	}
	sep := image.Pt(sx+2, 14)
	for _, c := range []struct {
		name string
		p    image.Point
		part CrumbPart
		path string
	}{
		{"icon", image.Pt(5, 14), CrumbRoot, ""},
		{"‹", centre(d.b.backRect), CrumbBack, ""},
		{"segment", centre(seg.Rect), CrumbPath, seg.Path},
		{"separator", sep, CrumbSeparator, seg.Path},
	} {
		at(pointer.Move, c.p)
		check(c.name+" hovered", CrumbNone, "")
		at(pointer.Press, c.p)
		check(c.name+" pressed", c.part, c.path)
		at(pointer.Move, image.Pt(c.p.X, 200))
		check(c.name+" dragged off", CrumbNone, "")
		at(pointer.Release, image.Pt(c.p.X, 200))
		if d.b.Editing {
			t.Fatalf("%s: editing", c.name)
		}
	}

	// Off a segment by less than dragSlop (onto its separator): no drag,
	// but not pressed.
	r := seg.Rect
	edge := image.Pt(r.Max.X-1, 14)
	d.b.Dragged() // that of the segment dragged off above
	at(pointer.Press, edge)
	check("segment at its edge", CrumbPath, seg.Path)
	at(pointer.Move, edge.Add(image.Pt(2, 0)))
	if _, ok := d.b.Dragged(); ok {
		t.Fatal("drag within dragSlop")
	}
	check("segment left by less than dragSlop", CrumbNone, "")
	at(pointer.Release, edge.Add(image.Pt(2, 0)))

	// A segment dragged within itself (beyond dragSlop) is no click.
	from := image.Pt(r.Min.X+2, 14)
	to := from.Add(image.Pt(int(dragSlop)+2, 0))
	if !to.In(r) {
		t.Fatalf("%v is off the segment %v", to, r)
	}
	at(pointer.Press, from)
	at(pointer.Move, to)
	if _, ok := d.b.Dragged(); !ok {
		t.Fatal("no drag")
	}
	check("segment dragged", CrumbNone, "")
	at(pointer.Release, to)

	at(pointer.Move, image.Pt(5, 200))
	d.b.Open = &Dropdown{Path: seg.Path}
	d.frame(path, w)
	check("open", CrumbSeparator, seg.Path)
	d.b.Open = &Dropdown{Path: `C:\elsewhere`}
	d.frame(path, w)
	check("another open", CrumbNone, "")
}

// A button of the status bar is drawn pressed while the primary button is
// held on it, not while the pointer is off it; Open draws an item pressed.
func TestStatusPressed(t *testing.T) {
	var router input.Router
	var ops op.Ops
	th := theme.New("")
	var jobs, item StatusButton
	s := Status{Left: "x", Jobs: "2 jobs", JobsTag: &jobs, Items: []StatusItem{{Text: "Filter ▾", Tag: &item}}}
	var itemR image.Rectangle
	frame := func() {
		gtx := barGtx(&ops, &router, 800)
		StatusClicked(gtx, &jobs)
		StatusClicked(gtx, &item)
		itemR = StatusItemRects(gtx, th, s)[0]
		LayoutStatus(gtx, th, s)
		router.Frame(gtx.Ops)
	}
	frame()
	// The jobs text ends a padding before the right edge (no Right).
	gtx := barGtx(new(op.Ops), &router, 800)
	pad := gtx.Dp(th.Pad)
	jobsAt := image.Pt(800-pad-(th.TextWidth(gtx, s.Jobs)+pad)/2, itemR.Dy()/2)
	at := func(kind pointer.Kind, p image.Point) {
		queuePointer(&router, kind, p)
		frame()
	}
	for _, c := range []struct {
		name string
		b    *StatusButton
		p    image.Point
	}{
		{"item", &item, itemR.Min.Add(itemR.Size().Div(2))},
		{"jobs", &jobs, jobsAt},
	} {
		at(pointer.Move, c.p)
		if c.b.Pressed() {
			t.Fatalf("%s: pressed when hovered", c.name)
		}
		at(pointer.Press, c.p)
		if !c.b.Pressed() {
			t.Fatalf("%s: not pressed", c.name)
		}
		at(pointer.Move, image.Pt(c.p.X, 200))
		if c.b.Pressed() {
			t.Fatalf("%s: pressed when dragged off", c.name)
		}
		at(pointer.Move, c.p)
		if !c.b.Pressed() {
			t.Fatalf("%s: not pressed back on it", c.name)
		}
		at(pointer.Release, c.p)
		if c.b.Pressed() {
			t.Fatalf("%s: pressed after the release", c.name)
		}
	}
	s.Items[0].Open = true
	frame()
	if !item.Pressed() || jobs.Pressed() {
		t.Fatalf("open: item %v, jobs %v", item.Pressed(), jobs.Pressed())
	}
}

// + and ‹ › of the TabBar are drawn pressed while the primary button is
// held on them, not while the pointer is off them.
func TestTabBarPressed(t *testing.T) {
	d := newTabBarDriver(20)
	d.frame(600, 0)
	d.frame(600, 0)
	at := func(kind pointer.Kind, p image.Point) {
		queuePointer(&d.router, kind, p)
		d.frame(600, 0)
	}
	d.b.first = 2 // ‹ stays enabled after a scroll
	d.frame(600, 0)
	for name, r := range map[string]image.Rectangle{"+": d.b.plus, "‹": d.b.left, "›": d.b.right} {
		c := r.Min.Add(r.Size().Div(2))
		at(pointer.Move, c)
		if !d.b.PressedRect().Empty() {
			t.Fatalf("%s: pressed when hovered", name)
		}
		at(pointer.Press, c)
		if d.b.PressedRect() != r {
			t.Fatalf("%s: pressed %v, want %v", name, d.b.PressedRect(), r)
		}
		at(pointer.Move, image.Pt(c.X, 200))
		if !d.b.PressedRect().Empty() {
			t.Fatalf("%s: pressed when dragged off", name)
		}
		at(pointer.Move, c)
		if d.b.PressedRect() != r {
			t.Fatalf("%s: not pressed back on it", name)
		}
		at(pointer.Release, c)
		if !d.b.PressedRect().Empty() {
			t.Fatalf("%s: pressed after the release", name)
		}
		d.b.first = 2 // undo the scroll
		d.frame(600, 0)
	}
	// Held on + and moved onto › or a tab within the bar: nothing is drawn
	// pressed.
	plus := d.b.plus.Min.Add(d.b.plus.Size().Div(2))
	at(pointer.Press, plus)
	for name, r := range map[string]image.Rectangle{"›": d.b.right, "tab": d.b.tabs[3]} {
		at(pointer.Move, r.Min.Add(r.Size().Div(2)))
		if !d.b.PressedRect().Empty() {
			t.Fatalf("held on + over %s: pressed %v", name, d.b.PressedRect())
		}
	}
	at(pointer.Release, d.b.tabs[3].Min.Add(image.Pt(5, 5)))

	// A press on a tab presses no button.
	c := d.b.tabs[2].Min.Add(image.Pt(5, 5))
	at(pointer.Press, c)
	if !d.b.PressedRect().Empty() {
		t.Fatalf("tab: pressed %v", d.b.PressedRect())
	}
	at(pointer.Release, c)
}
