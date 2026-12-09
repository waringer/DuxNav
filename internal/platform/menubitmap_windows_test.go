//go:build windows

package platform

import (
	"testing"
	"unsafe"
)

var procCreateDIBSection = gdi32.NewProc("CreateDIBSection")

// dibSection creates a bottom-up 32 bpp DIB section of w×h with rows given
// top down as BGRA.
func dibSection(t *testing.T, w, h int, rows [][]byte) uintptr {
	t.Helper()
	bi := bitmapInfo{biWidth: int32(w), biHeight: int32(h), biPlanes: 1, biBitCount: 32}
	bi.biSize = 40
	var bits unsafe.Pointer
	hbm, _, err := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 {
		t.Fatal(err)
	}
	t.Cleanup(func() { procDeleteObject.Call(hbm) })
	buf := unsafe.Slice((*byte)(bits), w*h*4)
	for y, row := range rows {
		copy(buf[(h-1-y)*w*4:], row) // bottom-up in memory
	}
	return hbm
}

func TestMenuBitmap(t *testing.T) {
	for _, c := range []struct {
		name string
		rows [][]byte // BGRA, top down
		want [][]byte // RGBA, top down
	}{
		{"premultiplied",
			[][]byte{{10, 20, 30, 40}, {0, 0, 0, 0}},
			[][]byte{{30, 20, 10, 40}, {0, 0, 0, 0}}},
		{"no alpha",
			[][]byte{{10, 20, 30, 0}, {1, 2, 3, 0}},
			[][]byte{{30, 20, 10, 255}, {3, 2, 1, 255}}},
		{"straight alpha",
			[][]byte{{0, 0, 200, 128}, {255, 255, 255, 255}},
			[][]byte{{100, 0, 0, 128}, {255, 255, 255, 255}}},
	} {
		img, err := MenuBitmap(dibSection(t, 1, 2, c.rows))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if img.Rect.Dx() != 1 || img.Rect.Dy() != 2 {
			t.Fatalf("%s: size %v", c.name, img.Rect)
		}
		for y, want := range c.want {
			got := img.Pix[y*img.Stride : y*img.Stride+4]
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("%s row %d: %v; want %v", c.name, y, got, want)
					break
				}
			}
		}
	}
	if _, err := MenuBitmap(0); err == nil {
		t.Error("no error for an invalid handle")
	}
}
