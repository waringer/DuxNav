package widget

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// formDriver lays out a radio group of three options above a checkbox.
type formDriver struct {
	g       RadioGroup
	c       Checkbox
	off     bool
	th      *theme.Theme
	router  input.Router
	ops     op.Ops
	focus   any // tag to focus in the next frame
	changed bool
	toggled bool
}

const formGroupH = 3 * 22 // three rows of th.RowHeight at 1 px per dp

func (d *formDriver) frame() {
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(300, 200)), Source: d.router.Source()}
	d.changed = d.g.Update(gtx, 3, d.off)
	d.toggled = d.c.Update(gtx, d.off)
	if d.focus != nil {
		gtx.Execute(key.FocusCmd{Tag: d.focus})
		d.focus = nil
	}
	d.g.Layout(gtx, d.th, []string{"One", "Two", "Three"}, d.off)
	st := op.Offset(image.Pt(0, formGroupH)).Push(gtx.Ops)
	d.c.Layout(gtx, d.th, "Switch", d.off)
	st.Pop()
	d.router.Frame(gtx.Ops)
}

func (d *formDriver) press(name key.Name) {
	d.router.Queue(key.Event{Name: name, State: key.Press}, key.Event{Name: name, State: key.Release})
	d.frame()
}

func (d *formDriver) click(x, y int) {
	at := f32.Pt(float32(x), float32(y))
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	d.frame()
}

// ↑ ↓ Home End choose an option of the focused group and report it; a
// click on its mark or label chooses one, a click right of the label does
// not; without the focus keys do nothing.
func TestRadioGroup(t *testing.T) {
	d := &formDriver{th: theme.New("")}
	d.frame()
	d.press(key.NameDownArrow)
	if d.g.Value != 0 || d.changed {
		t.Fatalf("without focus: value %d, changed %v", d.g.Value, d.changed)
	}
	d.focus = d.g.Tag()
	d.frame()
	d.frame()
	if !d.g.Focused() {
		t.Fatal("group not focused")
	}
	for _, s := range []struct {
		k    key.Name
		want int
		ch   bool
	}{{key.NameDownArrow, 1, true}, {key.NameDownArrow, 2, true}, {key.NameDownArrow, 2, false}, {key.NameHome, 0, true}, {key.NameUpArrow, 0, false}, {key.NameEnd, 2, true}} {
		d.press(s.k)
		if d.g.Value != s.want || d.changed != s.ch {
			t.Fatalf("%s: value %d changed %v, want %d %v", s.k, d.g.Value, d.changed, s.want, s.ch)
		}
	}
	for _, x := range []int{d.g.rows[1].Max.X + 1, 250} { // the second row, right of its label
		d.click(x, 22+11)
		if d.g.Value != 2 || d.changed {
			t.Fatalf("click at %d, right of the label: value %d changed %v", x, d.g.Value, d.changed)
		}
	}
	d.click(d.g.rows[1].Max.X-8, 22+11) // the end of its label
	if d.g.Value != 1 || !d.changed {
		t.Fatalf("click on the label: value %d changed %v", d.g.Value, d.changed)
	}
	d.click(10, 11) // the mark of the first
	if d.g.Value != 0 || !d.changed {
		t.Fatalf("click on the mark: value %d changed %v", d.g.Value, d.changed)
	}
	d.press(key.NameDownArrow)
	// Disabled: nothing changes, a click still takes the focus.
	d.off = true
	d.focus = d.c.Tag()
	d.frame()
	d.frame()
	d.click(40, 11)
	if d.g.Value != 1 || d.changed || !d.g.Focused() {
		t.Fatalf("disabled: value %d changed %v focused %v", d.g.Value, d.changed, d.g.Focused())
	}
	d.press(key.NameDownArrow)
	if d.g.Value != 1 || d.changed {
		t.Fatalf("disabled key: value %d", d.g.Value)
	}
}

// Space and a click switch the checkbox; disabled they do not.
func TestCheckbox(t *testing.T) {
	d := &formDriver{th: theme.New("")}
	d.frame()
	d.click(10, formGroupH+11)
	if !d.c.Checked || !d.toggled || !d.c.Focused() {
		t.Fatalf("click: checked %v toggled %v focused %v", d.c.Checked, d.toggled, d.c.Focused())
	}
	d.press(key.NameSpace)
	if d.c.Checked || !d.toggled {
		t.Fatalf("space: checked %v toggled %v", d.c.Checked, d.toggled)
	}
	d.click(250, formGroupH+11) // right of the label: not the box
	if d.c.Checked || d.toggled {
		t.Fatal("a click right of the label switched it")
	}
	d.off = true
	d.press(key.NameSpace)
	d.click(10, formGroupH+11)
	if d.c.Checked || d.toggled {
		t.Fatal("disabled box switched")
	}
}

// listDriver lays out a check list of names whose changes it applies.
type listDriver struct {
	l       CheckList
	names   []string
	shown   []bool
	off     bool
	th      *theme.Theme
	router  input.Router
	ops     op.Ops
	focus   any
	changes []CheckListChange
}

