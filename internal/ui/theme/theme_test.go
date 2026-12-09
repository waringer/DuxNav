package theme

import (
	"testing"

	"gioui.org/unit"
)

// TestSetTextSize: the heights grow with the text and are those of before
// at the default size; the material widgets get the size too.
func TestSetTextSize(t *testing.T) {
	th := New("")
	if th.TextSize != 13 || th.RowHeight != 22 || th.BarHeight != 28 || th.Theme.TextSize != 13 {
		t.Fatalf("new: %v %v %v %v", th.TextSize, th.RowHeight, th.BarHeight, th.Theme.TextSize)
	}
	for _, c := range []struct {
		sp       unit.Sp
		row, bar unit.Dp
	}{{20, 34, 43}, {10, 17, 22}, {13, 22, 28}} {
		th.SetTextSize(c.sp)
		if th.TextSize != c.sp || th.RowHeight != c.row || th.BarHeight != c.bar || th.Theme.TextSize != c.sp {
			t.Errorf("%v: %v %v %v %v", c.sp, th.TextSize, th.RowHeight, th.BarHeight, th.Theme.TextSize)
		}
	}
	if th.Pad != 6 || th.IconSize != 16 || th.UIIcon != 16 {
		t.Errorf("fixed sizes changed: %v %v %v", th.Pad, th.IconSize, th.UIIcon)
	}
}

// TestHeights: rows and bars follow the text size, and the line of the
// font where it is taller than that leaves room for (Amiri Quran: 31.8 at
// 13); usual lines (Segoe UI: 17.3 at 13, 31.9 at 24) change nothing.
func TestHeights(t *testing.T) {
	for _, c := range []struct {
		sp       unit.Sp
		line     float32
		row, bar unit.Dp
	}{
		{13, 17.3, 22, 28}, {13, 18, 22, 28}, {24, 31.9, 41, 52},
		{13, 18.2, 23, 29}, {13, 31.8, 36, 42}, {24, 58.8, 63, 74},
	} {
		if row, bar := heights(c.sp, c.line); row != c.row || bar != c.bar {
			t.Errorf("%v sp, line %v: row %v, bar %v; want %v %v", c.sp, c.line, row, bar, c.row, c.bar)
		}
	}
	// The line is measured with the font of the theme.
	th := New("")
	if l := th.LineHeight(); l < 13 || l > 18 {
		t.Errorf("line of Go at 13: %v", l)
	}
	th.SetTextSize(26)
	if l := th.LineHeight(); l < 26 || l > 36 {
		t.Errorf("line of Go at 26: %v", l)
	}
}

// TestSetFaceHeights: a font with a tall line gives taller rows, and back.
// It needs Amiri Quran (installed with Windows 11).
func TestSetFaceHeights(t *testing.T) {
	th := New("")
	th.SetFace("Amiri Quran")
	if th.LineHeight() < 25 {
		t.Skip("Amiri Quran is not installed")
	}
	if th.RowHeight <= 22 || th.BarHeight <= 28 {
		t.Fatalf("Amiri Quran: row %v, bar %v", th.RowHeight, th.BarHeight)
	}
	th.SetFace("")
	if th.RowHeight != 22 || th.BarHeight != 28 {
		t.Fatalf("back: row %v, bar %v", th.RowHeight, th.BarHeight)
	}
}

// TestSetFace: the font goes to the material widgets, with the Go fonts as
// the fallback; none is the Go fonts.
func TestSetFace(t *testing.T) {
	if th := New("Segoe UI"); th.Theme.Face != "Segoe UI, Go" {
		t.Fatalf("new: %q", th.Theme.Face)
	}
	th := New("")
	if th.Theme.Face != "Go" {
		t.Fatalf("new without face: %q", th.Theme.Face)
	}
	th.SetFace("Consolas")
	if th.Theme.Face != "Consolas, Go" {
		t.Errorf("Consolas: %q", th.Theme.Face)
	}
	th.SetFace("")
	if th.Theme.Face != "Go" {
		t.Errorf("none: %q", th.Theme.Face)
	}
}
