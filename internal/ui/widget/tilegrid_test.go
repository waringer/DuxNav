package widget

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestTileGrid: the tiles of a row fill it; what is left is shared, less
// than one px per tile stays free; narrower than one tile gives one.
func TestTileGrid(t *testing.T) {
	for _, c := range []struct{ avail, minW, per, pitch int }{
		{860, 278, 3, 286},
		{860, 214, 4, 215},
		{100, 278, 1, 278},
		{278, 278, 1, 278},
	} {
		per, pitch := tileGrid(c.avail, c.minW)
		if per != c.per || pitch != c.pitch {
			t.Errorf("tileGrid(%d, %d) = %d, %d; want %d, %d", c.avail, c.minW, per, pitch, c.per, c.pitch)
		}
	}
}

// TestTilesFillRow: laid out, the tiles of every icon mode fill the row of
// the list (up to less than one px per tile).
func TestTilesFillRow(t *testing.T) {
	for _, m := range []Mode{ModeIcons, ModeLargeIcons, ModeXLargeIcons, ModeHugeIcons} {
		c := newCLDriver(20, m).c
		avail := c.width - c.barW
		if used := c.tileW * c.tilePer; used > avail || avail-used >= c.tilePer {
			t.Errorf("mode %d: %d tiles of %d in %d px", m, c.tilePer, c.tileW, avail)
		}
	}
}

// TestCutTileName: a name that needs more lines keeps its start in the
// first and "…" with its end in the second; a rest that fits stays whole.
func TestCutTileName(t *testing.T) {
	width := func(s string) int { return 10 * utf8.RuneCountInString(s) }
	if h, tl := cutTileName("abcdefghij_0123.jpg", 80, width); h != "abcdefgh" || tl != "…123.jpg" {
		t.Errorf("long: %q / %q", h, tl)
	}
	if h, tl := cutTileName("abcdefghij_01", 80, width); h != "abcdefgh" || tl != "ij_01" {
		t.Errorf("rest fits: %q / %q", h, tl)
	}
}

// TestTileNameCut: in a tile, a long name shows its end; a short one is
// not cut.
func TestTileNameCut(t *testing.T) {
	d := newCLDriver(1, ModeLargeIcons)
	gtx := d.gtx()
	long := strings.Repeat("(C71) [Sumomo Dou (Sumomo EX)] Gyuuniku Shoujo ", 2) + "_1972034.jpg"
	r := d.c.tileNameCut(gtx, d.th, Cell{Text: long}, 104)
	if !r.cut || !strings.HasPrefix(r.tail, "…") || !strings.HasSuffix(r.tail, "4.jpg") || !strings.HasPrefix(long, r.head) {
		t.Fatalf("long: %+v", r)
	}
	if r := d.c.tileNameCut(gtx, d.th, Cell{Text: "a.jpg"}, 104); r.cut {
		t.Fatalf("short: %+v", r)
	}
	if r := d.c.tileNameCut(gtx, d.th, Cell{Text: "two words"}, 104); r.cut {
		t.Fatalf("two lines: %+v", r)
	}
}
