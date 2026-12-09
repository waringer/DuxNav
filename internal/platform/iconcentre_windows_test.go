package platform

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

// A jumbo image with the icon only in its top left corner comes back with
// the icon centred at its own size; others stay as they are.
func TestCentreSmall(t *testing.T) {
	jumbo := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	jumbo.SetNRGBA(0, 0, color.NRGBA{A: 255})
	jumbo.SetNRGBA(47, 47, color.NRGBA{R: 1, A: 255})
	out := centreSmall(jumbo, 96)
	if s := out.Bounds().Size(); s != image.Pt(96, 96) {
		t.Fatalf("size %v", s)
	}
	if out.NRGBAAt(24, 24).A != 255 || out.NRGBAAt(71, 71).R != 1 || out.NRGBAAt(0, 0).A != 0 {
		t.Fatal("not centred")
	}
	jumbo.SetNRGBA(200, 200, color.NRGBA{A: 255}) // a real large icon
	if centreSmall(jumbo, 96) != jumbo {
		t.Fatal("large icon changed")
	}
	if small := image.NewNRGBA(image.Rect(0, 0, 48, 48)); centreSmall(small, 96) != small {
		t.Fatal("48 px image changed")
	}
}

// winhlp32.exe has no large icon: at 96 px it is centred.
func TestIconImageSmallOnlyCentred(t *testing.T) {
	path := filepath.Join(os.Getenv("SystemRoot"), "winhlp32.exe")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no winhlp32.exe")
	}
	done, err := IconThread()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	id, err := IconIndex(path, false, true)
	if err != nil {
		t.Fatal(err)
	}
	img, err := IconImage(id, 96)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	vis := image.Rectangle{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A != 0 {
				vis = vis.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	c := vis.Min.Add(vis.Max).Div(2)
	if mid := b.Dx() / 2; c.X < mid-b.Dx()/6 || c.X > mid+b.Dx()/6 || c.Y < mid-b.Dy()/6 || c.Y > mid+b.Dy()/6 {
		t.Fatalf("visible %v in %v: not centred", vis, b)
	}
}
