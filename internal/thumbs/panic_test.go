package thumbs

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Formats of this test only: the decoder panics at the header, at the
// picture, or returns a picture that panics when it is read.
const (
	panicHead  = "DUXPANIC-HEAD"
	panicImage = "DUXPANIC-IMAGE"
	panicPixel = "DUXPANIC-PIXEL"
)

// badPalette is a paletted image with an index outside its palette.
func badPalette() image.Image {
	img := image.NewPaletted(image.Rect(0, 0, 20, 10), color.Palette{color.Black})
	img.Pix[0] = 7
	return img
}

func init() {
	size := func(io.Reader) (image.Config, error) {
		return image.Config{ColorModel: color.RGBAModel, Width: 20, Height: 10}, nil
	}
	image.RegisterFormat("panic-head", panicHead,
		func(io.Reader) (image.Image, error) { panic("decode") },
		func(io.Reader) (image.Config, error) { panic("header") })
	image.RegisterFormat("panic-image", panicImage,
		func(io.Reader) (image.Image, error) { panic("decode") }, size)
	image.RegisterFormat("panic-pixel", panicPixel,
		func(io.Reader) (image.Image, error) { return badPalette(), nil }, size)
}

// TestDecoderPanic: a panic in a decoder, or while its picture is scaled,
// is an error of that file; the program and the loader go on.
func TestDecoderPanic(t *testing.T) {
	dir := t.TempDir()
	head := write(t, dir, "head.png", []byte(panicHead))
	img := write(t, dir, "image.png", []byte(panicImage))
	pix := write(t, dir, "pixel.png", []byte(panicPixel))
	ok := write(t, dir, "ok.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(40, 20)) }))

	if _, _, err := Size(head); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Size: %v", err)
	}
	for _, p := range []string{head, img, pix} {
		if m, err := Make(p, 5); m != nil || !errors.Is(err, ErrUnsupported) {
			t.Errorf("Make %s: %v, %v", p, m, err)
		}
		if m, _, err := Fit(p, 5, 5); m != nil || !errors.Is(err, ErrUnsupported) {
			t.Errorf("Fit %s: %v, %v", p, m, err)
		}
	}
	// The files stay usable: none is left open.
	for _, p := range []string{head, img, pix} {
		if err := os.Rename(p, p+".moved"); err != nil {
			t.Error(err)
		} else if err := os.Rename(p+".moved", p); err != nil {
			t.Fatal(err)
		}
	}

	l := NewLoader(1, nil)
	defer l.Close()
	for _, p := range []string{head, img, pix, ok} {
		l.Want(Req{Path: p, Px: 64})
	}
	for _, r := range take(t, l, 4) {
		if r.Path == ok && r.Err != nil || r.Path != ok && !errors.Is(r.Err, ErrUnsupported) {
			t.Errorf("loader %s: %v", r.Path, r.Err)
		}
	}
}

// TestCachedPanic: a file of the disk cache whose decoder panics counts as
// damaged: it is removed and the thumbnail made again.
func TestCachedPanic(t *testing.T) {
	dir := t.TempDir()
	ok := write(t, dir, "ok.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(40, 20)) }))
	c := Open(t.TempDir(), 1<<20)
	defer c.Close()
	mod := time.Unix(1000, 0)
	if _, err := c.Get(ok, 1, mod, 256); err != nil {
		t.Fatal(err)
	}
	damaged := 0
	err := filepath.WalkDir(c.Dir(), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		damaged++
		return os.WriteFile(p, []byte(panicImage), 0o644)
	})
	if err != nil || damaged != 1 {
		t.Fatalf("%d cache files damaged: %v", damaged, err)
	}
	if m, err := c.Get(ok, 1, mod, 256); err != nil || m.Bounds().Dx() != 40 {
		t.Errorf("after the damage: %v", err)
	}
}
