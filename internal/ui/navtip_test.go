package ui

import (
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// The navigation buttons left of the path show tooltips after the delay;
// disabled buttons show none.
func TestNavBarTooltips(t *testing.T) {
	d := newFileDriver(t, "a")
	d.settle()
	bh := float32(d.u.th.BarHeight)
	nav := &d.u.pane(0).pv.nav
	rest := func(a widget.NavAction) string {
		o := d.u.paneOrigin[0]
		p := f32.Pt(float32(o.X)+(float32(a)+0.5)*bh, float32(o.Y)+markerHeight+bh/2)
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
		d.frame()
		d.frame()
		if got := nav.TipShown(); got != "" {
			t.Fatalf("tip %q shown at once", got)
		}
		d.skew += 600 * time.Millisecond // past the delay
		d.frame()
		return nav.TipShown()
	}
	if got := rest(widget.NavUp); got != "Up to the parent folder" {
		t.Fatalf("Up: tip %q", got)
	}
	if got := rest(widget.NavFavorite); !strings.Contains(got, "add this folder") {
		t.Fatalf("Favorite: tip %q", got)
	}
	if got := rest(widget.NavBack); got != "" {
		t.Fatalf("Back without history: tip %q", got)
	}
}
