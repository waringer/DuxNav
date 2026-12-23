package widget

import (
	"image"
	"image/color"
	"os"
	"slices"
	"strings"
	"testing"

	"gioui.org/font"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// TestMarkBlanks: blanks at the edges of a name or of the parts of a path
// are marked ("#" in want), others and look-alikes are not.
func TestMarkBlanks(t *testing.T) {
	sep := string(os.PathSeparator)
	for in, want := range map[string]string{
		"":                       "",
		"a.txt":                  "a.txt",
		"my file.txt":            "my file.txt",
		"a.txt ":                 "a.txt#",
		"  b":                    "##b",
		" a b ":                  "#a b#",
		"a\u00a0":                "a#",
		"\u3000a":                "#a",
		"\u00a0":                 "#",
		"n":                      "n",
		"n n":                    "n n",
		"␣a·":                    "␣a·",
		"name .txt":              "name .txt",
		" \u0301a":               " \u0301a", // an accent on a blank
		"  \u0301a":              "# \u0301a",
		"dir" + sep + " a":       "dir" + sep + "#a",
		"dir " + sep + "a b ":    "dir#" + sep + "a b#",
		"dir" + sep + "a b":      "dir" + sep + "a b",
		sep + sep + "srv" + sep:  sep + sep + "srv" + sep,
		"日本 ":                    "日本#",
		"name .":                 "name#.",
		"name  ...":              "name##...",
		"name . .":               "name#.#.",
		"name . ":                "name#.#",
		"name .txt.":             "name#.txt.",
		"日本 .txt. ":              "日本#.txt.#",
		"a b.txt.":               "a b.txt.",
		"a .b.txt.":              "a .b.txt.",
		" .":                     "#.",
		"..":                     "..",
		"dir ." + sep + "a .txt": "dir#." + sep + "a .txt",
		"dir .x" + sep + "a.":    "dir .x" + sep + "a.",
	} {
		s, marks := markBlanks(in, true, false)
		rs := []rune(s)
		if marks != nil && len(marks) != len(rs) {
			t.Errorf("%q: %d marks for %d runes", in, len(marks), len(rs))
			continue
		}
		for i := range marks {
			if marks[i] {
				rs[i] = '#'
			}
		}
		if string(rs) != want {
			t.Errorf("%q: %q, want %q", in, string(rs), want)
		}
	}
	if n := testing.AllocsPerRun(10, func() { markBlanks("a plain name.txt", true, true) }); n != 0 {
		t.Errorf("%v allocations for a name without marks", n)
	}
}

// TestExtBlanks: the blanks right before the last dot of a file name are
// marked, with and without those at the edges; a name without an extension
// has none.
func TestExtBlanks(t *testing.T) {
	sep := string(os.PathSeparator)
	for in, want := range map[string][2]string{ // without and with the edges
		"":                        {"", ""},
		"name .txt":               {"name#.txt", "name#.txt"},
		"日本 \u00a0.txt":           {"日本##.txt", "日本##.txt"},
		" a b  .txt ":             {" a b##.txt ", "#a b##.txt#"},
		"a .b .txt":               {"a .b#.txt", "a .b#.txt"},
		"a .b.txt":                {"a .b.txt", "a .b.txt"},
		" .txt":                   {"#.txt", "#.txt"},
		".gitignore":              {".gitignore", ".gitignore"},
		"name .":                  {"name .", "name#."},
		"name ":                   {"name ", "name#"},
		"dir .x" + sep + "a .txt": {"dir .x" + sep + "a#.txt", "dir .x" + sep + "a#.txt"},
		"dir .x" + sep + "a":      {"dir .x" + sep + "a", "dir .x" + sep + "a"},
		"dir " + sep + ".txt":     {"dir " + sep + ".txt", "dir#" + sep + ".txt"},
	} {
		for i, edges := range []bool{false, true} {
			s, marks := markBlanks(in, edges, true)
			rs := []rune(s)
			for j, m := range marks {
				if m {
					rs[j] = '#'
				}
			}
			if string(rs) != want[i] {
				t.Errorf("%q, edges %v: %q, want %q", in, edges, string(rs), want[i])
			}
		}
	}
	if s, marks := markBlanks(" a .txt", false, false); s != " a .txt" || marks != nil {
		t.Errorf("all off: %q %v", s, marks)
	}
}

// TestMarkExtWidth: switching the marks before the extension measures the
// names again.
func TestMarkExtWidth(t *testing.T) {
	d := newCLDriver(1, ModeDetails)
	on := false
	d.rows.Cell = func(i, j int) Cell { return Cell{Text: "a rather long file name  .txt", MarkExt: on} }
	d.rows.Content++
	measure := func() [2]int {
		d.rows.MarkExt = on
		d.c.Columns[0].Width = 900
		d.frame()
		_, name := d.c.nameHandle(d.gtx(), 0)
		return [2]int{name, d.c.listItemWidth(d.gtx(), d.th, d.rows)}
	}
	off := measure()
	on = true
	if marked := measure(); marked[0] < off[0]+6 || marked[1] < off[1]+6 {
		t.Errorf("marked %v, without %v", marked, off)
	}
	on = false
	if again := measure(); again != off {
		t.Errorf("off again: %v, want %v", again, off)
	}
}

// TestBlankRules: in a text no separator starts a part; with one path per
// line a line break does, and is no mark itself.
func TestBlankRules(t *testing.T) {
	sep := string(os.PathSeparator)
	for _, c := range []struct{ in, text, lines string }{
		{" a ", "#a#", "#a#"},
		{"a b", "a b", "a b"},
		{"a " + sep + " b ", "a " + sep + " b#", "a#" + sep + "#b#"},
		{"a \n b\r\n\n ", "a \n b####", "a#\n#b\r\n\n#"},
		{"a\nb", "a\nb", "a\nb"},
		{"a\n", "a#", "a\n"},
	} {
		show := func(marks []bool) string {
			rs := []rune(c.in)
			for i, m := range marks {
				if m {
					rs[i] = '#'
				}
			}
			return string(rs)
		}
		if got := show(textBlanks(c.in)); got != c.text {
			t.Errorf("text %q: %q, want %q", c.in, got, c.text)
		}
		if got := show(lineBlanks(c.in)); got != c.lines {
			t.Errorf("lines %q: %q, want %q", c.in, got, c.lines)
		}
	}
}

// TestCutMarks: the marks go with the lines of a cut name, not to the "…",
// also where that stands for a marked blank.
func TestCutMarks(t *testing.T) {
	_, marks := markBlanks(" abcdef   ", true, false)
	for _, c := range []struct{ head, tail, h, t string }{
		{"nab", "cdefnnn", "#..", "....###"},
		{"nab", "…fnnn", "#..", "..###"},
		{"nabcdef", "…nn", "#......", ".##"},
	} {
		h, tl := cutMarks(marks, c.head, c.tail)
		show := func(ms []bool) string {
			var b strings.Builder
			for _, m := range ms {
				b.WriteByte(map[bool]byte{true: '#', false: '.'}[m])
			}
			return b.String()
		}
		if show(h) != c.h || show(tl) != c.t {
			t.Errorf("%q %q: %s %s, want %s %s", c.head, c.tail, show(h), show(tl), c.h, c.t)
		}
	}
}

// TestMarkBlanksWidth: a marked blank takes room in every measurement, and
// switching the marks measures again.
func TestMarkBlanksWidth(t *testing.T) {
	d := newCLDriver(1, ModeDetails)
	on := false
	d.rows.Cell = func(i, j int) Cell { return Cell{Text: "a rather long file name.txt  ", MarkBlanks: on} }
	d.rows.Content++
	measure := func() [3]int {
		d.rows.MarkBlanks = on
		d.c.Columns[0].Width = 900
		d.frame()
		_, name := d.c.nameHandle(d.gtx(), 0)
		item := d.c.listItemWidth(d.gtx(), d.th, d.rows)
		d.c.fit(d.gtx(), d.th, d.rows, 0)
		return [3]int{name, item, int(d.c.Columns[0].Width)}
	}
	off := measure()
	on = true
	marked := measure()
	for i, what := range []string{"name", "list item", "fitted column"} {
		if marked[i] < off[i]+6 {
			t.Errorf("%s: %d px marked, %d without", what, marked[i], off[i])
		}
	}
	on = false
	if again := measure(); again != off {
		t.Errorf("off again: %v, want %v", again, off)
	}
}

// render draws f on black, 200×60 px.
func render(t *testing.T, f func(gtx layout.Context)) *image.RGBA {
	t.Helper()
	return renderSize(t, image.Pt(200, 60), f)
}

// renderSize is render with a size of its own.
func renderSize(t *testing.T, size image.Point, f func(gtx layout.Context)) *image.RGBA {
	t.Helper()
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	defer win.Release()
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)}
	theme.Fill(gtx, color.NRGBA{A: 255}, size)
	f(gtx)
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

