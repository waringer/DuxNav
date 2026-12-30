// Package thumbs makes thumbnails of image files with decoders written in
// Go and keeps them in a cache on disk (see Cache). It does not use the
// thumbnails of the system: the same code runs on every platform, but
// there are none of videos and documents.
//
// Everything here reads or writes files: never call it on the UI
// goroutine.
package thumbs

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif" // registers the decoders for image.Decode
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// MaxPx is the largest edge a thumbnail can have.
const MaxPx = 512

// Limits against files that would take too much memory or time: larger
// ones are not decoded (ErrTooLarge). Variables for the tests.
var (
	maxFileSize int64 = 256 << 20
	maxPixels   int64 = 100_000_000
)

var (
	// ErrTooLarge: the file or the image is larger than the limits.
	ErrTooLarge = i18n.Errorf("image too large for a thumbnail")
	// ErrUnsupported: the file is no image that can be decoded (unknown
	// format, damaged, an animated WebP).
	ErrUnsupported = i18n.Errorf("no image that can be decoded")
)

// exts are the name extensions of the formats with a decoder.
var exts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".jpe": true, ".jfif": true,
	".gif": true, ".bmp": true, ".dib": true, ".webp": true, ".tif": true, ".tiff": true,
}

// Supported reports whether name has the extension of a format with a
// decoder; only such files are opened. The format itself is then taken
// from the content.
func Supported(name string) bool {
	return exts[strings.ToLower(filepath.Ext(name))]
}

