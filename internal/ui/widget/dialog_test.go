package widget

import (
	"image"
	"slices"
	"strings"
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

// dialogDriver runs a Dialog frame by frame.
type dialogDriver struct {
	d      Dialog
	th     *theme.Theme
	router input.Router
	ops    op.Ops
	res    DialogResult
	done   bool
}

func (dd *dialogDriver) frame() {
	dd.ops.Reset()
	gtx := layout.Context{Ops: &dd.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(600, 400)), Now: time.Now(), Source: dd.router.Source()}
	if r, ok := dd.d.Update(gtx); ok {
		dd.res, dd.done = r, true
	}
	dd.d.Layout(gtx, dd.th)
	dd.router.Frame(gtx.Ops)
}

// With AllMods, Shift and Ctrl held show the check box as set (Shift+click and
// Ctrl+Enter take the option); releasing them takes it back. Ctrl+Enter reports
// Ctrl. Without AllMods nothing is shown.
func TestDialogAllMods(t *testing.T) {
	dd := &dialogDriver{th: theme.New("")}
	dd.d = Dialog{Title: "T", Buttons: []string{"A", "B"}, Cancel: 1, Option: "For all", AllMods: true}
	dd.d.Show(0)
	dd.frame()
	dd.frame()
	if dd.d.modsDown != 0 {
		t.Fatalf("mods down at the start: %v", dd.d.modsDown)
	}
	dd.router.Queue(key.Event{Name: key.NameShift, State: key.Press, Modifiers: key.ModShift})
	dd.frame()
	if dd.d.modsDown&key.ModShift == 0 {
		t.Fatal("Shift held is not noticed")
	}
	if dd.d.OptionChecked() {
		t.Fatal("holding Shift must not change the check box itself")
	}
	dd.router.Queue(key.Event{Name: key.NameShift, State: key.Release})
	dd.frame()
	if dd.d.modsDown != 0 {
		t.Fatalf("Shift released: %v", dd.d.modsDown)
	}
	dd.router.Queue(key.Event{Name: key.NameReturn, State: key.Press, Modifiers: key.ModCtrl})
	dd.frame()
	if !dd.done || dd.res.Button != 0 || !dd.res.Ctrl {
		t.Fatalf("Ctrl+Enter: done %v, result %+v", dd.done, dd.res)
	}
}

// Alt with the letter of a check box of Options toggles just that one, with
// and without a text field; the result has their state, toggling clears the
// message and leaves Option alone.
func TestDialogOptions(t *testing.T) {
	for _, input := range []bool{false, true} {
		dd := &dialogDriver{th: theme.New("")}
		dd.d = Dialog{Title: "T", Buttons: []string{"A", "B"}, Cancel: 1, Option: "For all", OptionKey: "A",
			Options: []DialogOption{{Label: "View", Key: "V", Checked: true}, {Label: "Columns", Key: "C", Checked: true}, {Label: "Sort", Key: "S"}}}
		dd.d.Input = input
		dd.d.Show(0)
		dd.frame()
		dd.frame()
		alt := func(k key.Name) {
			dd.router.Queue(key.Event{Name: k, State: key.Press, Modifiers: key.ModAlt})
			dd.frame()
		}
		alt("C")
		if got := dd.d.OptionsChecked(); !got[0] || got[1] || got[2] || dd.d.OptionChecked() {
			t.Fatalf("input %v: Alt+C gives %v, option %v", input, got, dd.d.OptionChecked())
		}
		dd.d.SetError("Choose")
		alt("S")
		if got := dd.d.OptionsChecked(); !got[0] || got[1] || !got[2] {
			t.Fatalf("input %v: Alt+S gives %v", input, got)
		}
		if dd.d.Error() != "" {
			t.Fatalf("input %v: the message stays after toggling: %q", input, dd.d.Error())
		}
		alt("A")
		if !dd.d.OptionChecked() || dd.d.OptionsChecked()[1] {
			t.Fatalf("input %v: Alt+A gives option %v, options %v", input, dd.d.OptionChecked(), dd.d.OptionsChecked())
		}
		dd.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
		dd.frame()
		if !dd.done || len(dd.res.Options) != 3 || !dd.res.Options[0] || dd.res.Options[1] || !dd.res.Options[2] || !dd.res.Checked {
			t.Fatalf("input %v: result %+v", input, dd.res)
		}
	}
}