// groups returns the runs of columns with a pixel for which is is true.
func groups(img *image.RGBA, is func(c color.RGBA) bool) (gs [][2]int) {
	in := false
	for x := range img.Rect.Dx() {
		hit := false
		for y := range img.Rect.Dy() {
			hit = hit || is(img.RGBAAt(x, y))
		}
		switch {
		case hit && !in:
			gs = append(gs, [2]int{x, x + 1})
		case hit:
			gs[len(gs)-1][1] = x + 1
		}
		in = hit
	}
	return gs
}

// TestMarkBlanksDrawn: each marked blank is a bracket of its own in Accent
// where it stands, the text stays in its colour, and the runes that keep
// the room are not drawn; in rows, right-aligned, and in tiles, also cut.
func TestMarkBlanksDrawn(t *testing.T) {
	th := theme.New("")
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	c := th.Colors
	c.Accent = blue
	th.SetColors(c)
	isRed := func(c color.RGBA) bool { return c.R > 60 }
	isBlue := func(c color.RGBA) bool { return c.B > 60 }
	cell := func(s string) Cell { return Cell{Text: s, Color: red, MarkBlanks: true} }
	row := func(s string, align text.Alignment) *image.RGBA {
		return render(t, func(gtx layout.Context) { cell(s).draw(gtx, th, align) })
	}

	for _, align := range []text.Alignment{text.Start, text.End} {
		img := row("  HH ", align)
		r, b := groups(img, isRed), groups(img, isBlue)
		if len(b) != 3 || len(r) == 0 || b[1][1] > r[0][0] || b[2][0] < r[len(r)-1][1] {
			t.Errorf("align %v: text at %v, brackets at %v", align, r, b)
		}
	}
	if r := groups(row("\u00a0", text.Start), isRed); len(r) != 0 {
		t.Errorf("a name of blanks only draws text at %v", r)
	}
	// The end of a name too long for its row is cut, brackets and all.
	if b := groups(row(strings.Repeat("H", 60)+" ", text.Start), isBlue); len(b) != 0 {
		t.Errorf("cut name: brackets at %v", b)
	}
	// As without marks, the text is that of a plain label.
	plain := render(t, func(gtx layout.Context) { th.TextFont(gtx, "nHH", text.Start, red, font.Normal, font.Regular) })
	marked := render(t, func(gtx layout.Context) {
		th.TextMarked(gtx, "nHH", []bool{false, false, false}, text.Start, red, font.Normal, font.Regular)
	})
	if string(plain.Pix) != string(marked.Pix) {
		t.Error("text drawn with marks differs from the plain label")
	}

	for s, want := range map[string]int{" HH ": 2, " " + strings.Repeat("H", 60) + "  ": 3} {
		cl := NewColumnList(nil)
		img := render(t, func(gtx layout.Context) {
			cl.layoutTileName(gtx, th, cell(s), image.Rect(10, 0, 190, 2*tileLineH(gtx, th)))
		})
		n := 0
		lineH := tileLineH(layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, th) // each line for itself: they share columns
		for top := 0; top < 2*lineH; top += lineH {
			n += len(groups(crop(img, top, top+lineH), isBlue))
		}
		if n != want {
			t.Errorf("tile %q: %d brackets, want %d", s, n, want)
		}
	}
}

