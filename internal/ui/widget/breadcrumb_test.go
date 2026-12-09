package widget

import (
	"image"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

func TestSegments(t *testing.T) {
	type seg = segment
	cases := []struct {
		path string
		want []seg
	}{
		{"", []seg{{RootLabel, ""}}},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases,
			struct {
				path string
				want []seg
			}{`C:\`, []seg{{RootLabel, ""}, {"C:", `C:\`}}},
			struct {
				path string
				want []seg
			}{`C:\Windows\System32`, []seg{{RootLabel, ""}, {"C:", `C:\`}, {"Windows", `C:\Windows`}, {"System32", `C:\Windows\System32`}}},
			struct {
				path string
				want []seg
			}{`\\srv\share\docs`, []seg{{RootLabel, ""}, {`\\srv`, `\\srv`}, {"share", `\\srv\share`}, {"docs", `\\srv\share\docs`}}},
			struct {
				path string
				want []seg
			}{`\\srv`, []seg{{RootLabel, ""}, {`\\srv`, `\\srv`}}},
		)
	} else {
		cases = append(cases, struct {
			path string
			want []seg
		}{"/usr/lib", []seg{{RootLabel, ""}, {"/", "/"}, {"usr", "/usr"}, {"lib", filepath.Join("/usr", "lib")}}})
	}
	for _, c := range cases {
		got := segments(c.path)
		if len(got) != len(c.want) {
			t.Errorf("segments(%q) = %v, want %v", c.path, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("segments(%q)[%d] = %v, want %v", c.path, i, got[i], c.want[i])
			}
		}
	}
}

func TestSuggestionLabel(t *testing.T) {
	for _, c := range [][3]string{
		{`C:\Windows\assembly\NativeImages`, `C:\Windows\assembly\`, "NativeImages"},
		{`C:\`, "", `C:\`},
		{`D:\x`, `C:\`, `D:\x`},
	} {
		if got := suggestionLabel(c[0], c[1]); got != c[2] {
			t.Errorf("suggestionLabel(%q, %q) = %q", c[0], c[1], got)
		}
	}
}

// crumbDriver lays out a Breadcrumb at a given width.
type crumbDriver struct {
	b      Breadcrumb
	th     *theme.Theme
	router input.Router
	ops    op.Ops
}

func (d *crumbDriver) frame(path string, w int) (string, bool) {
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, 40)), Now: time.Now(), Source: d.router.Source()}
	target, ok := d.b.Layout(gtx, d.th, path)
	d.router.Frame(gtx.Ops)
	return target, ok
}

// With segments hidden at the left, ‹ stands before the shown ones and leads
// to the parent of the first shown; with room for all there is none.
func TestBreadcrumbBack(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	const path = `C:\Alpha folder\Bravo folder\Charlie folder\Delta folder`
	d := &crumbDriver{th: theme.New("")}
	d.frame(path, 3000)
	d.frame(path, 3000)
	if !d.b.backRect.Empty() {
		t.Fatalf("‹ with room for all segments: %v", d.b.backRect)
	}

	d.frame(path, 260)
	d.frame(path, 260)
	segs := d.b.Segments()
	if d.b.backRect.Empty() || len(segs) == 0 || len(segs) >= 5 {
		t.Fatalf("narrow: ‹ %v, %d segments shown", d.b.backRect, len(segs))
	}
	if segs[len(segs)-1].Path != path {
		t.Errorf("the last segment is %q, not the current folder", segs[len(segs)-1].Path)
	}
	if segs[0].Rect.Min.X < d.b.backRect.Max.X {
		t.Errorf("first segment %v overlaps ‹ %v", segs[0].Rect, d.b.backRect)
	}
	want := filepath.Dir(segs[0].Path)

	c := d.b.backRect.Min.Add(d.b.backRect.Size().Div(2))
	pos := f32.Pt(float32(c.X), float32(c.Y))
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos})
	d.frame(path, 260)
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos},
	)
	target, ok := d.frame(path, 260)
	if !ok {
		target, ok = d.frame(path, 260)
	}
	if !ok || target != want {
		t.Fatalf("click on ‹: %q %v, want %q", target, ok, want)
	}
}
