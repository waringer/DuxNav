//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIcons(t *testing.T) {
	done, err := IconThread()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	dir := t.TempDir()
	txt := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(txt, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	lnk := filepath.Join(dir, "a.lnk")
	if err := CreateLink(t.Context(), lnk, txt); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name      string
		path      string
		dir, real bool
		overlay   bool
	}{
		{"type of .txt", "x.txt", false, false, false},
		{"folder type", "x", true, false, false},
		{"real folder", dir, true, true, false},
		{"shortcut", lnk, false, true, true},
		{"This PC", "::{20D04FE0-3AEA-1069-A2D8-08002B30309D}", true, true, false},
	} {
		id, err := IconIndex(c.path, c.dir, c.real)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		// The overlay comes with a call of its own, on the same icon.
		if id.Overlay() != 0 {
			t.Errorf("%s: overlay in %#x", c.name, uint32(id))
		}
		if c.real {
			o, err := IconOverlay(c.path)
			if err != nil || o.Index() != id.Index() || (o.Overlay() != 0) != c.overlay {
				t.Errorf("%s: overlay %#x of icon %#x, %v", c.name, uint32(o), uint32(id), err)
			}
			id = o
		}
		for _, px := range []int{16, 32, 96} { // 96: the jumbo list of the icon views
			img, err := IconImage(id, px)
			if err != nil {
				t.Errorf("%s %d: %v", c.name, px, err)
				continue
			}
			if s := img.Bounds().Size(); s.X < px || s.Y != s.X {
				t.Errorf("%s %d: size %v", c.name, px, s)
			}
			visible := 0
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 0 {
					visible++
				}
			}
			if visible == 0 || visible == len(img.Pix)/4 {
				t.Errorf("%s %d: %d of %d pixels visible", c.name, px, visible, len(img.Pix)/4)
			}
		}
	}
	// Folder and text file have different icons.
	a, _ := IconIndex("x.txt", false, false)
	b, _ := IconIndex("x", true, false)
	if a == b {
		t.Errorf("same icon for file and folder: %#x", uint32(a))
	}
}
