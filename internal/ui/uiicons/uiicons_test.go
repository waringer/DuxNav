package uiicons

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// Every ID of the built-in theme renders at the usual sizes with visible
// and transparent pixels.
func TestDefault(t *testing.T) {
	s := Default()
	if len(s.IDs()) == 0 {
		t.Fatal("no icons")
	}
	for _, id := range All {
		if _, ok := s.files[id]; !ok {
			t.Errorf("%s: not in theme.json", id)
		}
	}
	for _, id := range s.IDs() {
		for _, px := range []int{16, 20, 24, 32} {
			m, err := s.mask(maskKey{id, px})
			if err != nil {
				t.Errorf("%s %d: %v", id, px, err)
				continue
			}
			if m.Rect.Size() != image.Pt(px, px) {
				t.Errorf("%s %d: size %v", id, px, m.Rect.Size())
			}
			covered, clear := 0, 0
			for _, a := range m.Pix {
				switch {
				case a > 128:
					covered++
				case a == 0:
					clear++
				}
			}
			if covered == 0 || clear == 0 {
				t.Errorf("%s %d: %d covered, %d clear of %d", id, px, covered, clear, px*px)
			}
		}
	}
}

func TestTintAndCache(t *testing.T) {
	s := Default()
	red := color.NRGBA{R: 0xff, A: 0xff}
	op, ok := s.Icon(NavBack, 16, red)
	if !ok || op.Size() != image.Pt(16, 16) {
		t.Fatalf("icon %v %v", ok, op.Size())
	}
	op2, _ := s.Icon(NavBack, 16, red)
	if op2 != op {
		t.Error("second call rendered again")
	}
	if len(s.masks) != 1 || len(s.tints) != 1 {
		t.Errorf("%d masks, %d tints", len(s.masks), len(s.tints))
	}
	// Another color reuses the mask.
	s.Icon(NavBack, 16, color.NRGBA{G: 0xff, A: 0xff})
	if len(s.masks) != 1 || len(s.tints) != 2 {
		t.Errorf("%d masks, %d tints", len(s.masks), len(s.tints))
	}
	// Fully covered pixels have exactly the color.
	img := tint(s.masks[maskKey{NavBack, 16}], color.NRGBA{R: 10, G: 20, B: 30, A: 0xff})
	found := false
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] == 0xff {
			found = true
			if img.Pix[i] != 10 || img.Pix[i+1] != 20 || img.Pix[i+2] != 30 {
				t.Fatalf("pixel %v", img.Pix[i:i+4])
			}
		}
	}
	if !found {
		t.Error("no fully covered pixel")
	}
}

func TestUnknownAndBroken(t *testing.T) {
	fsys := fstest.MapFS{
		"t/theme.json": {Data: []byte(`{"version": 1, "icons": {"ok": "a.svg", "bad": "b.svg", "gone": "c.svg",}}`)},
		"t/a.svg":      {Data: []byte(`<svg viewBox="0 0 24 24"><path d="M2 2h20v20H2z" fill="currentColor"/></svg>`)},
		"t/b.svg":      {Data: []byte(`not svg`)},
	}
	s, err := Load(fsys, "t/theme.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Icon("ok", 16, color.NRGBA{A: 0xff}); !ok {
		t.Error("ok icon missing")
	}
	for _, id := range []string{"bad", "gone", "unknown"} {
		if _, ok := s.Icon(id, 16, color.NRGBA{A: 0xff}); ok {
			t.Errorf("%s: icon", id)
		}
	}
	if _, err := Load(fsys, "t/none.json"); err == nil {
		t.Error("missing theme loaded")
	}
}

// square is an SVG that fills its box.
const square = `<svg viewBox="0 0 24 24"><path d="M2 2h20v20H2z" fill="currentColor"/></svg>`