// TestTreeMarksDrawn: a row of the tree draws the brackets of its label
// only with MarkBlanks.
func TestTreeMarksDrawn(t *testing.T) {
	th := theme.New("")
	c := th.Colors
	c.Bg, c.Fg, c.Accent = color.NRGBA{A: 255}, color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	th.SetColors(c)
	for on, want := range map[bool]int{true: 3, false: 0} {
		img := render(t, func(gtx layout.Context) {
			NewTree().Layout(gtx, th, TreeRows{N: 1, Cursor: -1, Row: func(int) TreeRow {
				return TreeRow{Label: "  HH ", MarkBlanks: on}
			}})
		})
		if b := groups(img, func(c color.RGBA) bool { return c.B > 60 && c.R < 60 }); len(b) != want {
			t.Errorf("MarkBlanks %v: brackets at %v, want %d", on, b, want)
		}
	}
}

// blankEditor draws a one-line editor of s at scale, focus as in a rename.
func blankEditor(t *testing.T, s string, scale float32, mark bool, prepare func(*widget.Editor)) *image.RGBA {
	t.Helper()
	th := theme.New("")
	c := th.Colors
	c.Accent = color.NRGBA{B: 255, A: 255}
	th.SetColors(c)
	ed := widget.Editor{SingleLine: true, PaintSelectionWhenUnfocused: true}
	ed.SetText(s)
	img := render(t, func(gtx layout.Context) {
		gtx.Metric = unit.Metric{PxPerDp: scale, PxPerSp: scale}
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		es := material.Editor(th.Theme, &ed, "")
		es.TextSize = th.TextSize
		es.Color = color.NRGBA{R: 255, A: 255}
		es.SelectionColor = color.NRGBA{G: 200, A: 255}
		if prepare != nil {
			m := op.Record(gtx.Ops) // the caret needs a layout
			es.Layout(gtx)
			m.Stop()
			prepare(&ed)
		}
		layoutEditor(gtx, th, es, mark, edgeBlanks)
	})
	if ed.Text() != s {
		t.Errorf("the text became %q", ed.Text())
	}
	return img
}

