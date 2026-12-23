package widget

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// treeTipDriver is a hoverDriver of a tree 400 px wide.
type treeTipDriver struct {
	*hoverDriver
	tr   *Tree
	rows TreeRows
	now  time.Time
}

func newTreeTipDriver(rows ...TreeRow) *treeTipDriver {
	d := &treeTipDriver{hoverDriver: &hoverDriver{th: theme.New("")}, tr: NewTree(), now: time.Now()}
	d.tr.TipRoom = image.Rect(0, -100, 2000, 500)
	d.rows = TreeRows{N: len(rows), Cursor: -1, Row: func(i int) TreeRow { return rows[i] }}
	d.draw = func(gtx layout.Context) {
		gtx.Now = d.now
		d.tr.Update(gtx, d.rows)
		d.tr.Layout(gtx, d.th, d.rows)
	}
	d.frame()
	d.frame()
	return d
}

func (d *treeTipDriver) at(i int) f32.Point {
	return f32.Pt(100, float32(i*d.tr.rowH+d.tr.rowH/2))
}

func (d *treeTipDriver) wait() string {
	d.now = d.now.Add(tipDelay)
	d.frame()
	s, _ := d.tr.TipShown()
	return s
}

func (d *treeTipDriver) rest(i int) string {
	d.move(d.at(i))
	return d.wait()
}

// textUpTo returns a text of at most w px, less than one letter narrower,
// in the regular or the bold font.
func textUpTo(d *hoverDriver, w int, bold bool) string {
	gtx := tipGtx()
	gtx.Ops = &d.ops
	s := "m"
	for cellTextSize(gtx, d.th, Cell{Text: s + "m", bold: bold}, 0).X <= w {
		s += "m"
	}
	return s
}

// A cut label of the tree shows in full over it after the delay, one that
// fits does not; the indentation, the icon and the bold font count.
func TestTreeTextTip(t *testing.T) {
	long := strings.Repeat("a long folder name ", 5)
	icon := func(px int) Icon { return Icon{} }
	d := newTreeTipDriver(
		TreeRow{Label: "short"},
		TreeRow{Label: long, Depth: 2, Icon: icon, MarkBlanks: true},
		TreeRow{Label: long},
	)
	d.move(d.at(1))
	if s, _ := d.tr.TipShown(); s != "" {
		t.Fatalf("shown at once: %q", s)
	}
	if s := d.wait(); s != long {
		t.Fatalf("tip %q", s)
	}
	pad := int(d.th.Pad)
	x := 3*d.tr.indent + int(d.th.IconSize)
	_, r := d.tr.TipShown()
	if r.Min != image.Pt(x, d.tr.rowH) || r.Dy() != d.tr.rowH || r.Max.X <= 400 {
		t.Errorf("tip %v, want at (%d,%d), one row high, beyond the tree", r, x, d.tr.rowH)
	}
	if s := d.rest(0); s != "" {
		t.Errorf("tip %q over a short label", s)
	}

	// A label that just fits at depth 0 is cut deeper, with an icon, and
	// in bold.
	fits := textUpTo(d.hoverDriver, d.tr.rowW-d.tr.indent-2*pad, false)
	d = newTreeTipDriver(
		TreeRow{Label: fits},
		TreeRow{Label: fits, Depth: 1},
		TreeRow{Label: fits, Icon: icon},
		TreeRow{Label: fits, Bold: true},
	)
	for i, want := range []string{"", fits, fits, fits} {
		if s := d.rest(i); s != want {
			t.Errorf("row %d: tip %q, want %q", i, s, want)
		}
	}
}

