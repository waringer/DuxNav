package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// pressDriver lays out a widget of 100×30 pixels (1 px per dp) and sends
// it pointer events.
type pressDriver struct {
	router input.Router
	ops    op.Ops
	draw   func(gtx layout.Context)
}

func (d *pressDriver) at(kind pointer.Kind, p image.Point) {
	ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))}
	if kind != pointer.Release {
		ev.Buttons = pointer.ButtonPrimary
	}
	d.router.Queue(ev)
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(100, 30)), Now: time.Now(), Source: d.router.Source()}
	d.draw(gtx)
	d.router.Frame(gtx.Ops)
}

// The buttons of the panels and of the job window are drawn pressed while
// the primary button is held on them, not while the pointer is off them;
// disabled ones never.
func TestPanelButtonsPressed(t *testing.T) {
	th := theme.New("")
	for _, c := range []struct {
		name string
		draw func(gtx layout.Context, b *widget.Button, on bool)
		off  bool // has a disabled state
	}{
		{"close", func(gtx layout.Context, b *widget.Button, _ bool) { closeButton(gtx, th, b, false) }, false},
		{"focus", func(gtx layout.Context, b *widget.Button, on bool) { focusButton(gtx, th, b, "Go", on) }, true},
		{"panel", func(gtx layout.Context, b *widget.Button, on bool) { panelButton(gtx, th, b, "Go", on, text.Middle) }, true},
		{"form", func(gtx layout.Context, b *widget.Button, on bool) { layoutFormButton(gtx, th, b, "", "Go", on, false) }, true},
		{"job", func(gtx layout.Context, b *widget.Button, on bool) { jobButtonSel(gtx, th, b, "", "Go", on, false) }, true},
	} {
		var b widget.Button
		on := true
		d := &pressDriver{draw: func(gtx layout.Context) { c.draw(gtx, &b, on) }}
		in, out := image.Pt(50, 15), image.Pt(50, 200)
		d.at(pointer.Move, in)
		if b.DrawnPressed() {
			t.Fatalf("%s: pressed when hovered", c.name)
		}
		d.at(pointer.Press, in)
		if !b.DrawnPressed() {
			t.Fatalf("%s: not pressed", c.name)
		}
		d.at(pointer.Move, out)
		if b.DrawnPressed() {
			t.Fatalf("%s: pressed when dragged off", c.name)
		}
		d.at(pointer.Move, in)
		if !b.DrawnPressed() {
			t.Fatalf("%s: not pressed back on it", c.name)
		}
		d.at(pointer.Release, in)
		if b.DrawnPressed() {
			t.Fatalf("%s: pressed after the release", c.name)
		}
		if !c.off {
			continue
		}
		// Disabled while held on it: no longer pressed, though the
		// Clickable, no longer laid out, still is.
		d.at(pointer.Press, in)
		on = false
		d.at(pointer.Move, in)
		if b.DrawnPressed() {
			t.Fatalf("%s: pressed after it was disabled", c.name)
		}
		d.at(pointer.Release, in)
		d.at(pointer.Press, in)
		if b.DrawnPressed() {
			t.Fatalf("%s: pressed while disabled", c.name)
		}
		d.at(pointer.Release, in)
	}
}

// A tab of the job window is drawn pressed while held, the current one
// never.
func TestJobTabsPressed(t *testing.T) {
	th := theme.New("")
	v := &jobView{}
	d := &pressDriver{draw: func(gtx layout.Context) {
		gtx.Constraints = layout.Exact(image.Pt(400, 30))
		v.layoutTabs(gtx, th, 0, 1, 30)
	}}
	d.at(pointer.Move, image.Pt(5, 200))
	// Progress (current) first, then Queue; Errors is hidden.
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	progressW := th.TextWidth(gtx, "Progress") + gtx.Dp(12)
	queue := image.Pt(progressW+5, 15)
	for _, c := range []struct {
		name string
		p    image.Point
		tab  int
		want bool
	}{{"Queue", queue, tabQueue, true}, {"Progress", image.Pt(5, 15), tabProgress, false}} {
		d.at(pointer.Press, c.p)
		if v.tabs[c.tab].DrawnPressed() != c.want {
			t.Fatalf("%s: pressed %v", c.name, v.tabs[c.tab].DrawnPressed())
		}
		d.at(pointer.Move, image.Pt(c.p.X, 200))
		if v.tabs[c.tab].DrawnPressed() {
			t.Fatalf("%s: pressed when dragged off", c.name)
		}
		d.at(pointer.Release, image.Pt(c.p.X, 200))
	}
}

// The menu buttons of the panels stay pressed while their menu is open:
// Add ▾ and Presets ▾ of the rename panel, Filters ▾ of the filter panel
// and the source of the icon panel.
func TestPanelMenuButtonsPressed(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	u := d.u
	b := &u.renamePanel.stepBtns
	openWith := func(name string, btn *widget.Button, open func()) {
		t.Helper()
		open()
		d.frame()
		d.frame()
		if !u.menu.IsOpen() {
			t.Fatalf("%s: no menu", name)
		}
		if !btn.DrawnPressed() {
			t.Errorf("%s: not pressed while its menu is open", name)
		}
		d.key(key.NameEscape, 0)
		d.settleFocus()
		if u.menu.IsOpen() || btn.DrawnPressed() {
			t.Errorf("%s: menu open %v, pressed %v after Esc", name, u.menu.IsOpen(), btn.DrawnPressed())
		}
	}
	for _, c := range []struct {
		name string
		btn  *widget.Button
	}{{"Add", &b.add}, {"Presets", &b.presets}} {
		openWith(c.name, c.btn, func() {
			d.tabTo(&c.btn.Clickable)
			d.key(key.NameSpace, 0)
		})
		for _, o := range []*widget.Button{&b.add, &b.presets} {
			if o != c.btn && o.DrawnPressed() {
				t.Errorf("%s: another button pressed", c.name)
			}
		}
	}
	d.key(key.NameEscape, 0) // closes the rename panel
	d.settleFocus()

	a := d.openAdv()
	openWith("Filters", &a.presets, func() {
		d.tabTo(&a.presets.Clickable)
		d.key(key.NameSpace, 0)
	})
	d.key(key.NameEscape, 0)
	d.settleFocus()

	u.openIconPanel(u.lister().Path)
	d.settleFocus()
	p := &u.iconPanel
	if !p.show {
		t.Fatal("no icon panel")
	}
	openWith("source", &p.sourceBtn, p.sourceBtn.Click)
}