// TestMarkBlanksEditor: an editor draws a bracket over each blank at the
// edges, apart from each other and from the text, which stays as it was.
func TestMarkBlanksEditor(t *testing.T) {
	isRed := func(c color.RGBA) bool { return c.R > 60 }
	isBlue := func(c color.RGBA) bool { return c.B > 60 }
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		img := blankEditor(t, "  H H  ", scale, true, nil)
		r, b := groups(img, isRed), groups(img, isBlue)
		if len(r) == 0 || len(b) != 4 || b[1][1] > r[0][0] || b[2][0] < r[len(r)-1][1] {
			t.Errorf("scale %v: text at %v, brackets at %v", scale, r, b)
		}
		plain := blankEditor(t, "  H H  ", scale, false, nil)
		if b := groups(plain, isBlue); len(b) != 0 {
			t.Errorf("scale %v: brackets at %v without marks", scale, b)
		}
		if p := groups(plain, isRed); !slices.Equal(p, r) {
			t.Errorf("scale %v: text at %v, without marks %v", scale, r, p)
		}
	}
	if b := groups(blankEditor(t, "\u00a0H\u3000", 1, true, nil), isBlue); len(b) != 2 {
		t.Errorf("no-break and wide blank: brackets at %v", b)
	}
	// Selected, the brackets stay. The selection is greyish: without a
	// source the editor is disabled.
	isPure := func(c color.RGBA) bool { return c.B > 200 && c.G < 60 }
	img := blankEditor(t, " H ", 1, true, func(ed *widget.Editor) { ed.SetCaret(3, 0) })
	if b, sel := groups(img, isPure), groups(img, func(c color.RGBA) bool { return c.G > 60 }); len(b) != 2 || len(sel) == 0 {
		t.Errorf("selected: brackets at %v, selection at %v", b, sel)
	}
	// A long name shows the brackets of the end it is scrolled to.
	long := " " + strings.Repeat("H", 60) + "  "
	if b := groups(blankEditor(t, long, 1, true, nil), isBlue); len(b) != 1 || b[0][0] > 5 {
		t.Errorf("long name at its start: brackets at %v", b)
	}
	end := func(ed *widget.Editor) { ed.SetCaret(63, 63) }
	if b := groups(blankEditor(t, long, 1, true, end), isBlue); len(b) != 2 || b[0][0] < 180 {
		t.Errorf("long name at its end: brackets at %v", b)
	}
}