// Make decodes the image file path and scales it so that its longer edge
// is px (1..MaxPx); a smaller image keeps its size. JPEG and TIFF are
// turned upright by their EXIF orientation; of a GIF the first frame.
// Errors: ErrTooLarge, ErrUnsupported (wrapped, with the reason) or the
// error reading the file.
func Make(path string, px int) (img *image.RGBA, err error) {
	if px < 1 || px > MaxPx {
		return nil, fmt.Errorf("thumbnail size %d outside 1..%d", px, MaxPx)
	}
	defer guard(path, &err)
	f, h, err := openHead(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, _, err := image.Decode(imageReader(f, h.size))
	if err != nil {
		return nil, decodeErr(err)
	}
	return orientate(scale(src, px), h.orient), nil
}

// Fit decodes the image file path for a viewer: upright by its EXIF
// orientation and fitted into w×h, never larger than the image. It also
// returns the size of the whole image as shown. Errors as of Make.
func Fit(path string, w, h int) (img *image.RGBA, full image.Point, err error) {
	if w < 1 || h < 1 {
		return nil, image.Point{}, fmt.Errorf("viewer size %dx%d", w, h)
	}
	f, err := winpath.Open(path)
	if err != nil {
		return nil, image.Point{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, image.Point{}, err
	}
	return FitReader(path, f, st.Size(), w, h)
}

// FitReader is Fit for the size bytes of r, the content of the image file
// name. An error of r is returned as it is.
func FitReader(name string, r io.ReaderAt, size int64, w, h int) (img *image.RGBA, full image.Point, err error) {
	if w < 1 || h < 1 {
		return nil, image.Point{}, fmt.Errorf("viewer size %dx%d", w, h)
	}
	nr := &notingReader{r: r}
	r = nr
	defer func() {
		if err != nil && nr.err != nil {
			err = nr.err // the image is not to blame
		}
	}()
	defer guard(name, &err)
	hd, err := readHead(name, r, size)
	if err != nil {
		return nil, image.Point{}, err
	}
	src, _, err := image.Decode(imageReader(r, size))
	if err != nil {
		return nil, image.Point{}, decodeErr(err)
	}
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	turned := hd.orient >= 5 && hd.orient <= 8
	if turned {
		w, h = h, w // fit the stored image into the turned box
	}
	nw, nh := fitIn(sw, sh, w, h)
	full = image.Pt(sw, sh)
	if turned {
		full = image.Pt(sh, sw)
	}
	return orientate(scaleTo(src, nw, nh), hd.orient), full, nil
}

// notingReader keeps the first error of r: image.Decode takes one at the
// start for an unknown format. For one goroutine.
type notingReader struct {
	r   io.ReaderAt
	err error
}

func (n *notingReader) ReadAt(b []byte, off int64) (int, error) {
	c, err := n.r.ReadAt(b, off)
	if err != nil && err != io.EOF && n.err == nil {
		n.err = err
	}
	return c, err
}

// Size returns the size of the image file path as shown, upright by its
// EXIF orientation, from its header only (fast); the errors are those of
// Make.
func Size(path string) (w, h int, err error) {
	f, hd, err := openHead(path)
	if err != nil {
		return 0, 0, err
	}
	f.Close()
	w, h = hd.cfg.Width, hd.cfg.Height
	if hd.orient >= 5 && hd.orient <= 8 {
		w, h = h, w
	}
	return w, h, nil
}

// head is the header of an image file.
type head struct {
	cfg    image.Config
	orient int   // EXIF orientation, 1 if none
	size   int64 // of the file
}

// openHead opens path and reads its header, checking the limits; the
// caller closes the file.
func openHead(path string) (*winpath.File, head, error) {
	f, err := winpath.Open(path)
	if err != nil {
		return nil, head{}, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, head{}, err
	}
	h, err := readHead(path, f, st.Size())
	if err != nil {
		f.Close()
		return nil, head{}, err
	}
	return f, h, nil
}

// readHead reads the header of the image file name, the size bytes of r.
func readHead(name string, r io.ReaderAt, size int64) (hd head, err error) {
	defer guard(name, &err)
	if size > maxFileSize {
		return head{}, ErrTooLarge
	}
	cfg, format, err := image.DecodeConfig(imageReader(r, size))
	if err != nil {
		return head{}, decodeErr(err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return head{}, i18n.Errorf("%w: empty image", ErrUnsupported)
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return head{}, ErrTooLarge
	}
	h := head{cfg: cfg, orient: 1, size: size}
	switch format {
	case "jpeg":
		h.orient = jpegOrientation(r)
	case "tiff":
		h.orient = tiffOrientation(r, 0, size)
	}
	return h, nil
}

// guard, deferred, turns a panic while the image file path is decoded or
// scaled into ErrUnsupported in *err, with the stack in the log: the files
// come from anywhere, and a bug in a decoder must cost the picture, not the
// program. It does not help against a decoder that takes too much memory or
// never ends.
func guard(path string, err *error) {
	if r := recover(); r != nil {
		dlog.Errorf("image %s: panic: %v\n%s", path, r, debug.Stack())
		*err = i18n.Errorf("%w: internal error: %v", ErrUnsupported, r)
	}
}

// decodeErr wraps an error of a decoder in ErrUnsupported; an error
// reading the file stays as it is (it may go away, the file is not
// damaged).
func decodeErr(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return err
	}
	return i18n.Errorf("%w: %v", ErrUnsupported, err)
}

// scale returns src as RGBA with its longer edge at most px.
func scale(src image.Image, px int) *image.RGBA {
	b := src.Bounds()
	nw, nh := fitIn(b.Dx(), b.Dy(), px, px)
	return scaleTo(src, nw, nh)
}

// fitIn returns the size of a w×h image fitted into bw×bh, keeping its
// aspect; a smaller image keeps its size.
func fitIn(w, h, bw, bh int) (int, int) {
	if w <= bw && h <= bh {
		return w, h
	}
	if int64(w)*int64(bh) >= int64(h)*int64(bw) { // the width limits
		return bw, max(1, int((int64(h)*int64(bw)+int64(w)/2)/int64(w)))
	}
	return max(1, int((int64(w)*int64(bh)+int64(h)/2)/int64(h))), bh
}

// scaleTo returns src as RGBA scaled to nw×nh. A much larger image is
// first halved roughly (fast) and then scaled with Catmull-Rom.
func scaleTo(src image.Image, nw, nh int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	if nw == w && nh == h {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		return dst
	}
	if w > 4*nw && h > 4*nh {
		mid := image.NewRGBA(image.Rect(0, 0, 2*nw, 2*nh))
		xdraw.ApproxBiLinear.Scale(mid, mid.Bounds(), src, b, xdraw.Src, nil)
		src, b = mid, mid.Bounds()
	}
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	return dst
}

// orientate turns img upright by the EXIF orientation o (1..8; others are
// 1, as is).
func orientate(img *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return img
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for dy := range dh {
		for dx := range dw {
			var sx, sy int
			switch o {
			case 2: // mirrored
				sx, sy = w-1-dx, dy
			case 3: // turned by 180°
				sx, sy = w-1-dx, h-1-dy
			case 4: // mirrored upside down
				sx, sy = dx, h-1-dy
			case 5: // transposed
				sx, sy = dy, dx
			case 6: // to be turned clockwise
				sx, sy = dy, h-1-dx
			case 7: // transversed
				sx, sy = w-1-dy, h-1-dx
			case 8: // to be turned counter-clockwise
				sx, sy = w-1-dy, dx
			}
			si := img.PixOffset(sx, sy)
			di := dst.PixOffset(dx, dy)
			copy(dst.Pix[di:di+4], img.Pix[si:si+4])
		}
	}
	return dst
}
