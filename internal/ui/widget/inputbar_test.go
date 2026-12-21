package widget

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// Esc and losing the focus both close the bar; Left tells them apart, and
// Show forgets an Esc nobody asked for.
func TestInputBarLeft(t *testing.T) {
	var (
		b      InputBar
		router input.Router
		ops    op.Ops
	)
	th := theme.New("")
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(400, 60)), Source: router.Source()}
		if b.Open {
			b.Layout(gtx, th, "Label:")
		}
		router.Frame(gtx.Ops)
	}
	show := func() {
		b.Show("text")
		for range 3 {
			frame()
		}
		if !b.Open || !b.focused {
			t.Fatalf("shown: open %v, focused %v", b.Open, b.focused)
		}
	}
	esc := func() {
		router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
		frame()
	}

	show()
	esc()
	if got := b.Left(); b.Open || got != LeaveEscape {
		t.Fatalf("Esc: open %v, left %v", b.Open, got)
	}
	show()
	router.Source().Execute(key.FocusCmd{})
	frame()
	frame()
	if got := b.Left(); b.Open || got != LeaveNone {
		t.Fatalf("focus lost: open %v, left %v", b.Open, got)
	}
	show()
	esc()
	show()
	if got := b.Left(); got != LeaveNone {
		t.Fatalf("shown again: left %v", got)
	}
}