// bluePixels draws f with a blue accent on black and counts the pixels of
// the accent: brackets, but also frames.
func bluePixels(t *testing.T, size image.Point, f func(gtx layout.Context, th *theme.Theme)) (n int) {
	t.Helper()
	th := theme.New("")
	c := th.Colors
	c.Bg, c.Bar, c.Fg = color.NRGBA{A: 255}, color.NRGBA{A: 255}, color.NRGBA{R: 255, A: 255}
	c.Accent = color.NRGBA{B: 255, A: 255}
	th.SetColors(c)
	img := renderSize(t, size, func(gtx layout.Context) { f(gtx, th) })
	for y := range size.Y {
		for x := range size.X {
			if c := img.RGBAAt(x, y); c.B > 200 && c.R < 60 && c.G < 60 {
				n++
			}
		}
	}
	return n
}

// TestMarkBlanksInputBar: a bar marks the blanks at the edges of its text,
// not at a separator (a regular expression) and not while Off.
func TestMarkBlanksInputBar(t *testing.T) {
	pixels := func(text string, mark, off bool) int {
		b := InputBar{MarkBlanks: mark, Off: off, Stay: true}
		b.Show(text)
		return bluePixels(t, image.Pt(300, 100), func(gtx layout.Context, th *theme.Theme) { b.Layout(gtx, th, "Find:") })
	}
	if n := pixels(" H ", false, false); n != 0 {
		t.Fatalf("%d px without marks", n)
	}
	one, two := pixels("H ", true, false), pixels(" H ", true, false)
	if one == 0 || two != 2*one {
		t.Errorf("one blank: %d px, two: %d", one, two)
	}
	if n := pixels(`H \ H`, true, false); n != 0 {
		t.Errorf("blanks at a separator: %d px", n)
	}
	if n := pixels(" H ", true, true); n != 0 {
		t.Errorf("off: %d px", n)
	}
}

// TestMarkBlanksFilterField: the quick filter marks the blanks at the edges
// of its text, not at a separator or before a dot, with MarkBlanks only.
func TestMarkBlanksFilterField(t *testing.T) {
	pixels := func(text string, mark bool) int {
		f := FilterField{MarkBlanks: mark}
		f.Set(text)
		return bluePixels(t, image.Pt(300, 40), func(gtx layout.Context, th *theme.Theme) { f.Layout(gtx, th, "") })
	}
	off := pixels(" H ", false) // the label has the colour too
	if n := pixels("H", true); n != off {
		t.Errorf("%d px without blanks, %d unmarked", n, off)
	}
	one, two := pixels("H ", true)-off, pixels(" H ", true)-off
	if one <= 0 || two != 2*one {
		t.Errorf("one blank: %d px, two: %d", one, two)
	}
	if n := pixels(`H \ H .`, true) - off; n != 0 {
		t.Errorf("blanks inside: %d px", n)
	}
}

// TestMarkBlanksDialog: the text field of a dialog marks the blanks of each
// line, with MarkBlanks only.
func TestMarkBlanksDialog(t *testing.T) {
	pixels := func(text string, mark, multi bool) int {
		d := Dialog{Title: "New folders", Buttons: []string{"Create"}, MarkBlanks: mark}
		d.Show(0)
		d.SetMultiline(multi)
		d.SetInput(text, 0)
		return bluePixels(t, image.Pt(600, 400), func(gtx layout.Context, th *theme.Theme) { d.Layout(gtx, th) })
	}
	for _, multi := range []bool{false, true} {
		off := pixels("H ", false, multi)
		if n := pixels("H", true, multi); n != off {
			t.Errorf("multi %v: %d px without blanks, %d unmarked", multi, n, off)
		}
		one := pixels("H ", true, multi) - off
		if one <= 0 {
			t.Errorf("multi %v: no bracket", multi)
		}
		if !multi {
			continue
		}
		if n := pixels("H \nHH\nH ", true, multi) - off; n != 2*one {
			t.Errorf("two lines: %d px, want %d", n, 2*one)
		}
	}
}

