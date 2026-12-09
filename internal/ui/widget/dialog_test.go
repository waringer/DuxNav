package widget

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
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
	btns := make([]Button, len(labels))
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(200, 1000)}, Now: time.Now()}
	h := gtx.Dp(th.BarHeight)
	if dims := layoutButtonRows(gtx, th, labels, btns, 0, nil, true); dims.Size.Y < 3*h || dims.Size.X > 200 {
		t.Fatalf("wrapped: %v, row height %d", dims.Size, h)
	}
	if dims := layoutButtons(gtx, th, labels, btns, 0, nil); dims.Size.Y != h {
		t.Fatalf("bars keep one row: %v", dims.Size)
	}
}