// The tip of the tree goes on a press, renaming, NoTips and when the
// pointer leaves; after a click it stays away until another row.
func TestTreeTextTipHides(t *testing.T) {
	long := strings.Repeat("a long folder name ", 5)
	newDriver := func(name string) *treeTipDriver {
		d := newTreeTipDriver(TreeRow{Label: long}, TreeRow{Label: long + "2"})
		if s := d.rest(0); s != long {
			t.Fatalf("%s: tip %q", name, s)
		}
		return d
	}
	for name, f := range map[string]func(d *treeTipDriver){
		"leave":  func(d *treeTipDriver) { d.queue(pointer.Event{Kind: pointer.Leave, Position: f32.Pt(-9, -9)}) },
		"rename": func(d *treeTipDriver) { d.tr.StartRename(1, "x") },
		"NoTips": func(d *treeTipDriver) { d.rows.NoTips = true },
	} {
		d := newDriver(name)
		f(d)
		d.frame()
		if s := d.wait(); s != "" {
			t.Errorf("%s: tip %q", name, s)
		}
	}
	d := newDriver("click")
	d.queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: d.at(0)})
	if s := d.wait(); s != "" {
		t.Errorf("tip %q with the button down", s)
	}
	d.queue(pointer.Event{Kind: pointer.Release, Position: d.at(0)})
	if s := d.rest(0); s != "" {
		t.Errorf("tip %q after a click", s)
	}
	if s := d.rest(1); s != long+"2" {
		t.Errorf("tip %q over another row", s)
	}
}

// The full name of a cut tab shows above the bar, broken into lines if it is
// wider than the room; a tab that fits has none, though the × covers the end
// of its name.
func TestTabNameTip(t *testing.T) {
	d := newTabBarDriver(3)
	long := strings.Repeat("a long tab name ", 4)
	d.items[1].Label = long
	d.b.TipRoom = image.Rect(-50, -500, 1200, 100)
	d.frame(800, 0)
	d.frame(800, 0)
	at := func(i int) f32.Point {
		r := d.b.TabRect(i)
		return f32.Pt(float32(r.Min.X+20), float32(r.Max.Y/2))
	}
	wait := func() string {
		d.skew += tipDelay
		d.frame(800, 0)
		s, _ := d.b.NameTipShown()
		return s
	}
	rest := func(i int) string {
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(i)})
		d.frame(800, 0)
		return wait()
	}
	rowH := int(d.th.RowHeight)
	for _, m := range []TabCloseMode{TabCloseHover, TabCloseAlways, TabCloseNever} {
		d.b.Close = m
		d.frame(800, 0)
		for i, want := range []string{"", long, ""} {
			if s := rest(i); s != want {
				t.Fatalf("mode %d, tab %d: tip %q, want %q", m, i, s, want)
			}
		}
	}
	rest(1)
	if _, r := d.b.NameTipShown(); r.Min != image.Pt(d.b.TabRect(1).Min.X, -rowH) || r.Max.Y != 0 {
		t.Errorf("tip %v, want above tab %v", r, d.b.TabRect(1))
	}
	d.b.TipRoom = image.Rect(0, -500, 200, 100)
	d.frame(800, 0)
	if _, r := d.b.NameTipShown(); r.Min.X != 0 || r.Max.X != 200 || r.Max.Y != 0 || r.Dy() <= rowH {
		t.Errorf("tip %v, want lines within the room, ending at the bar", r)
	}
	d.b.TipRoom = image.Rect(-50, -500, 1200, 100)

	d.b.NoTips = true
	d.frame(800, 0)
	if s := wait(); s != "" {
		t.Errorf("tip %q with NoTips", s)
	}
	d.b.NoTips = false
	if s := rest(1); s != long {
		t.Fatalf("tip %q after NoTips", s)
	}

	// Gone after a click, until another tab was under the pointer.
	d.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(1)})
	d.frame(800, 0)
	if s := wait(); s != "" {
		t.Errorf("tip %q with the button down", s)
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(1)})
	d.frame(800, 0)
	if s := rest(1); s != "" {
		t.Errorf("tip %q after a click", s)
	}
	rest(0)
	if s := rest(1); s != long {
		t.Errorf("tip %q back on the tab", s)
	}

	// A tab dragged off the long one leaves the pointer where it was dropped.
	d.items[2].Label = long + "2"
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(1)},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(2)},
	)
	d.frame(800, 0)
	d.items[1], d.items[2] = d.items[2], d.items[1] // TabMoved: another name where the drag began
	d.frame(800, 0)
	if s := wait(); s != "" {
		t.Errorf("tip %q while dragging", s)
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(2)})
	d.frame(800, 0)
	if s := wait(); s != long {
		t.Errorf("tip %q after dropping on tab 2", s)
	}
}
