package widget

import "testing"

// TestAnchorHolds: AnchorItem puts the line of an item at a place in the
// list and keeps it there while the heights of the rows of tiles arrive;
// the wheel lets it go.
func TestAnchorHolds(t *testing.T) {
	h := 0 // the pictures: unknown (as high as the icon) until set
	d := newCLDriver(90, ModeLargeIcons)
	d.rows.IconHeight = func(i, px int) int {
		if h == 0 {
			return px
		}
		return h
	}
	d.rows.IconHeightVer = 1
	d.frame()
	c := d.c
	const item, top = 70, 40
	c.AnchorItem(item, top)
	d.frame()
	if got, ok := c.ItemTop(item); !ok || got != top {
		t.Fatalf("anchored: line of item %d at %d (ok %v), want %d", item, got, ok, top)
	}
	h = c.tileRows.key.px / 3 // the heights arrive: the rows above shrink
	d.rows.IconHeightVer++
	d.frame()
	d.frame()
	if got, _ := c.ItemTop(item); got != top || !c.Anchored() {
		t.Fatalf("after the heights: line at %d (anchored %v), want %d", got, c.Anchored(), top)
	}

	c.scrollLines(30) // the wheel
	d.frame()
	if c.Anchored() {
		t.Fatal("still anchored after the wheel")
	}
	if got, _ := c.ItemTop(item); got != top-30 {
		t.Fatalf("after the wheel: line at %d, want %d", got, top-30)
	}
}

// TestAnchorDetails: in Details the line goes to the place asked for, also
// above the list (the cursor scrolled out of view); EnsureVisible lets go.
func TestAnchorDetails(t *testing.T) {
	d := newCLDriver(200, ModeDetails)
	c := d.c
	for _, top := range []int{50, -35} {
		c.AnchorItem(100, top)
		d.frame()
		if got, _ := c.ItemTop(100); got != top {
			t.Fatalf("top %d: line at %d", top, got)
		}
	}
	c.EnsureVisible(150)
	d.frame()
	if c.Anchored() {
		t.Fatal("still anchored after EnsureVisible")
	}
}
