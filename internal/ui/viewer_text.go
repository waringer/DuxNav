package ui

import (
	"fmt"
	"image"
	"io"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	gwidget "gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Text in the viewer (M10c2): the start of a file that is not a picture,
// up to viewer.textLimit, in a fixed-width font; long lines wrap
// (viewer.wrap) or scroll sideways.

// viewerReadText reads the start of a text file for the viewer (on a
// goroutine); a variable for the tests.
var viewerReadText = func(file viewerFile, limit int, force bool) (app.TextPreview, error) {
	if file.src != nil {
		r, err := vfs.OpenRange(file.src, file.path)
		if err != nil {
			return app.TextPreview{}, err
		}
		return app.ReadText(io.NewSectionReader(r, 0, r.Size()), limit, force)
	}
	f, err := winpath.Open(file.path)
	if err != nil {
		return app.TextPreview{}, err
	}
	defer f.Close()
	return app.ReadText(f, limit, force)
}

// viewerMono is the font of text in the viewer: Consolas, else the bundled
// Go Mono.
const viewerMono font.Typeface = "Consolas, Go Mono"

// viewerText is a text read for the viewer.
type viewerText struct {
	app.TextPreview
	runes int // of the longest line
}

// newViewerText returns p with the length of its longest line.
func newViewerText(p app.TextPreview) *viewerText {
	t := &viewerText{TextPreview: p}
	for _, l := range p.Lines {
		t.runes = max(t.runes, utf8.RuneCountInString(l))
	}
	return t
}

// info is the line below the text: name, encoding, lines, size and
// whether only the start is shown.
func (t *viewerText) info(name string, bytes int64, limit int) string {
	n := len(t.Lines)
	s := fmt.Sprintf("%s  ·  %s  ·  %s  ·  %s", name, t.Encoding, i18n.N(n, "%d line", "%d lines", n), app.FormatSize(bytes))
	if t.Truncated {
		s += "  ·  " + i18n.Tf("first %s shown", kbLabel(limit))
	}
	return s
}

// viewerTextView is the scroll state of the text in the viewer.
type viewerTextView struct {
	list     gwidget.List
	hsb      gwidget.Scrollbar
	scrollX  int // px
	contentW int // width of the longest line without wrapping, px
	viewW    int // width of the lines, px
	firstH   int // height of the first line laid out, for the tests
	tag      bool
}

// reset scrolls back to the top left (a new file).
func (tv *viewerTextView) reset() {
	tv.list.Position = layout.Position{}
	tv.scrollX = 0
}

func (tv *viewerTextView) maxScrollX() int { return max(tv.contentW-tv.viewW, 0) }

func (tv *viewerTextView) setScrollX(x int) { tv.scrollX = min(max(x, 0), tv.maxScrollX()) }

// viewerLabel returns a label of s in the font of the viewer's text.
func (u *Window) viewerLabel(s string) material.LabelStyle {
	if s == "" {
		s = " " // an empty line keeps its height
	}
	l := material.Label(u.th.Theme, u.th.Theme.TextSize, s)
	l.Font = font.Font{Typeface: viewerMono}
	l.Color = u.th.Fg
	return l
}

// layoutViewerText draws the text of the viewer in gtx.Constraints.Max.
func (u *Window) layoutViewerText(gtx layout.Context) {
	t := u.viewer.text
	u.layoutViewerLines(gtx, len(t.Lines), func(i int) string { return t.Lines[i] }, u.settings.Viewer.WrapOf(), t.runes)
}

// layoutViewerLines draws n lines (line returns one) in
// gtx.Constraints.Max: in a list with its scrollbar; without wrapping also
// a horizontal scrollbar for the longest line of runes characters, and
// the wheel with Shift scrolls sideways.
func (u *Window) layoutViewerLines(gtx layout.Context, n int, line func(i int) string, wrap bool, runes int) {
	th, tv := u.th, &u.viewer.tv
	size := gtx.Constraints.Max
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	sb := material.Scrollbar(th.Theme, &tv.hsb)
	bar := gtx.Dp(sb.Width())
	tv.viewW = max(size.X-bar, 1) // the list draws its scrollbar at the right
	tv.contentW = 0
	if !wrap {
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(1<<20, size.Y)}
		m := op.Record(gtx.Ops)
		d := u.viewerLabel("0000000000").Layout(g)
		m.Stop()
		tv.contentW = runes*d.Size.X/10 + bar
	}
	tv.setScrollX(tv.scrollX)
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &tv.tag,
			Kinds:   pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -tv.scrollX, Max: tv.maxScrollX() - tv.scrollX},
		})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok {
			tv.setScrollX(tv.scrollX + int(pe.Scroll.X))
		}
	}
	event.Op(gtx.Ops, &tv.tag)

	hbar := 0
	if tv.maxScrollX() > 0 {
		hbar = bar
	}
	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-hbar, 1)))
	tv.list.Axis = layout.Vertical
	tv.firstH = 0
	material.List(th.Theme, &tv.list).Layout(lg, n, func(gtx layout.Context, i int) layout.Dimensions {
		l := u.viewerLabel(line(i))
		w := gtx.Constraints.Max.X
		var d layout.Dimensions
		if wrap {
			gtx.Constraints.Min.X = 0
			d = l.Layout(gtx)
		} else {
			l.MaxLines = 1
			g := gtx
			g.Constraints = layout.Constraints{Max: image.Pt(max(tv.contentW, w), gtx.Constraints.Max.Y)}
			st := op.Offset(image.Pt(-tv.scrollX, 0)).Push(gtx.Ops)
			d = l.Layout(g)
			st.Pop()
		}
		if tv.firstH == 0 {
			tv.firstH = d.Size.Y
		}
		return layout.Dimensions{Size: image.Pt(w, d.Size.Y), Baseline: d.Baseline}
	})
	if hbar > 0 {
		st := op.Offset(image.Pt(0, size.Y-hbar)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(tv.viewW, hbar))
		w := float32(tv.contentW)
		sb.Layout(g, layout.Horizontal, float32(tv.scrollX)/w, float32(tv.scrollX+tv.viewW)/w)
		if d := tv.hsb.ScrollDistance(); d != 0 {
			tv.setScrollX(tv.scrollX + int(d*w+0.5*sign(d)))
			gtx.Execute(op.InvalidateCmd{})
		}
		st.Pop()
	}
}

// applyViewerText applies viewer.textLimit: the next frame reads the file
// again with the new limit (its key changes).
func applyViewerText(u *Window) { u.invalidate() }

// sign is -1 for negative f, else 1.
func sign(f float32) float32 {
	if f < 0 {
		return -1
	}
	return 1
}