// In a narrow box the buttons of a dialog wrap into right-aligned rows that
// fit (a dialog in a narrow tab, U3d); a button wider than the box gets a
// row of its own.
func TestDialogButtonsWrap(t *testing.T) {
	rows := buttonRows([]int{80, 80, 80, 120, 80}, 200, 8)
	if want := [][]int{{0, 1}, {2}, {3}, {4}}; !slices.EqualFunc(rows, want, slices.Equal) {
		t.Fatalf("rows %v, want %v", rows, want)
	}
	if rows := buttonRows([]int{300, 50}, 200, 8); len(rows) != 2 {
		t.Fatalf("too wide: %v", rows)
	}
	th := theme.New("")
	labels := []string{"Overwrite", "If newer", "If larger", "Skip", "Keep both", "Cancel job"}
	german := []string{"Überschreiben", "Wenn neuer", "Wenn größer", "Überspringen", "Beide behalten", "Job abbrechen"}
	btns := make([]Button, len(labels))
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(200, 1000)}, Now: time.Now()}
	h := gtx.Dp(th.BarHeight)
	for _, labels := range [][]string{labels, german} {
		if dims := layoutButtonRows(gtx, th, labels, btns, 0, nil, true); dims.Size.Y < 3*h || dims.Size.X > 200 {
			t.Fatalf("wrapped: %v, row height %d", dims.Size, h)
		}
	}
	if dims := layoutButtons(gtx, th, labels, btns, 0, nil); dims.Size.Y != h {
		t.Fatalf("bars keep one row: %v", dims.Size)
	}
}

// With OnOptions the check boxes keep their place while Note grows and
// shrinks, and SetError shows without a text field. OptionColumns reads
// downwards; a click toggles what is drawn there.
func TestDialogOptionColumns(t *testing.T) {
	dd := &dialogDriver{th: theme.New("")}
	toggled := 0
	dd.d = Dialog{Title: "T", Buttons: []string{"A", "B"}, Cancel: 1, OptionColumns: 2, Note: "one\ntwo\nthree",
		Options:   []DialogOption{{Label: "a"}, {Label: "b"}, {Label: "c"}},
		OnOptions: func(d *Dialog) { toggled++; d.Note = "" }}
	dd.d.Show(0)
	dd.frame()
	dd.frame()
	top, h := dd.d.top, dd.d.contentH
	// The first check box is found by clicking down the left column.
	click := func(x, y int) {
		p := f32.Pt(float32(x), float32(y))
		dd.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		dd.frame()
	}
	left, right := (600-460)/2+16+10, 300+10
	first := 0
	for y := top; y < 400 && toggled == 0; y += 4 {
		click(left, y)
		first = y
	}
	if got := dd.d.OptionsChecked(); !got[0] || got[1] || got[2] || toggled != 1 {
		t.Fatalf("left column: %v, toggled %d", got, toggled)
	}
	click(right, first)
	if got := dd.d.OptionsChecked(); !got[0] || got[1] || !got[2] {
		t.Fatalf("right column: %v", got)
	}
	if dd.d.top != top || dd.d.contentH != h {
		t.Errorf("the dialog moved: top %d, was %d; height %d, was %d", dd.d.top, top, dd.d.contentH, h)
	}
	dd.d.Note = strings.Repeat("line\n", 6)
	dd.frame()
	if dd.d.top != top || dd.d.contentH <= h {
		t.Errorf("a longer note: top %d, was %d; height %d, was %d", dd.d.top, top, dd.d.contentH, h)
	}
	dd.d.SetOptions(true)
	dd.d.Note = strings.Repeat("line\n", 100)
	dd.frame()
	if bottom := dd.d.top + dd.d.contentH + dd.d.footH + 2*16; dd.d.top < 0 || bottom > 400 {
		t.Errorf("a long note pushes the buttons out: top %d, content %d", dd.d.top, dd.d.contentH)
	}
	press := func(k key.Name) int {
		dd.router.Queue(key.Event{Name: k, State: key.Press})
		dd.frame()
		dd.frame()
		return dd.d.scroll.Position.Offset
	}
	if a, b, c, e := press(key.NameDownArrow), press(key.NamePageDown), press(key.NamePageUp), press(key.NameUpArrow); a <= 0 || b <= a || c != a || e != 0 {
		t.Errorf("scrolled to %d, %d, %d, %d", a, b, c, e)
	}
	foot := dd.d.footH
	dd.d.SetError("Choose")
	dd.frame()
	if bottom := dd.d.top + dd.d.contentH + dd.d.footH + 2*16; dd.d.footH <= foot || bottom > 400 {
		t.Errorf("the message: foot %d, was %d; bottom %d", dd.d.footH, foot, bottom)
	}
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	if a, b := dd.d.optionColumns(gtx, dd.th, 400), dd.d.optionColumns(gtx, dd.th, 60); a != 2 || b != 1 {
		t.Errorf("columns %d, in a narrow box %d", a, b)
	}
}
