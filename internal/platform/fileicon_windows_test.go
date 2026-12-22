//go:build windows

package platform

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestFileIcons(t *testing.T) {
	done, err := IconThread()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	imageres := filepath.Join(os.Getenv("SystemRoot"), "System32", "imageres.dll")
	ico, _ := filepath.Abs(filepath.Join("..", "..", "assets", "icon", "duxnav.ico"))
	missing := filepath.Join(t.TempDir(), "gone.dll")

	n, _ := IconCount(imageres)
	if n < 50 {
		t.Fatalf("imageres.dll: %d icons", n)
	}
	if c, _ := IconCount(ico); c != 1 {
		t.Errorf("duxnav.ico: %d icons, want 1", c)
	}
	if c, _ := IconCount(missing); c != 0 {
		t.Errorf("missing file: %d icons", c)
	}

	// Different icons of a file give different pictures, at every list size.
	draw := func(file string, index, px int) []byte {
		t.Helper()
		id, err := FileIconIndex(file, index)
		if err != nil {
			t.Fatalf("%s,%d: %v", filepath.Base(file), index, err)
		}
		img, err := IconImage(id, px)
		if err != nil {
			t.Fatalf("%s,%d at %d: %v", filepath.Base(file), index, px, err)
		}
		opaque := 0
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 128 {
				opaque++
			}
		}
		if opaque == 0 {
			t.Errorf("%s,%d at %d: empty", filepath.Base(file), index, px)
		}
		return img.Pix
	}
	for _, px := range []int{16, 32, 48} {
		a, b := draw(imageres, 2, px), draw(imageres, 3, px) // 0/1 and 3/4 look alike
		if bytes.Equal(a, b) {
			t.Errorf("imageres.dll,2 and ,3 look the same at %d", px)
		}
		draw(ico, 0, px)
	}
	if again, _ := FileIconIndex(imageres, 3); again == 0 {
		t.Error("second lookup failed")
	}

	for _, c := range []struct {
		file  string
		index int
	}{{missing, 0}, {imageres, n}, {imageres, -1}, {ico, 1}} {
		if _, err := FileIconIndex(c.file, c.index); err == nil {
			t.Errorf("%s,%d: no error", filepath.Base(c.file), c.index)
		}
	}
}