func (d *listDriver) frame() {
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(300, 200)), Source: d.router.Source()}
	d.changes = d.l.Update(gtx, len(d.names), d.off)
	for _, c := range d.changes {
		if c.Move {
			d.names[c.Index], d.names[c.To] = d.names[c.To], d.names[c.Index]
			d.shown[c.Index], d.shown[c.To] = d.shown[c.To], d.shown[c.Index]
		} else {
			d.shown[c.Index] = !d.shown[c.Index]
		}
	}
	if d.focus != nil {
		gtx.Execute(key.FocusCmd{Tag: d.focus})
		d.focus = nil
	}
	d.l.Layout(gtx, d.th, d.names, nil, d.shown, d.off)
	d.router.Frame(gtx.Ops)
}

func (d *listDriver) press(name key.Name, mods key.Modifiers) {
	d.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press}, key.Event{Name: name, Modifiers: mods, State: key.Release})
	d.frame()
}

func (d *listDriver) click(x, y int) {
	at := f32.Pt(float32(x), float32(y))
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	d.frame()
}

func (d *listDriver) state() string {
	s := ""
	for i, n := range d.names {
		if d.shown[i] {
			s += n
		} else {
			s += "-" + n
		}
		s += " "
	}
	return s
}

// ↑ ↓ move the current row, Space and a click on the box switch it, Alt+↑
// ↓ move it but not past the ends; without the focus or disabled nothing
// changes.
func TestCheckList(t *testing.T) {
	d := &listDriver{th: theme.New(""), names: []string{"A", "B", "C"}, shown: []bool{true, true, true}}
	d.frame()
	d.press(key.NameSpace, 0)
	if d.state() != "A B C " {
		t.Fatalf("without focus: %s", d.state())
	}
	d.focus = d.l.Tag()
	d.frame()
	d.frame()
	steps := []struct {
		k    key.Name
		mods key.Modifiers
		want string
		cur  int
	}{
		{key.NameSpace, 0, "-A B C ", 0},
		{key.NameDownArrow, 0, "-A B C ", 1},
		{key.NameDownArrow, key.ModAlt, "-A C B ", 2},
		{key.NameDownArrow, key.ModAlt, "-A C B ", 2}, // the end
		{key.NameHome, 0, "-A C B ", 0},
		{key.NameUpArrow, key.ModAlt, "-A C B ", 0}, // the start
		{key.NameDownArrow, key.ModAlt, "C -A B ", 1},
		{key.NameEnd, 0, "C -A B ", 2},
		{key.NameUpArrow, 0, "C -A B ", 1},
	}
	for _, s := range steps {
		d.press(s.k, s.mods)
		if d.state() != s.want || d.l.Cursor != s.cur {
			t.Fatalf("%v %s: %s cursor %d, want %s %d", s.mods, s.k, d.state(), d.l.Cursor, s.want, s.cur)
		}
	}
	d.click(150, 1+2*28+14) // the label of the third row: chosen, not switched
	if d.state() != "C -A B " || d.l.Cursor != 2 {
		t.Fatalf("click on the label: %s cursor %d", d.state(), d.l.Cursor)
	}
	d.click(10, 1+14) // the box of the first row
	if d.state() != "-C -A B " || d.l.Cursor != 0 {
		t.Fatalf("click on the box: %s cursor %d", d.state(), d.l.Cursor)
	}
	if c, ok := d.l.Move(3, -1); ok {
		t.Fatalf("move up from the start: %+v", c)
	}
	if c, ok := d.l.Move(3, 1); !ok || c != (CheckListChange{Index: 0, To: 1, Move: true}) || d.l.Cursor != 1 {
		t.Fatalf("move down: %+v %v", c, ok)
	}
	// Disabled: the current row moves, nothing changes.
	d.off = true
	d.press(key.NameSpace, 0)
	d.press(key.NameDownArrow, key.ModAlt)
	d.click(10, 1+14)
	d.press(key.NameDownArrow, 0)
	if d.state() != "-C -A B " || d.l.Cursor != 1 {
		t.Fatalf("disabled: %s cursor %d", d.state(), d.l.Cursor)
	}
}

// A horizontal group puts the options side by side in one row: ← → choose
// as ↑ ↓ do, a click on the right of the row chooses the last option.
func TestRadioGroupHorizontal(t *testing.T) {
	d := &formDriver{th: theme.New("")}
	d.g.Horizontal = true
	d.focus = d.g.Tag()
	d.frame()
	d.frame()
	for _, s := range []struct {
		k    key.Name
		want int
	}{{key.NameRightArrow, 1}, {key.NameRightArrow, 2}, {key.NameLeftArrow, 1}, {key.NameUpArrow, 0}} {
		d.press(s.k)
		if d.g.Value != s.want {
			t.Fatalf("%s: value %d, want %d", s.k, d.g.Value, s.want)
		}
	}
	r := d.g.rows[2]
	if r.Min.Y != 0 || r.Min.X <= d.g.rows[1].Min.X {
		t.Fatalf("not side by side: %v", d.g.rows)
	}
	d.click(r.Min.X+5, 11)
	if d.g.Value != 2 || !d.changed {
		t.Fatalf("click: value %d changed %v", d.g.Value, d.changed)
	}
}
