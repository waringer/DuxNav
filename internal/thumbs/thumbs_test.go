package thumbs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

var (
	red   = color.RGBA{0xff, 0, 0, 0xff}
	green = color.RGBA{0, 0xff, 0, 0xff}
	blue  = color.RGBA{0, 0, 0xff, 0xff}
	white = color.RGBA{0xff, 0xff, 0xff, 0xff}
)

// quad is a w×h image with a red, green, blue and white quarter (top left,
// top right, bottom left, bottom right).
func quad(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := red
			switch {
			case x >= w/2 && y < h/2:
				c = green
			case x < w/2 && y >= h/2:
				c = blue
			case x >= w/2 && y >= h/2:
				c = white
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// write saves data as name in dir.
func write(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func encoded(t *testing.T, enc func(io.Writer) error) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := enc(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withOrientation puts an EXIF block with orientation o (byte order "II"
// or "MM") after the start of the JPEG data.
func withOrientation(data []byte, o int, order string) []byte {
	var bo binary.AppendByteOrder = binary.LittleEndian
	if order == "MM" {
		bo = binary.BigEndian
	}
	tiffHdr := []byte(order)
	tiffHdr = bo.AppendUint16(tiffHdr, 42)
	tiffHdr = bo.AppendUint32(tiffHdr, 8)
	tiffHdr = bo.AppendUint16(tiffHdr, 2) // two entries: another tag first
	tiffHdr = bo.AppendUint16(tiffHdr, 0x010F)
	tiffHdr = bo.AppendUint16(tiffHdr, 2)
	tiffHdr = bo.AppendUint32(tiffHdr, 1)
	tiffHdr = bo.AppendUint32(tiffHdr, 0)
	tiffHdr = bo.AppendUint16(tiffHdr, tagOrientation)
	tiffHdr = bo.AppendUint16(tiffHdr, 3)
	tiffHdr = bo.AppendUint32(tiffHdr, 1)
	tiffHdr = bo.AppendUint16(tiffHdr, uint16(o))
	tiffHdr = bo.AppendUint16(tiffHdr, 0)
	tiffHdr = bo.AppendUint32(tiffHdr, 0)
	payload := append([]byte("Exif\x00\x00"), tiffHdr...)
	seg := []byte{0xFF, 0xE1}
	seg = binary.BigEndian.AppendUint16(seg, uint16(2+len(payload)))
	seg = append(seg, payload...)
	out := append([]byte{}, data[:2]...)
	out = append(out, seg...)
	return append(out, data[2:]...)
}

// near reports whether a and b differ by little in each channel (JPEG).
func near(a color.Color, b color.RGBA) bool {
	r, g, bl, _ := a.RGBA()
	d := func(x uint32, y uint8) bool {
		v := int(x>>8) - int(y)
		return v > -60 && v < 60
	}
	return d(r, b.R) && d(g, b.G) && d(bl, b.B)
}

func TestSupported(t *testing.T) {
	for name, want := range map[string]bool{
		"a.PNG": true, "b.jpg": true, "c.JPEG": true, "d.webp": true, "e.tif": true, "f.bmp": true, "g.gif": true,
		"h.txt": false, "i": false, "j.heic": false, "k.png.txt": false,
	} {
		if Supported(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
}

// Every format is decoded and scaled to px on the longer edge.
func TestMakeFormats(t *testing.T) {
	dir := t.TempDir()
	src := quad(400, 200)
	files := map[string][]byte{
		"a.png":  encoded(t, func(w io.Writer) error { return png.Encode(w, src) }),
		"a.jpg":  encoded(t, func(w io.Writer) error { return jpeg.Encode(w, src, nil) }),
		"a.gif":  encoded(t, func(w io.Writer) error { return gif.Encode(w, src, nil) }),
		"a.bmp":  encoded(t, func(w io.Writer) error { return bmp.Encode(w, src) }),
		"a.tiff": encoded(t, func(w io.Writer) error { return tiff.Encode(w, src, nil) }),
	}
	for name, data := range files {
		img, err := Make(write(t, dir, name, data), 100)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if img.Bounds().Dx() != 100 || img.Bounds().Dy() != 50 {
			t.Errorf("%s: %v", name, img.Bounds())
		}
		if !near(img.At(5, 5), red) || !near(img.At(95, 45), white) {
			t.Errorf("%s: colors %v %v", name, img.At(5, 5), img.At(95, 45))
		}
	}
	for _, name := range []string{"blue-purple-pink.lossy.webp", "gopher-doc.2bpp.lossless.webp"} {
		img, err := Make(filepath.Join("testdata", name), 64)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b := img.Bounds(); max(b.Dx(), b.Dy()) != 64 {
			t.Errorf("%s: %v", name, b)
		}
	}
	// A large image goes through the fast step first.
	img, err := Make(write(t, dir, "big.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(2000, 1000)) })), 100)
	if err != nil || img.Bounds() != image.Rect(0, 0, 100, 50) || !near(img.At(5, 5), red) || !near(img.At(95, 45), white) {
		t.Fatalf("big: %v %v", img.Bounds(), err)
	}
}

// A small image keeps its size; transparency stays.
func TestMakeSmallAndTransparent(t *testing.T) {
	dir := t.TempDir()
	img, err := Make(write(t, dir, "s.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(40, 20)) })), 100)
	if err != nil || img.Bounds() != image.Rect(0, 0, 40, 20) {
		t.Fatalf("small: %v %v", img.Bounds(), err)
	}
	src := image.NewNRGBA(image.Rect(0, 0, 300, 300))
	for y := range 300 {
		for x := range 150 {
			src.SetNRGBA(x, y, color.NRGBA{0, 0, 0xff, 0xff})
		}
	}
	img, err = Make(write(t, dir, "t.png", encoded(t, func(w io.Writer) error { return png.Encode(w, src) })), 100)
	if err != nil {
		t.Fatal(err)
	}
	if img.Opaque() || img.RGBAAt(90, 50).A != 0 || img.RGBAAt(10, 50).A != 0xff {
		t.Fatalf("alpha %v %v", img.RGBAAt(90, 50), img.RGBAAt(10, 50))
	}
}

// The EXIF orientation turns the image upright: where the red (top left)
// and green (top right) quarter end up.
func TestMakeOrientation(t *testing.T) {
	dir := t.TempDir()
	data := encoded(t, func(w io.Writer) error { return jpeg.Encode(w, quad(64, 32), &jpeg.Options{Quality: 95}) })
	type corner int
	const (
		tl corner = iota
		tr
		bl
		br
	)
	redAt := map[int]corner{1: tl, 2: tr, 3: br, 4: bl, 5: tl, 6: tr, 7: br, 8: bl}
	greenAt := map[int]corner{1: tr, 2: tl, 3: bl, 4: br, 5: bl, 6: br, 7: tr, 8: tl}
	for _, order := range []string{"II", "MM"} {
		for o := 1; o <= 8; o++ {
			img, err := Make(write(t, dir, "o.jpg", withOrientation(data, o, order)), 512)
			if err != nil {
				t.Fatal(err)
			}
			w, h := img.Bounds().Dx(), img.Bounds().Dy()
			if want := (o >= 5); (w == 32 && h == 64) != want || w*h != 64*32 {
				t.Fatalf("%s %d: %dx%d", order, o, w, h)
			}
			if sw, sh, err := Size(write(t, dir, "o.jpg", withOrientation(data, o, order))); err != nil || sw != w || sh != h {
				t.Fatalf("%s %d: Size %dx%d %v, the picture is %dx%d", order, o, sw, sh, err, w, h)
			}
			at := func(c corner) color.Color {
				x, y := 3, 3
				if c == tr || c == br {
					x = w - 4
				}
				if c == bl || c == br {
					y = h - 4
				}
				return img.At(x, y)
			}
			if !near(at(redAt[o]), red) || !near(at(greenAt[o]), green) {
				t.Errorf("%s %d: red corner %v, green corner %v", order, o, at(redAt[o]), at(greenAt[o]))
			}
		}
	}
}

// Size reads the header only: a PNG without pixels has a size; a damaged
// file gives ErrUnsupported, one beyond the limits ErrTooLarge.
func TestSize(t *testing.T) {
	dir := t.TempDir()
	if w, h, err := Size(write(t, dir, "h.png", pngHeader(300, 100))); err != nil || w != 300 || h != 100 {
		t.Fatalf("header only: %dx%d %v", w, h, err)
	}
	if _, _, err := Size(write(t, dir, "bad.png", []byte("x"))); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("damaged: %v", err)
	}
	if _, _, err := Size(write(t, dir, "big.png", pngHeader(1<<16, 1<<16))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("too large: %v", err)
	}
}

// pngHeader is a PNG with only the header of a w×h image.
func pngHeader(w, h uint32) []byte {
	ihdr := binary.BigEndian.AppendUint32(nil, w)
	ihdr = binary.BigEndian.AppendUint32(ihdr, h)
	ihdr = append(ihdr, 8, 6, 0, 0, 0)
	chunk := []byte("IHDR")
	chunk = append(chunk, ihdr...)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = binary.BigEndian.AppendUint32(out, uint32(len(ihdr)))
	out = append(out, chunk...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(chunk))
}

// Images beyond the limits are not decoded; damaged files and other
// errors.
func TestMakeLimitsAndErrors(t *testing.T) {
	dir := t.TempDir()
	// Only the header: decoding it would fail with another error.
	if _, err := Make(write(t, dir, "huge.png", pngHeader(20000, 20000)), 100); !errors.Is(err, ErrTooLarge) {
		t.Errorf("pixels: %v", err)
	}
	if _, err := Make(write(t, dir, "small.png", pngHeader(20, 20)), 100); err == nil || errors.Is(err, ErrTooLarge) || !errors.Is(err, ErrUnsupported) {
		t.Errorf("header only: %v", err)
	}
	ok := write(t, dir, "ok.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(40, 20)) }))
	old := maxFileSize
	maxFileSize = 10
	_, err := Make(ok, 100)
	maxFileSize = old
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("file size: %v", err)
	}
	if _, err := Make(write(t, dir, "bad.jpg", []byte("no image at all")), 100); !errors.Is(err, ErrUnsupported) {
		t.Errorf("damaged: %v", err)
	}
	if _, err := Make(filepath.Join(dir, "missing.png"), 100); !errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrUnsupported) {
		t.Errorf("missing: %v", err)
	}
	for _, px := range []int{0, MaxPx + 1} {
		if _, err := Make(ok, px); err == nil {
			t.Errorf("px %d: no error", px)
		}
	}
}

// TestFit: Fit fits the picture into the box, landscape and portrait,
// never enlarges it and turns it upright first; it reports the size of the
// whole picture as shown.
func TestFit(t *testing.T) {
	dir := t.TempDir()
	wide := write(t, dir, "wide.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(400, 200)) }))
	tall := write(t, dir, "tall.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(100, 300)) }))
	for _, c := range []struct {
		path       string
		bw, bh     int
		w, h       int
		fullW, fhH int
	}{
		{wide, 100, 100, 100, 50, 400, 200}, // the width limits
		{wide, 1000, 50, 100, 50, 400, 200}, // the height limits
		{tall, 300, 150, 50, 150, 100, 300},
		{wide, 1000, 1000, 400, 200, 400, 200}, // not enlarged
	} {
		img, full, err := Fit(c.path, c.bw, c.bh)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.Bounds().Size(); got != image.Pt(c.w, c.h) || full != image.Pt(c.fullW, c.fhH) {
			t.Errorf("%s in %dx%d: %v of %v, want %dx%d of %dx%d", filepath.Base(c.path), c.bw, c.bh, got, full, c.w, c.h, c.fullW, c.fhH)
		}
	}
	// A JPEG of 64x32 to be turned (6) is 32x64 as shown: in 16x64 it
	// fits as 16x32, red at the top right.
	data := encoded(t, func(w io.Writer) error { return jpeg.Encode(w, quad(64, 32), &jpeg.Options{Quality: 95}) })
	img, full, err := Fit(write(t, dir, "o.jpg", withOrientation(data, 6, "II")), 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != image.Pt(16, 32) || full != image.Pt(32, 64) {
		t.Fatalf("turned: %v of %v", img.Bounds().Size(), full)
	}
	if c := img.At(13, 2); !near(c, red) {
		t.Errorf("turned: top right %v, not red", c)
	}
}

// TestFitErrors: Fit has the limits and errors of Make.
func TestFitErrors(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := Fit(write(t, dir, "huge.png", pngHeader(20000, 20000)), 100, 100); !errors.Is(err, ErrTooLarge) {
		t.Errorf("pixels: %v", err)
	}
	if _, _, err := Fit(write(t, dir, "bad.jpg", []byte("no image at all")), 100, 100); !errors.Is(err, ErrUnsupported) {
		t.Errorf("damaged: %v", err)
	}
	if _, _, err := Fit(filepath.Join(dir, "missing.png"), 100, 100); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	ok := write(t, dir, "ok.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(40, 20)) }))
	if _, _, err := Fit(ok, 0, 10); err == nil {
		t.Error("empty box: no error")
	}
}

// failAt fails reading from off on.
type failAt struct {
	r   io.ReaderAt
	off int64
	err error
}

func (f failAt) ReadAt(b []byte, off int64) (int, error) {
	if off+int64(len(b)) > f.off {
		return 0, f.err
	}
	return f.r.ReadAt(b, off)
}

// TestFitReader: FitReader is Fit for any reader; an error reading is not a
// damaged picture.
func TestFitReader(t *testing.T) {
	data := encoded(t, func(w io.Writer) error { return jpeg.Encode(w, quad(64, 32), &jpeg.Options{Quality: 95}) })
	data = withOrientation(data, 6, "II")
	want, wantFull, err := Fit(write(t, t.TempDir(), "o.jpg", data), 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	size := int64(len(data))
	img, full, err := FitReader("o.jpg", bytes.NewReader(data), size, 16, 64)
	if err != nil || full != wantFull || img.Rect != want.Rect || !bytes.Equal(img.Pix, want.Pix) {
		t.Errorf("FitReader = %v of %v, %v", img.Bounds(), full, err)
	}
	bad := errors.New("cannot read")
	for _, off := range []int64{0, size - 1} { // in the header, in the picture
		if _, _, err := FitReader("o.jpg", failAt{bytes.NewReader(data), off, bad}, size, 16, 64); err != bad {
			t.Errorf("read error at %d: %v", off, err)
		}
	}
	if _, _, err := FitReader("o.jpg", bytes.NewReader(data), maxFileSize+1, 16, 64); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too large: %v", err)
	}
}
