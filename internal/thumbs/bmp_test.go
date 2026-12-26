package thumbs

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/bmp"
)

// bmp24 is quad(400, 200) as a BMP with 24 bits, bmp8 one with a palette of
// 256 colors.
func bmp24(t *testing.T) []byte {
	t.Helper()
	data := encoded(t, func(w io.Writer) error { return bmp.Encode(w, quad(400, 200)) })
	if data[28] != 24 || binary.LittleEndian.Uint32(data[10:]) != 54 {
		t.Fatalf("%d bits, pixels at %d", data[28], data[10])
	}
	return data
}

func bmp8(t *testing.T) []byte {
	t.Helper()
	src := quad(400, 200)
	img := image.NewPaletted(src.Rect, color.Palette{red, green, blue, white})
	draw.Draw(img, img.Rect, src, image.Point{}, draw.Src)
	data := encoded(t, func(w io.Writer) error { return bmp.Encode(w, img) })
	if data[28] != 8 || binary.LittleEndian.Uint32(data[10:]) != 1078 {
		t.Fatalf("%d bits, pixels at %d", data[28], binary.LittleEndian.Uint32(data[10:]))
	}
	return data
}

// withOffset returns data with the offset of the pixels off in the header.
func withOffset(data []byte, off uint32) []byte {
	out := bytes.Clone(data)
	binary.LittleEndian.PutUint32(out[10:], off)
	return out
}

// withGap returns data with n bytes before the pixels at off, and the
// offset in the header behind them.
func withGap(data []byte, off, n int) []byte {
	out := append(bytes.Clone(data[:off]), bytes.Repeat([]byte{0x55}, n)...)
	return withOffset(append(out, data[off:]...), uint32(off+n))
}

// topDown returns the 24 bit BMP data with its rows stored from the top.
func topDown(data []byte) []byte {
	out := bytes.Clone(data)
	h := int(binary.LittleEndian.Uint32(data[22:]))
	row := (len(data) - 54) / h
	for y := range h {
		copy(out[54+y*row:], data[54+(h-1-y)*row:][:row])
	}
	binary.LittleEndian.PutUint32(out[22:], uint32(-h))
	return out
}

// A BMP is shown although the offset of the pixels in its header is wrong
// or there is a gap before them.
func TestBMPOffset(t *testing.T) {
	dir := t.TempDir()
	b24, b8 := bmp24(t), bmp8(t)
	for name, data := range map[string][]byte{
		"good":             b24,
		"good, top down":   topDown(b24),
		"in the header":    withOffset(b24, 28),
		"header, top down": withOffset(topDown(b24), 28),
		"zero":             withOffset(b24, 0),
		"beyond the end":   withOffset(b24, 1<<31),
		"no room there":    withOffset(b24, 60),
		"gap":              withGap(b24, 54, 10),
		"palette":          b8,
		"palette, header":  withOffset(b8, 28),
		"palette, gap":     withGap(b8, 1078, 6),
	} {
		p := write(t, dir, "a.bmp", data)
		if w, h, err := Size(p); err != nil || w != 400 || h != 200 {
			t.Errorf("%s: Size %dx%d %v", name, w, h, err)
		}
		check := func(what string, img *image.RGBA, err error) {
			if err != nil {
				t.Errorf("%s: %s: %v", name, what, err)
				return
			}
			if img.Rect != image.Rect(0, 0, 100, 50) {
				t.Errorf("%s: %s: %v", name, what, img.Rect)
				return
			}
			for at, want := range map[image.Point]color.RGBA{{2, 2}: red, {97, 2}: green, {2, 47}: blue, {97, 47}: white} {
				if got := img.RGBAAt(at.X, at.Y); !near(got, want) {
					t.Errorf("%s: %s: %v at %v, want %v", name, what, got, at, want)
				}
			}
		}
		img, err := Make(p, 100)
		check("Make", img, err)
		img, full, err := Fit(p, 100, 100)
		check("Fit", img, err)
		if err == nil && full != image.Pt(400, 200) {
			t.Errorf("%s: full size %v", name, full)
		}
	}
}

// What is not clear or not there stays an error, and an error reading is
// returned as it is.
func TestBMPOffsetErrors(t *testing.T) {
	dir := t.TempDir()
	b24, b8 := bmp24(t), bmp8(t)
	broken := withOffset(b24, 28)
	for name, data := range map[string][]byte{
		"in the palette": withOffset(b8, 500),
		"truncated":      broken[:len(broken)-1000],
		"headers only":   broken[:54],
		"half a header":  broken[:30],
	} {
		if _, err := Make(write(t, dir, "a.bmp", data), 100); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
	bad := errors.New("cannot read")
	size := int64(len(broken))
	for _, off := range []int64{0, 20, size - 1} {
		if _, _, err := FitReader("a.bmp", failAt{bytes.NewReader(broken), off, bad}, size, 100, 100); err != bad {
			t.Errorf("read error at %d: %v", off, err)
		}
	}
}

// A failure that an older DuxNav remembered for a BMP does not count any
// more; the keys of the other formats are still the same.
func TestCacheOldBMPFailure(t *testing.T) {
	src := t.TempDir()
	c := Open(t.TempDir(), 1<<30)
	defer c.Close()
	mod := time.Unix(1_700_000_000, 0)
	oldKey := func(path string, size int64, px uint64) string {
		if runtime.GOOS == "windows" {
			path = strings.ToLower(path)
		}
		b := []byte(path)
		b = binary.LittleEndian.AppendUint64(b, uint64(size))
		b = binary.LittleEndian.AppendUint64(b, uint64(mod.UnixNano()))
		b = binary.LittleEndian.AppendUint64(b, px)
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	for _, name := range []string{"a.bmp", "A.DIB"} {
		data := withOffset(bmp24(t), 28)
		p := write(t, src, name, data)
		k := oldKey(p, int64(len(data)), 100)
		if err := os.MkdirAll(filepath.Join(c.Dir(), k[:2]), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(c.Dir(), k[:2]), k+".err", nil)
		if _, err := c.Get(p, int64(len(data)), mod, 100); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	p := filepath.Join(src, "a.png")
	if key(p, 5, mod, 100) != oldKey(p, 5, 100) {
		t.Error("the key of a PNG has changed")
	}
}
