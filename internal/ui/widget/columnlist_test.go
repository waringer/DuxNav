package widget

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// TestColumnListTextSize: rows follow the row height of the theme, and
// the widths of names measured before are measured again with another
// text size.
func TestColumnListTextSize(t *testing.T) {
	th := theme.New("")
	var ops op.Ops
	c := NewColumnList([]Column{{Title: "Name", Width: 300}})
	rows := Rows{N: 2, Cursor: -1, Content: 1,
		Selected: func(int) bool { return false },
		Cell:     func(i, j int) Cell { return Cell{Text: "a rather long file name.txt"} },
	}
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(400, 300))}
	measure := func() (rowH, item, name int) {
		ops.Reset()
		c.Layout(gtx, th, rows)
		_, r := c.nameHandle(gtx, 0)
		return c.rowH, c.listItemWidth(gtx, th, rows), r
	}
	rowH, item, name := measure()
	if rowH != 22 {
		t.Fatalf("row height %d at 13 sp", rowH)
	}
	th.SetTextSize(20)
	rowH2, item2, name2 := measure()
	if rowH2 != 34 || item2 <= item || name2 <= name {
		t.Fatalf("at 20 sp: row %d, list item %d (was %d), name %d (was %d)", rowH2, item2, item, name2, name)
	}
}

// TestColumnListFace: the widths of names measured before are measured
// again with another font.
func TestColumnListFace(t *testing.T) {
	th := theme.New("")
	var ops op.Ops
	c := NewColumnList([]Column{{Title: "Name", Width: 300}})
	rows := Rows{N: 2, Cursor: -1, Content: 1,
		Selected: func(int) bool { return false },
		Cell:     func(i, j int) Cell { return Cell{Text: "a rather long file name.txt"} },
	}
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(400, 300))}
	measure := func() (item, name int) {
		ops.Reset()
		c.Layout(gtx, th, rows)
		_, r := c.nameHandle(gtx, 0)
		return c.listItemWidth(gtx, th, rows), r
	}
	item, name := measure()
	th.SetFace("Go Mono") // wider than Go
	item2, name2 := measure()
	if item2 <= item || name2 <= name {
		t.Fatalf("Go Mono: list item %d (was %d), name %d (was %d)", item2, item, name2, name)
	}
}

// TestColumnListIndent: Indent moves icon and text of the first column
// right by an icon slot per level; the other columns stay. The rename
// editor follows the text, so its left shows where the text starts.
func TestColumnListIndent(t *testing.T) {
	th := theme.New("")
	var router input.Router
	var ops op.Ops
	editX := func(col int, indent func(int) int, icon bool) int {
		c := NewColumnList([]Column{{Title: "Name", Width: 200}, {Title: "Kind", Width: 100}})
		c.EditCol = col
		c.StartRename(1, "x", 1)
		rows := Rows{N: 3, Cursor: -1,
			Selected: func(int) bool { return false },
			Cell:     func(i, j int) Cell { return Cell{Text: "t"} },
			Indent:   indent,
		}
		if icon {
			rows.Icon = func(i, px int) Icon { return Icon{} }
		}
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(400, 300)), Source: router.Source()}
		c.Layout(gtx, th, rows)
		router.Frame(gtx.Ops)
		return c.editX
	}
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	slot := iconSlot(gtx, th)
	two := func(i int) int { return 2 * i } // row 1: level 2
	for _, tc := range []struct {
		name   string
		col    int
		indent func(int) int
		icon   bool
		want   int
	}{
		{"none", 0, nil, false, 0},
		{"icon", 0, nil, true, slot},
		{"indent", 0, two, false, 2 * slot},
		{"indent and icon", 0, two, true, 3 * slot},
		{"other column", 1, two, true, 200},
	} {
		if got := editX(tc.col, tc.indent, tc.icon); got != tc.want {
			t.Errorf("%s: text at %d, want %d", tc.name, got, tc.want)
		}
	}
}