// TestMarkBlanksRename: the rename editor of a list, in all arrangements,
// and of the tree marks blanks if the name does, as the text is now.
func TestMarkBlanksRename(t *testing.T) {
	isBlue := func(c color.RGBA) bool { return c.B > 200 && c.R < 60 && c.G < 60 }
	th := theme.New("")
	c := th.Colors
	c.Bg, c.Bar, c.Fg = color.NRGBA{A: 255}, color.NRGBA{A: 255}, color.NRGBA{R: 255, A: 255}
	c.Accent = color.NRGBA{B: 255, A: 255}
	th.SetColors(c)
	// The pixels of brackets: those the frame of the editor does not have.
	count := func(f func(gtx layout.Context)) (n int) {
		img := renderSize(t, image.Pt(200, 200), f)
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				if isBlue(img.RGBAAt(x, y)) {
					n++
				}
			}
		}
		return n
	}
	for _, mode := range []Mode{ModeDetails, ModeList, ModeIcons} {
		pixels := func(text string, on bool) int {
			cl := NewColumnList([]Column{{Title: "Name", Width: 180}})
			cl.Mode = mode
			cl.StartRename(0, text, 0)
			return count(func(gtx layout.Context) {
				cl.Layout(gtx, th, Rows{N: 1, Cursor: -1, MarkBlanks: on,
					Selected: func(int) bool { return false },
					Cell:     func(i, j int) Cell { return Cell{Text: "HH", MarkBlanks: on} }})
			})
		}
		off, plain, on := pixels("HH ", false), pixels("HH", true), pixels("HH ", true)
		if off == 0 || plain != off || on <= off {
			t.Errorf("mode %v: %d px unmarked, %d without blanks, %d marked", mode, off, plain, on)
		}
	}
	// The blanks before the extension follow MarkExt alone.
	for _, mode := range []Mode{ModeDetails, ModeList, ModeIcons} {
		pixels := func(text string, edges, ext bool) int {
			cl := NewColumnList([]Column{{Title: "Name", Width: 180}})
			cl.Mode = mode
			cl.StartRename(0, text, 0)
			return count(func(gtx layout.Context) {
				cl.Layout(gtx, th, Rows{N: 1, Cursor: -1, MarkBlanks: edges, MarkExt: ext,
					Selected: func(int) bool { return false },
					Cell:     func(i, j int) Cell { return Cell{Text: "H.t", MarkBlanks: edges, MarkExt: ext} }})
			})
		}
		off := pixels("H .t ", false, false)
		edge, ext, both := pixels("H .t ", true, false)-off, pixels("H .t ", false, true)-off, pixels("H .t ", true, true)-off
		if off == 0 || edge <= 0 || ext <= 0 || both != edge+ext {
			t.Errorf("mode %v: %d px at the edges, %d before the extension, %d both", mode, edge, ext, both)
		}
	}
	pixels := func(on bool) int {
		tr := NewTree()
		tr.StartRename(0, "HH ")
		return count(func(gtx layout.Context) {
			tr.Layout(gtx, th, TreeRows{N: 1, Cursor: -1, Row: func(int) TreeRow { return TreeRow{Label: "HH", MarkBlanks: on} }})
		})
	}
	if off, on := pixels(false), pixels(true); off == 0 || on <= off {
		t.Errorf("tree: %d px unmarked, %d marked", off, on)
	}
}

// crop returns the lines y0 to y1 of img.
func crop(img *image.RGBA, y0, y1 int) *image.RGBA {
	r := image.NewRGBA(image.Rect(0, 0, img.Rect.Dx(), y1-y0))
	copy(r.Pix, img.Pix[y0*img.Stride:min(y1, img.Rect.Dy())*img.Stride])
	return r
}