// TestOverrides: the icons of an own theme replace the built-in ones: a
// Tabler name or an SVG; one that cannot be drawn and IDs it does not name
// keep the built-in icon, Named stays as it is.
func TestOverrides(t *testing.T) {
	s := Default()
	o := NewOverrides(map[string]string{NavFavorite: "heart", NavBack: "star"},
		map[string][]byte{NavBack: []byte(square), TabClose: []byte("not svg")})
	if got := o.IDs(); !slices.Equal(got, []string{NavBack, NavFavorite, TabClose}) {
		t.Fatalf("IDs %v", got)
	}
	if err := o.Check(NavBack, "back.svg"); err != nil {
		t.Errorf("Check square: %v", err)
	}
	if err := o.Check(TabClose, "x.svg"); err == nil || !strings.Contains(err.Error(), "x.svg") {
		t.Errorf("Check broken: %v", err)
	}
	w := s.With(o)
	if w.Overrides() != o || s.Overrides() != nil {
		t.Fatal("Overrides")
	}
	mask := func(set *Set, id string) []uint8 {
		t.Helper()
		m, err := set.mask(maskKey{id, 16})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		return m.Pix
	}
	heart, err := render(files, "tabler/heart.svg", 16)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(mask(w, NavFavorite), heart.Pix) || slices.Equal(mask(w, NavFavorite), mask(s, NavFavorite)) {
		t.Error("nav.favorite is not the heart")
	}
	sq, _ := renderData([]byte(square), "", 16)
	if !slices.Equal(mask(w, NavBack), sq.Pix) {
		t.Error("nav.back is not the SVG (it takes it over the Tabler name)")
	}
	if !slices.Equal(mask(w, TabClose), mask(s, TabClose)) {
		t.Error("a broken override does not fall back to the built-in icon")
	}
	if !slices.Equal(mask(w, NavUp), mask(s, NavUp)) {
		t.Error("nav.up changed")
	}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if _, ok := w.Named("star", 16, white); !ok {
		t.Error("Named")
	}
	if NewOverrides(nil, nil) != nil || s.With(nil).Overrides() != nil {
		t.Error("empty overrides")
	}
	if n, ok := BuiltinName(NavFavorite); !ok || n != "star" {
		t.Errorf("BuiltinName %q %v", n, ok)
	}
}

func BenchmarkRender(b *testing.B) {
	s := Default()
	for _, px := range []int{16, 20, 24} {
		b.Run(fmt.Sprint(px), func(b *testing.B) {
			for b.Loop() {
				if _, err := render(s.fsys, s.files[NavRefresh], px); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Every favorite icon renders through Named; bad names do not, and theme
// lookups cannot reach Named icons.
func TestNamed(t *testing.T) {
	s := Default()
	seen := map[string]bool{}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	for _, name := range FavoriteIcons {
		if seen[name] {
			t.Errorf("%s: twice", name)
		}
		seen[name] = true
		if op, ok := s.Named(name, 24, white); !ok || op.Size() != image.Pt(24, 24) {
			t.Errorf("%s: %v %v", name, ok, op.Size())
		}
		if !HasNamed(name) {
			t.Errorf("HasNamed(%q) is false", name)
		}
	}
	if len(FavoriteIcons) != 64 {
		t.Errorf("%d favorite icons, want 64 (8×8 grid)", len(FavoriteIcons))
	}
	for _, name := range []string{"", "no-such-icon", "../theme", "tabler/star", "star.svg", `a\b`} {
		if _, ok := s.Named(name, 24, white); ok {
			t.Errorf("Named(%q) succeeded", name)
		}
		if HasNamed(name) {
			t.Errorf("HasNamed(%q) is true", name)
		}
	}
	if _, ok := s.Icon("tabler:star", 24, white); ok {
		t.Error(`Icon("tabler:star") succeeded`)
	}
}

// TestNamedIcons: the list of built-in icons names icons Named draws.
func TestNamedIcons(t *testing.T) {
	names := NamedIcons()
	if len(names) < 50 {
		t.Fatalf("%d icons", len(names))
	}
	for _, n := range names {
		if !HasNamed(n) {
			t.Errorf("%q is no icon", n)
		}
	}
}
